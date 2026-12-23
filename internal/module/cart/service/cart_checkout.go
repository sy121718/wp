package cartservice

import (
	"context"
	"net/url"
	"strings"
	"time"

	"go_wp/internal/module/cart/dto"
	"go_wp/internal/module/cart/enums"
	"go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	paymentcontract "go_wp/internal/module/payment/contract"
	"go_wp/pkg/web/safepath"
)

func (s *Service) Checkout(ctx context.Context, req *cartdto.CartCheckoutReq) (res *cartdto.CheckoutResp, err error) {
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
	s.rememberCartEmail(ctx, projectID, req.Tracking.Visitor, email)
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
		items = append(items, ordercontract.OrderItemReq{VariantID: l.VariantID, Quantity: l.Quantity})
	}

	now := time.Now()

	policy := s.shippingPolicyOf(ctx, projectID)
	subtotal := int64(0)
	ruleFreeShipping := false
	if policy.BaseFeeCents > 0 && policy.FreeThresholdCents > 0 {
		subtotal = s.cartSubtotalOf(ctx, projectID, lines)
		if s.orders != nil && subtotal > 0 {
			var discount int64
			if code := strings.TrimSpace(req.CouponCode); code != "" {
				var uid uint64
				if req.UserID != nil {
					uid = *req.UserID
				}
				if cv, cerr := s.orders.ValidateCoupon(ctx, &orderdto.CouponValidateReq{
					ProjectID: projectID, Code: code, Subtotal: subtotal, UserID: uid,
				}); cerr == nil && cv != nil && cv.Usable && cv.DiscountAmount > 0 {
					discount += cv.DiscountAmount
				}
			}
			if quote, qerr := s.orders.QuoteDiscountRules(ctx, &ordercontract.DiscountQuoteReq{
				ProjectID: projectID, CustomerEmail: email, PaymentMethod: strings.TrimSpace(req.PaymentMethod),
				UserID: req.UserID, Items: items,
			}); qerr == nil && quote != nil {
				if quote.Amount > 0 {
					discount += quote.Amount
				}
				ruleFreeShipping = quote.FreeShipping
			}
			subtotal -= discount
			if subtotal < 0 {
				subtotal = 0
			}
		}
	}
	shippingTotal := int64(0)
	if !ruleFreeShipping {
		shippingTotal = s.shippingTotalOf(ctx, projectID, req.UserID, subtotal, policy)
	}
	siteScope := SiteScopeFromContext(ctx)
	created, err := s.orders.CreateOrder(ctx, &ordercontract.CreateOrderReq{
		ProjectID:     projectID,
		SourceSiteID:  siteScope.SiteID,
		SourceDomain:  siteScope.Domain,
		CustomerEmail: email,
		CustomerName:  name,
		CustomerPhone: phone,
		Items:         items,
		Shipping:      shipping,
		Billing:       billingOrShipping(req.Billing, shipping),
		ShippingTotal: shippingTotal,

		PaymentMethod: strings.TrimSpace(req.PaymentMethod),
		Remark:        strings.TrimSpace(req.Remark),
		RequestID:     strings.TrimSpace(req.RequestID),
		Locale:        req.Locale,

		CouponCode: strings.TrimSpace(req.CouponCode),

		Attribution: buildAttribution(req.Tracking, req.UserAgent, now),
		UserID:      req.UserID,
		IPAddress:   req.IPAddress,
		UserAgent:   req.UserAgent,
	})
	if err != nil {
		return nil, err
	}

	res = &cartdto.CheckoutResp{
		OrderID:       created.ID,
		OrderNo:       created.OrderNo,
		Status:        created.Status,
		Total:         created.Total,
		Currency:      created.Currency,
		Email:         email,
		AccountMailed: created.AccountMailed,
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
		s.markCartCompleted(ctx, projectID, req.Tracking.Visitor)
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
	s.markCartCompleted(ctx, projectID, req.Tracking.Visitor)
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
