package cartservice

import (
	"context"
	giftcardcontract "go_wp/internal/module/giftcard/contract"
	"go_wp/pkg/risk"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go_wp/internal/module/cart/dto"
	"go_wp/internal/module/cart/enums"
	"go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	"go_wp/pkg/web/safepath"
)

// checkoutOrderRequest 统一正式结算与只读试算的校验及输入构造，不创建客户、记录弃购或改变购物车。
func (s *Service) checkoutOrderRequest(ctx context.Context, req *cartdto.CartCheckoutReq) (*ordercontract.CreateOrderReq, error) {
	if req == nil {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return nil, cartenums.Err(cartenums.ErrProjectRequired)
	}
	if s.isCatalogMode(ctx, projectID) {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	email := strings.TrimSpace(req.Email)
	if email == "" {
		return nil, cartenums.Err(cartenums.ErrEmailRequired)
	}
	if !strings.Contains(email, "@") || len(email) < 3 {
		return nil, cartenums.Err(cartenums.ErrEmailInvalid)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, cartenums.Err(cartenums.ErrNameRequired)
	}
	phone := strings.TrimSpace(req.Phone)
	if phone == "" {
		return nil, cartenums.Err(cartenums.ErrPhoneRequired)
	}
	shipping := req.Shipping
	if strings.TrimSpace(shipping.Name) == "" {
		shipping.Name = name
	}
	if strings.TrimSpace(shipping.Phone) == "" {
		shipping.Phone = phone
	}
	if strings.TrimSpace(shipping.Address) == "" {
		return nil, cartenums.Err(cartenums.ErrAddressRequired)
	}

	p, _ := s.codec.decode(req.Cookie)
	lines := p.cartLines()
	if len(lines) == 0 {
		return nil, cartenums.Err(cartenums.ErrCartEmpty)
	}

	items := make([]ordercontract.OrderItemReq, 0, len(lines))
	for _, l := range lines {
		items = append(items, ordercontract.OrderItemReq{LineID: l.LineID, VariantID: l.VariantID, Quantity: l.Quantity, Selections: l.Selections})
	}

	now := time.Now()

	siteScope := SiteScopeFromContext(ctx)
	createReq := &ordercontract.CreateOrderReq{
		AuthenticatedUserID: req.UserID,
		AcquisitionID:       req.AcquisitionID,
		AcquisitionActorKey: req.AcquisitionActorKey,
		CheckoutActorKey:    req.CheckoutActorKey,
		ProjectID:           projectID,
		SourceSiteID:        siteScope.SiteID,
		SourceDomain:        siteScope.Domain,
		CustomerEmail:       email,
		CustomerName:        name,
		CustomerPhone:       phone,
		Items:               items,
		Shipping:            shipping,
		Billing:             billingOrShipping(req.Billing, shipping),

		PaymentMethod: strings.TrimSpace(req.PaymentMethod),
		Remark:        strings.TrimSpace(req.Remark),
		RequestID:     strings.TrimSpace(req.RequestID),
		Locale:        req.Locale,

		CouponCode: strings.TrimSpace(req.CouponCode),

		Attribution: buildAttribution(req.Tracking, req.UserAgent, now),
		UserID:      req.UserID,
		IPAddress:   req.IPAddress,
		UserAgent:   req.UserAgent,
	}
	return createReq, nil
}

func (s *Service) Checkout(ctx context.Context, req *cartdto.CartCheckoutReq) (res *cartdto.CheckoutResp, err error) {
	createReq, err := s.checkoutOrderRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	projectID, email := createReq.ProjectID, createReq.CustomerEmail
	name, phone, shipping := createReq.CustomerName, createReq.CustomerPhone, createReq.Shipping
	siteScope := SiteScopeFromContext(ctx)
	subject := risk.Subject{Site: siteScope.SiteID, Session: req.AcquisitionActorKey}
	if siteScope.SiteID != "" {
		// 站点请求的工程已经过 Host 归属核验，不用无站点请求的自报工程分桶。
		subject.Project = projectID
	}
	if req.UserID != nil && *req.UserID != 0 {
		subject.Account = strconv.FormatUint(*req.UserID, 10)
	}
	if err := risk.Check(ctx, risk.Checkout, subject); err != nil {
		return nil, err
	}
	expected, err := s.orders.QuoteCheckout(ctx, createReq)
	if err != nil {
		return nil, err
	}
	if expected == nil {
		return nil, cartenums.Err(cartenums.ErrInternal)
	}
	isCard := strings.HasPrefix(createReq.PaymentMethod, giftcardcontract.MethodPrefix)
	if isCard && (req.UserID == nil || *req.UserID == 0 || createReq.RequestID == "" || req.QuoteToken == "") {
		return nil, cartenums.Err(cartenums.ErrQuoteChanged)
	}
	if expected.ExistingOrderID == 0 && req.QuoteToken != "" {
		if err := s.verifyCheckoutQuoteToken(req, createReq.SourceSiteID, expected); err != nil {
			return nil, err
		}
	}
	s.rememberCartEmail(ctx, projectID, req.Tracking.Visitor, email, req.UserID)
	createReq.ExpectedCheckout = expected
	created, err := s.orders.CreateOrder(ctx, createReq)
	if err != nil {
		return nil, err
	}

	// 建单即完成本次购物车转化。支付发起失败仍已有真实订单，不再进入弃购发送。
	s.markCartCompleted(ctx, projectID, req.Tracking.Visitor, req.UserID, created.ID)

	res = &cartdto.CheckoutResp{
		OrderID:       created.ID,
		OrderNo:       created.OrderNo,
		Status:        created.Status,
		Total:         created.Total,
		Currency:      created.Currency,
		Email:         email,
		AccountMailed: created.AccountMailed,
	}

	if isCard {
		res.Paid = true
		res.Cookie = s.emptyCookie()
		return res, nil
	}
	if created.Total == 0 {
		paid, perr := s.orders.PayOrder(ctx, &ordercontract.PayOrderReq{
			OrderID:            created.ID,
			PaymentMethod:      freePaymentMethod,
			PaymentMethodTitle: freePaymentMethodTitle,
			TransactionID:      freeTransactionIDPrefix + created.OrderNo,
			Remark:             "0 元订单免支付，直接落账",
		})
		if perr != nil {

			res.PaymentError = cartenums.ErrPaymentFailed
			return res, nil
		}
		res.Paid = true
		res.Cookie = s.emptyCookie()
		res.Status = paid.Status
		return res, nil
	}

	if s.pay == nil {
		res.PaymentError = cartenums.ErrPaymentFailed
		return res, nil
	}
	detail, err := s.orders.GetOrderDetailByNo(ctx, &ordercontract.GetOrderByNoReq{ProjectID: projectID, OrderNo: created.OrderNo})
	if err != nil || detail == nil || detail.Head == nil {
		res.PaymentError = cartenums.ErrPaymentFailed
		return res, nil
	}
	lineFacts := make([]paymentcontract.Item, 0, len(detail.Items))
	for _, line := range detail.Items {
		lineFacts = append(lineFacts, paymentcontract.Item{Name: line.ProductName, SKU: line.SKU, Quantity: line.Quantity, UnitAmountMinor: line.UnitPrice})
	}
	billing := billingOrShipping(req.Billing, shipping)
	callback := "/api/site/payments/"
	scope := url.PathEscape(projectID) + "/" + url.PathEscape(strings.TrimSpace(req.PaymentMethod))
	origin := s.resolveSiteOrigin(ctx, projectID, siteScope.SiteID)
	action, err := s.pay.Initiate(ctx, &paymentcontract.InitiateReq{
		ProjectID: projectID, ChannelCode: strings.TrimSpace(req.PaymentMethod), OrderID: created.ID, OrderNo: created.OrderNo, Currency: created.Currency, AmountMinor: created.Total,
		Customer: paymentcontract.Customer{Name: name, Email: email, Phone: phone}, Billing: paymentAddress(billing), Shipping: paymentAddress(shipping),
		Items: lineFacts, PaymentToken: req.PaymentToken, SessionID: req.PaymentSession, IPAddress: req.IPAddress, UserAgent: req.UserAgent,
		NotifyURL: origin + callback + "webhook/" + scope, ReturnURL: origin + callback + "return/" + scope, CancelURL: origin + safepath.LocalReturnPath(req.CancelURL),
	})
	if err != nil {
		res.PaymentError = cartenums.ErrPaymentFailed
		return res, nil
	}
	// 无跳转既可能是线下待付，也可能是回调已先于结算响应到达。只认订单实际入账时间。
	if action != nil && action.Type == "none" {
		current, err := s.orders.GetOrderByNo(ctx, &ordercontract.GetOrderByNoReq{ProjectID: projectID, OrderNo: created.OrderNo})
		if err != nil || current == nil {
			res.PaymentError = cartenums.ErrPaymentFailed
			return res, nil
		}
		res.Status, res.Paid = current.Status, current.PaidAt != nil
	}
	res.Action, res.Cookie = action, s.emptyCookie()
	return res, nil
}

func paymentAddress(in ordercontract.OrderAddress) paymentcontract.Address {
	return paymentcontract.Address{Name: in.Name, Phone: in.Phone, Address: in.Address, Address2: in.District, City: in.City, State: in.Province, PostalCode: in.Zip, Country: in.Country}
}

func billingOrShipping(billing, shipping ordercontract.OrderAddress) ordercontract.OrderAddress {
	if strings.TrimSpace(billing.Name) == "" && strings.TrimSpace(billing.Address) == "" {
		return shipping
	}
	return billing
}

func (s *Service) emptyCookie() string {
	cookie, err := s.codec.encode(cartPayload{V: cartCookieVersion})
	if err != nil {

		return ""
	}
	return cookie
}

const (
	freePaymentMethod = "free"

	freePaymentMethodTitle = "无需支付（0 元订单）"

	freeTransactionIDPrefix = "FREE-"
)
