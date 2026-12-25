package orderservice

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"math"
	"math/big"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils/money"
)

// 订单创建：请求校验、草稿聚合、库存预占与会员/优惠分摊。

const (
	maxOrderItems = 100

	maxItemQuantity = 100000
)

func (s *Service) CreateOrder(ctx context.Context, req *orderdto.CreateOrderReq) (res *orderdto.CreateOrderResp, err error) {
	return s.createOrder(ctx, req, ordermodel.CreatedViaCheckout)
}

func (s *Service) CreateAPIOrder(ctx context.Context, req *orderdto.CreateOrderReq) (res *orderdto.CreateOrderResp, err error) {
	return s.createOrder(ctx, req, ordermodel.CreatedViaAPI)
}

func (s *Service) CreateAdminOrder(ctx context.Context, req *orderdto.CreateOrderReq) (res *orderdto.CreateOrderResp, err error) {
	return s.createOrder(ctx, req, ordermodel.CreatedViaAdmin)
}

func (s *Service) createOrder(ctx context.Context, req *orderdto.CreateOrderReq, createdVia string) (res *orderdto.CreateOrderResp, err error) {
	if err = validateCreateOrderReq(req); err != nil {
		return nil, err
	}

	if err = s.validateOrderCurrency(ctx, req); err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(req.ProjectID)

	existing, err := s.orderByRequestID(ctx, projectID, req.RequestID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	draft, err := s.buildOrderDraft(ctx, req, projectID, createdVia)
	if err != nil {
		return nil, err
	}

	var pendingMail *usercontract.GuestAccountMail
	if err = s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		// 访客开号后的会员重算和库存预占都必须复用这条连接。
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return err
		}
		ctx := database.WithTxCtx(ctx, tx, projectID)
		// 若外层草稿已关联登录用户或既有邮箱账号，跳过重复查库（也不覆盖老账号资料）。
		if draft.head.UserID == nil {
			userID, mail, perr := s.provisionGuestAccountTx(ctx, tx, req)
			if perr != nil {
				return perr
			}
			if !sameUserID(userID, draft.head.UserID) {
				draft.head.UserID = userID
				s.applyLineMoney(ctx, draft, userID)
			}
			pendingMail = mail
		}
		if createdVia == ordermodel.CreatedViaCheckout {
			// 草稿在事务外生成；成交前再按共享锁下的状态核对，不能让旧购物车按旧价或已下架规格成交。
			current, err := s.product.CheckoutSnapshotsTx(ctx, tx, projectID, variantIDsOf(req))
			if err != nil {
				return err
			}
			for _, line := range draft.items {
				v := current[line.VariantID]
				if v == nil || v.ProductID != line.ProductID || v.SKU != line.SKU ||
					v.Price != line.UnitPrice || !bytes.Equal(line.SKULines, encodeSnapshotSKULines(v.SKULines)) {
					return orderenums.Err(orderenums.ErrVariantNotFound)
				}
			}
		}
		return s.persistOrderTx(ctx, tx, draft)
	}); err != nil {

		if database.IsUniqueViolation(err) {
			if dup, derr := s.orderByRequestID(ctx, projectID, req.RequestID); derr == nil && dup != nil {
				return dup, nil
			}
		}
		return nil, err
	}

	if pendingMail != nil && s.guest != nil && s.guest.SendGuestAccountMail(ctx, pendingMail) == nil {
		draft.accountMailed = true
	}
	if draft.head != nil && draft.head.ID > 0 {
		s.notifyOrderStatusMailHead(ctx, draft.head, ordermodel.OrderStatusPending)
	}

	return draft.response(), nil
}

func sameUserID(a, b *uint64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func validateCreateOrderReq(req *orderdto.CreateOrderReq) error {
	if req == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if strings.TrimSpace(req.ProjectID) == "" {
		return orderenums.Err(orderenums.ErrProjectRequired)
	}
	email := strings.TrimSpace(req.CustomerEmail)
	if email == "" {
		return orderenums.Err(orderenums.ErrCustomerEmailRequired)
	}
	if !strings.Contains(email, "@") || len(email) < 3 {
		return orderenums.Err(orderenums.ErrCustomerEmailInvalid)
	}
	if len(req.Items) == 0 {
		return orderenums.Err(orderenums.ErrItemsRequired)
	}
	if len(req.Items) > maxOrderItems {
		return orderenums.Err(orderenums.ErrItemLimitExceeded)
	}
	return nil
}

func (s *Service) validateOrderCurrency(ctx context.Context, req *orderdto.CreateOrderReq) error {
	want := strings.ToUpper(strings.TrimSpace(req.Currency))
	if want == "" || s.dict == nil {
		return nil
	}
	codes, err := s.listCurrencyCodes(ctx)
	if err != nil {
		return nil
	}
	if len(codes) == 0 {
		return nil
	}
	for _, c := range codes {
		if strings.EqualFold(strings.TrimSpace(c), want) {
			return nil
		}
	}
	return orderenums.Err(orderenums.ErrCurrencyUnknown)
}

func (s *Service) listCurrencyCodes(ctx context.Context) ([]string, error) {
	if s == nil || s.dict == nil {
		return nil, nil
	}
	s.currencyMu.Lock()
	cached := s.currencyCache
	s.currencyMu.Unlock()
	if cached != nil {
		return cached, nil
	}
	opts, lerr := s.dict.ListDictOptions(ctx, "currency")
	if lerr != nil {
		logger.Scene("order").Error(lerr, "币种字典读取失败，本次建单跳过币种校验")
		return nil, lerr
	}
	out := make([]string, 0, len(opts))
	seen := make(map[string]bool, len(opts))
	for _, o := range opts {
		code := strings.ToUpper(strings.TrimSpace(o.Code))
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	s.currencyMu.Lock()
	s.currencyCache = out
	s.currencyMu.Unlock()
	return out, nil
}

func (s *Service) orderByRequestID(ctx context.Context, projectID, requestID string) (*orderdto.CreateOrderResp, error) {
	reqID := strings.TrimSpace(requestID)
	if reqID == "" {
		return nil, nil
	}
	existing, err := s.orders.GetByRequestID(ctx, projectID, reqID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	return &orderdto.CreateOrderResp{
		ID: existing.ID, OrderNo: existing.OrderNo, Status: existing.Status,
		Total: existing.Total, Currency: existing.Currency, Duplicated: true,
	}, nil
}

const orderNoDefaultPrefix = "GWP"

func (s *Service) newOrderNo(ctx context.Context, projectID string) (no string, err error) {
	prefix := orderNoDefaultPrefix
	if settings, serr := s.GetOrderSettings(ctx, projectID); serr == nil && settings != nil {
		if p := strings.TrimSpace(settings.OrderNoPrefix); p != "" {
			prefix = p
		}
	}
	// 6 字节 CSPRNG（48 bit = 2.81e14 空间）+ uk_orders_no 唯一约束兜底，省去每次下单前的查重 SQL 往返。
	var buf [6]byte
	if _, rerr := rand.Read(buf[:]); rerr != nil {
		return "", rerr
	}
	return fmt.Sprintf("%s%s%012X", prefix, time.Now().Format("20060102"),
		uint64(buf[0])<<40|uint64(buf[1])<<32|uint64(buf[2])<<24|uint64(buf[3])<<16|uint64(buf[4])<<8|uint64(buf[5])), nil
}

func operatorTypeOf(createdVia string) string {
	if createdVia == ordermodel.CreatedViaAdmin {
		return ordermodel.OperatorTypeAdmin
	}
	return ordermodel.OperatorTypeCustomer
}

func defaultString(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func centsToYuanLabel(cents int64) string {
	return money.FormatCentsFixed(cents)
}

func marshalAttribution(a *orderdto.Attribution) (json.RawMessage, error) {
	if a == nil {
		return json.RawMessage("{}"), nil
	}
	b, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

type orderDraft struct {
	projectID     string
	head          *ordermodel.OrderEntity
	items         []*ordermodel.OrderItemEntity
	appliedCoupon *ordermodel.CouponEntity
	accountMailed bool
	now           time.Time

	subtotal       int64
	couponDiscount int64
	rulesDiscount  int64
	rulesApplied   []AppliedDiscount
	shippingTotal  int64
}

func (d *orderDraft) response() *orderdto.CreateOrderResp {
	return &orderdto.CreateOrderResp{
		ID: d.head.ID, OrderNo: d.head.OrderNo, Status: d.head.Status,
		Total: d.head.Total, Currency: d.head.Currency, Duplicated: false,
		AccountMailed: d.accountMailed,
	}
}

func (s *Service) buildOrderDraft(ctx context.Context, req *orderdto.CreateOrderReq, projectID, createdVia string) (*orderDraft, error) {
	now := time.Now()
	email := strings.TrimSpace(req.CustomerEmail)

	items, subtotal, err := s.buildOrderItems(ctx, req, projectID, now)
	if err != nil {
		return nil, err
	}

	currency := orderCurrencyOf(req)
	fx, err := s.orderFXSnapshot(ctx, projectID, currency, orderCurrency())
	if err != nil {
		return nil, err
	}
	var toOrderRate *big.Rat
	if fx != nil {
		if r, ok := new(big.Rat).SetString(strings.TrimSpace(fx.Rate)); ok && r.Sign() > 0 {
			toOrderRate = new(big.Rat).Inv(r)
		}
	}

	appliedCoupon, discount, err := s.resolveCoupon(ctx, projectID, req.CouponCode, subtotal, toOrderRate)
	if err != nil {
		return nil, err
	}

	if discount < 0 {
		discount = 0
	}
	if discount > subtotal {
		discount = subtotal
	}
	shipping := req.ShippingTotal
	if shipping < 0 {
		shipping = 0
	}

	userID := s.resolveDraftUserID(ctx, req)

	rulesApplied, rerr := s.evaluateDiscountRules(ctx, projectID, req, items, subtotal, userID, now)
	if rerr != nil {
		return nil, rerr
	}
	var rulesDiscount int64
	var freeShipping bool
	for _, a := range rulesApplied {
		rulesDiscount += a.Amount
		if a.FreeShipping {
			freeShipping = true
		}
	}
	if freeShipping {
		shipping = 0
	}

	orderNo, err := s.newOrderNo(ctx, projectID)
	if err != nil {
		return nil, err
	}
	returnWindowDays := 0
	if st, serr := s.GetOrderSettings(ctx, projectID); serr == nil && st != nil && st.ReturnWindowDays > 0 {
		returnWindowDays = st.ReturnWindowDays
	}

	var sourceSiteID *string
	if sid := strings.TrimSpace(req.SourceSiteID); sid != "" {
		sourceSiteID = &sid
	}
	sourceDomain := strings.ToLower(strings.TrimSpace(req.SourceDomain))
	head := &ordermodel.OrderEntity{
		ProjectID:                projectID,
		SourceSiteID:             sourceSiteID,
		SourceDomain:             sourceDomain,
		OrderNo:                  orderNo,
		Status:                   ordermodel.OrderStatusPending,
		ReturnWindowDaysSnapshot: returnWindowDays,

		UserID:        userID,
		CustomerEmail: email,
		CustomerName:  strings.TrimSpace(req.CustomerName),
		CustomerPhone: strings.TrimSpace(req.CustomerPhone),

		Currency: currency,

		Subtotal: subtotal,

		DiscountTotal: discount,
		ShippingTotal: shipping,
		TaxTotal:      0,
		ShipName:      strings.TrimSpace(req.Shipping.Name),
		ShipPhone:     strings.TrimSpace(req.Shipping.Phone),
		ShipProvince:  strings.TrimSpace(req.Shipping.Province),
		ShipCity:      strings.TrimSpace(req.Shipping.City),
		ShipDistrict:  strings.TrimSpace(req.Shipping.District),
		ShipAddress:   strings.TrimSpace(req.Shipping.Address),
		ShipZip:       strings.TrimSpace(req.Shipping.Zip),

		ShipCountry:        strings.TrimSpace(req.Shipping.Country),
		BillName:           strings.TrimSpace(req.Billing.Name),
		BillPhone:          strings.TrimSpace(req.Billing.Phone),
		BillProvince:       strings.TrimSpace(req.Billing.Province),
		BillCity:           strings.TrimSpace(req.Billing.City),
		BillDistrict:       strings.TrimSpace(req.Billing.District),
		BillAddress:        strings.TrimSpace(req.Billing.Address),
		BillZip:            strings.TrimSpace(req.Billing.Zip),
		BillCountry:        strings.TrimSpace(req.Billing.Country),
		PaymentMethod:      strings.TrimSpace(req.PaymentMethod),
		PaymentMethodTitle: strings.TrimSpace(req.PaymentMethodTitle),
		CreatedVia:         createdVia,
		IPAddress:          strings.TrimSpace(req.IPAddress),
		UserAgent:          strings.TrimSpace(req.UserAgent),
		RequestID:          strings.TrimSpace(req.RequestID),
		Remark:             strings.TrimSpace(req.Remark),
		AdminNote:          strings.TrimSpace(req.AdminNote),
		CreateBy:           req.CreateBy,
		CreateTime:         now,
		UpdateTime:         now,
	}
	if fx != nil {
		head.FXRate, head.FXRateID, head.FXBaseCode = &fx.Rate, &fx.RateID, fx.QuoteCode
	}

	if head.Attribution, err = marshalAttribution(req.Attribution); err != nil {
		return nil, err
	}

	d := &orderDraft{
		projectID:      projectID,
		head:           head,
		items:          items,
		appliedCoupon:  appliedCoupon,
		subtotal:       subtotal,
		couponDiscount: discount,
		rulesDiscount:  rulesDiscount,
		rulesApplied:   rulesApplied,
		shippingTotal:  shipping,
		now:            now,
	}

	s.applyLineMoney(ctx, d, userID)
	return d, nil
}

func (s *Service) applyLineMoney(ctx context.Context, d *orderDraft, userID *uint64) {
	if d == nil || d.head == nil {
		return
	}
	membership := s.resolveMembershipDiscount(ctx, d.projectID, userID, d.subtotal, d.couponDiscount)
	rulesDiscount := d.rulesDiscount
	if total := d.couponDiscount + membership + rulesDiscount; total > d.subtotal {
		rulesDiscount -= total - d.subtotal
		if rulesDiscount < 0 {
			rulesDiscount = 0
		}
	}
	allocateLineDiscounts(d.items, d.subtotal, d.couponDiscount+membership+rulesDiscount)
	d.head.MembershipDiscountTotal = membership
	d.head.DiscountTotal = d.couponDiscount
	d.head.Total = d.subtotal - d.couponDiscount - membership - rulesDiscount + d.shippingTotal
	// 阶段 E：冻结汇率同时写主币种金额快照（下单时锁定，之后汇率变动不影响）。
	rate := s.orderBaseRate(d.head)
	d.head.CustomerShippingFee = d.shippingTotal
	d.head.DiscountAmount = d.couponDiscount + membership + rulesDiscount
	d.head.BaseTotal = convertCents(d.head.Total, rate)
	d.head.BaseCustomerShippingFee = convertCents(d.shippingTotal, rate)
}

func (s *Service) resolveDraftUserID(ctx context.Context, req *orderdto.CreateOrderReq) *uint64 {
	if req == nil {
		return nil
	}
	if req.UserID != nil || s.guest == nil {
		return req.UserID
	}
	if req.ProvisionGuestAccount != nil && !*req.ProvisionGuestAccount {
		return nil
	}
	if uid, found, err := s.guest.LookupGuestAccount(ctx, strings.TrimSpace(req.CustomerEmail)); err == nil && found && uid != 0 {
		return &uid
	}
	return nil
}

func (s *Service) buildOrderItems(ctx context.Context, req *orderdto.CreateOrderReq, projectID string, now time.Time) ([]*ordermodel.OrderItemEntity, int64, error) {
	variantIDs := make([]string, 0, len(req.Items))
	for _, it := range req.Items {
		variantIDs = append(variantIDs, strings.TrimSpace(it.VariantID))
	}

	snapshots, err := s.resolveOrderSnapshots(ctx, req, projectID)
	if err != nil {
		return nil, 0, err
	}
	byID := make(map[string]*productcontract.VariantSnapshot, len(snapshots))
	for _, sn := range snapshots {
		byID[sn.VariantID] = sn
	}

	items := make([]*ordermodel.OrderItemEntity, 0, len(req.Items))
	var subtotal int64
	for _, it := range req.Items {
		vid := strings.TrimSpace(it.VariantID)
		if vid == "" {
			return nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
		}
		if it.Quantity <= 0 || it.Quantity > maxItemQuantity {
			return nil, 0, orderenums.Err(orderenums.ErrQuantityInvalid)
		}
		sn := byID[vid]
		if sn == nil {
			return nil, 0, fmt.Errorf("%w: %s", orderenums.Err(orderenums.ErrVariantNotFound), vid)
		}
		if sn.ProjectID != "" && sn.ProjectID != projectID {

			return nil, 0, orderenums.Err(orderenums.ErrVariantNotFound)
		}
		if !sn.Enabled {
			return nil, 0, orderenums.Err(orderenums.ErrVariantNotFound)
		}
		if sn.Price < 0 {
			return nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
		}
		if sn.Price > 0 && int64(it.Quantity) > math.MaxInt64/sn.Price {
			return nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
		}
		lineSubtotal := sn.Price * int64(it.Quantity)
		if lineSubtotal > math.MaxInt64-subtotal {
			return nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
		}
		subtotal += lineSubtotal
		item := &ordermodel.OrderItemEntity{
			ProductID:    sn.ProductID,
			VariantID:    sn.VariantID,
			ProductName:  sn.ProductName,
			VariantLabel: sn.VariantLabel,
			SKU:          sn.SKU,
			UnitPrice:    sn.Price,
			Quantity:     it.Quantity,
			LineSubtotal: lineSubtotal,
			LineDiscount: 0,
			LineTax:      0,
			LineTotal:    lineSubtotal,

			CategorySnapshot: json.Or(sn.CategorySnapshot, "[]"),
			BrandSnapshot:    sn.BrandSnapshot,
			ImageURL:         sn.ImageURL,
			IsBundle:         sn.IsBundle,
			SKULines:         encodeSnapshotSKULines(sn.SKULines),
			CreateTime:       now,
		}
		items = append(items, item)
	}
	return items, subtotal, nil
}

func (s *Service) resolveOrderSnapshots(ctx context.Context, req *orderdto.CreateOrderReq,
	projectID string) (list []*productcontract.VariantSnapshot, err error) {
	// 阶段 E：订单域只看 SKU 构成，不再解析发货仓；仓库维度经出库单 source_ref 交互。
	return s.product.VariantSnapshots(ctx, variantIDsOf(req), projectID)
}

func variantIDsOf(req *orderdto.CreateOrderReq) []string {
	out := make([]string, 0, len(req.Items))
	for _, it := range req.Items {
		out = append(out, strings.TrimSpace(it.VariantID))
	}
	return out
}

func (s *Service) resolveCoupon(ctx context.Context, projectID, couponCode string, subtotal int64, toOrderRate *big.Rat) (*ordermodel.CouponEntity, int64, error) {
	code := normalizeCouponCode(couponCode)
	if code == "" {
		return nil, 0, nil
	}
	ce, err := s.coupons.GetByCode(ctx, projectID, code)
	if err != nil {
		return nil, 0, err
	}
	if ce == nil {
		return nil, 0, orderenums.Err(orderenums.ErrCouponNotFound)
	}
	if reason := couponRuleCheckWithRate(ce, subtotal, time.Now(), toOrderRate); reason != "" {
		return nil, 0, errors.New(reason)
	}
	return ce, couponDiscountWithRate(ce, subtotal, toOrderRate), nil
}

func (s *Service) provisionGuestAccountTx(ctx context.Context, tx *gorm.DB, req *orderdto.CreateOrderReq) (*uint64, *usercontract.GuestAccountMail, error) {
	if req == nil {
		return nil, nil, nil
	}
	if req.UserID != nil || s.guest == nil {
		return req.UserID, nil, nil
	}

	if req.ProvisionGuestAccount != nil && !*req.ProvisionGuestAccount {
		return req.UserID, nil, nil
	}
	in := guestAccountInputFromOrder(req, s.orderMailSiteName(ctx, req.ProjectID))
	// 开号失败不应污染外层下单事务（PG 事务内任意 SQL 错误都会置为 25P02 aborted），用保存点隔离。
	const sp = "sp_order_guest_provision"
	hasSP := false
	if tx != nil {
		if spErr := tx.SavePoint(sp).Error; spErr != nil {
			logger.Scene("order").Error(spErr, "创建访客开号保存点失败")
			return req.UserID, nil, spErr
		}
		hasSP = true
	}
	gres, gerr := s.guest.EnsureGuestAccountTx(ctx, tx, in)
	if gerr != nil || gres == nil || gres.UserID == 0 {
		if hasSP {
			if rbErr := tx.RollbackTo(sp).Error; rbErr != nil {
				joined := errors.Join(gerr, rbErr)
				logger.Scene("order").Error(joined, "回滚访客开号保存点失败")
				return req.UserID, nil, joined
			}
		}
		if gerr != nil {
			logger.Scene("order").Error(gerr, "访客开号失败（不阻断下单）")
		}
		return req.UserID, nil, nil
	}
	id := gres.UserID
	return &id, gres.PendingMail, nil
}

// guestAccountInputFromOrder 按账单地址优先组装访客开号资料（账单地址整体留空时回退收货地址与客户联系信息）。
func guestAccountInputFromOrder(req *orderdto.CreateOrderReq, siteName string) *usercontract.GuestAccountInput {
	bill := req.Billing
	if strings.TrimSpace(bill.Name) == "" && strings.TrimSpace(bill.Phone) == "" &&
		strings.TrimSpace(bill.Address) == "" && strings.TrimSpace(bill.City) == "" &&
		strings.TrimSpace(bill.Province) == "" && strings.TrimSpace(bill.Country) == "" &&
		strings.TrimSpace(bill.Zip) == "" {
		bill = req.Shipping
	}
	name := firstNonEmpty(bill.Name, req.CustomerName, req.Shipping.Name)
	phone := firstNonEmpty(bill.Phone, req.CustomerPhone, req.Shipping.Phone)
	return &usercontract.GuestAccountInput{
		Email:      strings.TrimSpace(req.CustomerEmail),
		Name:       name,
		Phone:      phone,
		Country:    strings.TrimSpace(bill.Country),
		Province:   strings.TrimSpace(bill.Province),
		City:       strings.TrimSpace(bill.City),
		District:   strings.TrimSpace(bill.District),
		Address:    strings.TrimSpace(bill.Address),
		Postcode:   strings.TrimSpace(bill.Zip),
		SiteName:   strings.TrimSpace(siteName),
		Locale:     strings.TrimSpace(req.Locale),
		RegisterIP: strings.TrimSpace(req.IPAddress),
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func orderCurrencyOf(req *orderdto.CreateOrderReq) string {
	if req != nil {
		if v := strings.ToUpper(strings.TrimSpace(req.Currency)); v != "" {
			return v
		}
	}
	return orderCurrency()
}

func orderCurrency() string {
	if v := strings.TrimSpace(i18n.GetDefaultCurrency()); v != "" {
		return v
	}
	return "CNY"
}

func (s *Service) persistOrderTx(ctx context.Context, tx *gorm.DB, d *orderDraft) error {
	if len(d.rulesApplied) > 0 {
		rows := make([]*ordermodel.OrderDiscountDetailEntity, 0, len(d.rulesApplied))
		for _, a := range d.rulesApplied {
			rows = append(rows, &ordermodel.OrderDiscountDetailEntity{
				RuleID: a.RuleID, RuleName: a.RuleName, Kind: a.Kind, Amount: a.Amount,
			})
		}
		if raw, err := json.Marshal(rows); err == nil {
			d.head.DiscountDetails = raw
		}
	}
	if cerr := s.orders.CreateTx(ctx, tx, d.head); cerr != nil {
		return cerr
	}
	for _, it := range d.items {
		it.OrderID = d.head.ID
	}
	if cerr := s.items.CreateBatchTx(ctx, tx, d.items); cerr != nil {
		return cerr
	}
	if lerr := s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
		OrderID:      d.head.ID,
		FromStatus:   "",
		ToStatus:     ordermodel.OrderStatusPending,
		OperatorType: operatorTypeOf(d.head.CreatedVia),
		OperatorID:   d.head.CreateBy,
		Remark:       "建单",
		CreateTime:   d.now,
	}); lerr != nil {
		return lerr
	}
	var toOrderRate *big.Rat
	if d.head.FXRate != nil {
		if r := s.orderBaseRate(d.head); r.Sign() > 0 {
			toOrderRate = new(big.Rat).Inv(r)
		}
	}
	if rerr := s.redeemCouponTx(ctx, tx, d.appliedCoupon, d.head.ID, d.head.OrderNo, d.subtotal, d.couponDiscount, d.head.UserID, d.now, toOrderRate); rerr != nil {
		return rerr
	}

	return s.reserveStockTx(ctx, tx, d)
}

func (s *Service) reserveStockTx(ctx context.Context, tx *gorm.DB, d *orderDraft) error {
	if s.inventory == nil {
		return nil
	}
	lines := make([]inventorycontract.ReserveStockLine, 0, len(d.items))
	for _, it := range d.items {
		// 按冻结的 SKU 构成逐项预占：库存侧按扣减优先级跨仓拆分（订单不指定仓）。
		for _, l := range ordermodel.DecodeSKULines(it.SKULines) {
			lines = append(lines, inventorycontract.ReserveStockLine{
				ProductID: it.ProductID,
				VariantID: it.VariantID,
				SKUCode:   l.SKUCode,
				Quantity:  l.Qty * it.Quantity,
			})
		}
	}
	if len(lines) == 0 {
		return nil
	}
	rErr := s.inventory.ReserveStockTx(ctx, tx, &inventorycontract.ReserveStockReq{
		ProjectID:  d.projectID,
		SourceType: "order",
		SourceRef:  d.head.OrderNo,
		Remark:     "订单预占",
		Lines:      lines,
	})
	if rErr == nil {
		return nil
	}
	return mapStockError(rErr)
}

func mapStockError(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "ErrStockLow"):
		return orderenums.Err(orderenums.ErrStockInsufficient)
	case strings.Contains(msg, "ErrReserveLow"):

		return orderenums.Err(orderenums.ErrStockUnavailable)
	case strings.HasPrefix(msg, "Err") || strings.HasPrefix(msg, "order.err."):

		return err
	default:

		return orderenums.Err(orderenums.ErrStockUnavailable)
	}
}

func allocateLineDiscounts(items []*ordermodel.OrderItemEntity, subtotal, discount int64) {
	if len(items) == 0 {
		return
	}
	if discount <= 0 || subtotal <= 0 {
		for _, it := range items {
			it.LineDiscount = 0
			it.LineTotal = it.LineSubtotal
		}
		return
	}
	last := len(items) - 1
	var allocated int64
	for i, it := range items {
		if i == last {
			continue
		}
		it.LineDiscount = mulDivInt64(discount, it.LineSubtotal, subtotal)
		if it.LineDiscount > it.LineSubtotal {

			it.LineDiscount = it.LineSubtotal
		}
		allocated += it.LineDiscount
	}

	rest := discount - allocated
	if rest < 0 {
		rest = 0
	}
	items[last].LineDiscount = min64(rest, items[last].LineSubtotal)

	deficit := rest - items[last].LineDiscount
	for i := last - 1; i >= 0 && deficit > 0; i-- {
		room := items[i].LineSubtotal - items[i].LineDiscount
		if room <= 0 {
			continue
		}
		add := min64(room, deficit)
		items[i].LineDiscount += add
		deficit -= add
	}

	for _, it := range items {

		if it.LineDiscount < 0 {
			it.LineDiscount = 0
		}
		if it.LineDiscount > it.LineSubtotal {
			it.LineDiscount = it.LineSubtotal
		}
		it.LineTotal = it.LineSubtotal - it.LineDiscount
	}
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func mulDivInt64(a, b, denom int64) int64 {
	if a == 0 || b == 0 || denom == 0 {
		return 0
	}
	num := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	q := new(big.Int).Quo(num, big.NewInt(denom))
	if !q.IsInt64() {
		if q.Sign() < 0 {
			return math.MinInt64
		}
		return math.MaxInt64
	}
	return q.Int64()
}

func lineRefundAmount(it *ordermodel.OrderItemEntity, qty int) int64 {
	if it == nil || qty <= 0 {
		return 0
	}
	if it.Quantity <= 0 {
		return 0
	}
	return mulDivInt64(it.LineTotal, int64(qty), int64(it.Quantity))
}

func membershipDiscountAmount(subtotal, remaining, percent int64) int64 {
	if percent <= 0 || subtotal <= 0 || remaining <= 0 {
		return 0
	}
	if percent > 100 {
		percent = 100
	}
	amount := mulDivInt64(subtotal, percent, 100)
	if amount > remaining {
		amount = remaining
	}
	if amount < 0 {
		return 0
	}
	return amount
}

func (s *Service) resolveMembershipDiscount(ctx context.Context, projectID string, userID *uint64, subtotal, couponDiscount int64) (discount int64) {
	if s.membership == nil || userID == nil || *userID == 0 {
		return 0
	}
	if strings.TrimSpace(projectID) == "" {
		return 0
	}
	member, err := s.membership.Resolve(ctx, projectID, *userID)
	if err != nil {
		logger.Scene("order").
			With("projectId", projectID).With("userId", *userID).
			Warn("会员身份解析失败，本单按无会员折扣建单（折扣降级为 0，不拒单）")
		return 0
	}
	if member == nil {
		return 0
	}
	remaining := subtotal - couponDiscount
	if remaining < 0 {
		remaining = 0
	}
	return membershipDiscountAmount(subtotal, remaining, member.DiscountPercent)
}
