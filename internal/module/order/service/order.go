package orderservice

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	giftcardcontract "go_wp/internal/module/giftcard/contract"
	projectcontract "go_wp/internal/module/project/contract"
	webhookcontract "go_wp/internal/module/webhook/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/risk"
	"go_wp/pkg/web/actor"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	productenums "go_wp/internal/module/product/enums"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/task"
	"go_wp/pkg/utils"
	"reflect"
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
	req.RequirePublished = createdVia == ordermodel.CreatedViaCheckout
	isCard := giftMethod(req.PaymentMethod)
	if isCard && (!s.enabledFeatures(req.ProjectID, req.SourceSiteID).Has(projectcontract.FeatureGiftCard) || !strings.HasPrefix(strings.TrimSpace(req.PaymentMethod), giftcardcontract.MethodPrefix) || createdVia != ordermodel.CreatedViaCheckout || req.ExpectedCheckout == nil || req.AuthenticatedUserID == nil || *req.AuthenticatedUserID == 0 || !sameUserID(req.AuthenticatedUserID, req.UserID) || req.SourceSiteID == "" || req.RequestID == "" || s.giftCards == nil) {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	existing, err := s.orderByRequestID(ctx, req)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	if req.ExpectedCheckout != nil && req.ExpectedCheckout.ExistingOrderID > 0 {
		return nil, orderenums.Err(orderenums.ErrPurchaseChanged)
	}

	draft, err := s.buildOrderDraft(ctx, req, projectID, createdVia, nil)
	if err != nil {
		if existing, replayErr := s.orderByRequestID(ctx, req); replayErr == nil && existing != nil {
			return existing, nil
		}
		return nil, err
	}
	if req.ExpectedCheckout != nil && !reflect.DeepEqual(checkoutQuoteOf(req, draft), req.ExpectedCheckout) {
		return nil, orderenums.Err(orderenums.ErrPurchaseChanged)
	}

	// 访客结账由购物车或活动入口检查。后台和 API 按已核价商品所属工程、操作人检查，不采信客户或自报来源站点。
	if createdVia != ordermodel.CreatedViaCheckout {
		subject := risk.Subject{Project: draft.projectID}
		if id := actor.From(ctx).ID; id > 0 {
			subject.Account = strconv.FormatInt(id, 10)
		}
		if err := risk.Check(ctx, risk.CreateOrder, subject); err != nil {
			return nil, err
		}
	}
	var paid *orderdto.OrderPaidEvent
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
				if !req.PricingIdentityFrozen {
					if err := s.applyLineMoney(ctx, draft, userID); err != nil {
						return err
					}
					if err := s.applyTaxes(ctx, draft, req); err != nil {
						return err
					}
				}
			}
			pendingMail = mail
		}
		if err := s.verifyPurchaseDraftTx(ctx, tx, req, draft.items); err != nil {
			return err
		}

		if req.ExpectedCheckout != nil {
			fresh, err := s.buildOrderDraft(ctx, req, projectID, createdVia, nil)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(checkoutQuoteOf(req, fresh), req.ExpectedCheckout) {
				return orderenums.Err(orderenums.ErrPurchaseChanged)
			}
			fresh.head.UserID = draft.head.UserID
			draft = fresh
		}
		const consumers = projectcontract.FeatureMemberContent | projectcontract.FeatureLoyalty | projectcontract.FeatureAffiliate | projectcontract.FeatureSubscription | projectcontract.FeatureFunnel
		mask := s.enabledFeatures(projectID, req.SourceSiteID) & consumers
		if isCard {
			mask |= projectcontract.FeatureGiftCard
		}
		track := req.SourceSiteID != "" && mask != 0
		draft.head.HasBenefitFact = &track
		if err := s.persistOrderTx(ctx, tx, draft); err != nil {
			return err
		}
		if err := s.createBenefitIdentityTx(ctx, tx, draft.head, mask, req.AuthenticatedUserID, req.AcquisitionActorKey, req.AcquisitionID); err != nil {
			return err
		}
		if isCard {
			return s.chargeGiftCardTx(ctx, tx, draft.head, *req.AuthenticatedUserID, &paid)
		}
		return nil
	}); err != nil {
		// 已中止事务已回滚后再恢复同身份的首个成功订单；不能在 aborted 连接里查询。
		if existing, replayErr := s.orderByRequestID(ctx, req); replayErr == nil && existing != nil {
			return existing, nil
		}
		return nil, err
	}

	// 跨模块外层事务尚未提交时，通知不能先于订单与其业务期次生效。
	notify := func(notifyCtx context.Context) {
		if pendingMail != nil && s.guest != nil {
			if mailErr := s.guest.SendGuestAccountMail(notifyCtx, pendingMail); mailErr != nil {
				logger.Scene("order").Error(mailErr, "发送订单访客账号通知失败")
			} else if !task.InTxScope(ctx) {
				draft.accountMailed = true
			}
		}
		if paid != nil {
			s.dispatchEvent(notifyCtx, webhookcontract.EventOrderPaid, paid)
			s.notifyOrderStatusMailHead(notifyCtx, draft.head, ordermodel.OrderStatusPaid)
		} else if draft.head != nil && draft.head.ID > 0 {
			s.notifyOrderStatusMailHead(notifyCtx, draft.head, ordermodel.OrderStatusPending)
		}
	}
	if task.InTxScope(ctx) {
		after := func() {
			// 已提交连接不能继续用于邮件服务查询，重新建立有界通知上下文。
			notifyCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			notify(notifyCtx)
		}
		if !task.AfterCommit(ctx, after) {
			after()
		}
	} else {
		notify(ctx)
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
		return err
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

func (s *Service) orderByRequestID(ctx context.Context, req *orderdto.CreateOrderReq) (*orderdto.CreateOrderResp, error) {
	existing, err := s.scopedRequestOrder(ctx, req)
	if err != nil || existing == nil {
		return nil, err
	}
	return &orderdto.CreateOrderResp{ID: existing.ID, OrderNo: existing.OrderNo, Status: existing.Status, Total: existing.Total, Currency: existing.Currency, Duplicated: true}, nil
}
func checkoutActorHash(key string) string {
	if key == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// scopedRequestOrder 在重新计价之前恢复同一请求；站点、币种与客人归属任一不符均不泄露已有订单。
func (s *Service) scopedRequestOrder(ctx context.Context, req *orderdto.CreateOrderReq) (*ordermodel.OrderEntity, error) {
	if req == nil || strings.TrimSpace(req.RequestID) == "" {
		return nil, nil
	}
	existing, err := s.orders.GetByRequestID(ctx, strings.TrimSpace(req.ProjectID), strings.TrimSpace(req.RequestID))
	if err != nil || existing == nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(existing.CustomerEmail), strings.TrimSpace(req.CustomerEmail)) || ptrString(existing.SourceSiteID) != strings.TrimSpace(req.SourceSiteID) || !strings.EqualFold(existing.Currency, orderCurrencyOf(req)) {
		return nil, orderenums.Err(orderenums.ErrPurchaseChanged)
	}
	if req.UserID != nil && (existing.UserID == nil || *req.UserID != *existing.UserID) {
		return nil, orderenums.Err(orderenums.ErrPurchaseChanged)
	}
	if giftMethod(existing.PaymentMethod) || giftMethod(req.PaymentMethod) {
		if existing.PaymentMethod != strings.TrimSpace(req.PaymentMethod) || req.AuthenticatedUserID == nil || !sameUserID(existing.UserID, req.AuthenticatedUserID) || existing.PaidAt == nil || existing.Status == ordermodel.OrderStatusCancelled || existing.Status == ordermodel.OrderStatusRefunded {
			return nil, orderenums.Err(orderenums.ErrPurchaseChanged)
		}
	}
	if existing.CheckoutActorHash != "" && existing.CheckoutActorHash != checkoutActorHash(req.CheckoutActorKey) {
		if req.UserID == nil || existing.UserID == nil || *req.UserID != *existing.UserID {
			return nil, orderenums.Err(orderenums.ErrPurchaseChanged)
		}
	}
	return existing, nil
}
func ptrString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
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
	projectID        string
	head             *ordermodel.OrderEntity
	items            []*ordermodel.OrderItemEntity
	appliedCoupon    *ordermodel.CouponEntity
	couponAssessment *couponAssessment
	couponScope      couponScope
	accountMailed    bool
	allowUnreserved  bool
	now              time.Time

	subtotal          int64
	couponDiscount    int64
	rulesDiscount     int64
	rulesApplied      []AppliedDiscount
	shippingTotal     int64
	shippingBase      int64
	shippingThreshold int64
	member            *membershipcontract.Membership
	couponBasis       json.RawMessage
	ruleBasis         json.RawMessage
}

func (d *orderDraft) response() *orderdto.CreateOrderResp {
	return &orderdto.CreateOrderResp{
		ID: d.head.ID, OrderNo: d.head.OrderNo, Status: d.head.Status,
		Total: d.head.Total, Currency: d.head.Currency, Duplicated: false,
		AccountMailed: d.accountMailed,
		ReserveStatus: normalizeReserveStatus(d.head.ReserveStatus),
		FulfillError:  d.head.FulfillError,
	}
}

func (s *Service) buildOrderDraft(ctx context.Context, req *orderdto.CreateOrderReq, projectID, createdVia string, quoted *productcontract.PurchaseQuote) (*orderDraft, error) {
	now := time.Now()
	email := strings.TrimSpace(req.CustomerEmail)

	var items []*ordermodel.OrderItemEntity
	var subtotal int64
	var err error
	if quoted != nil {
		items, subtotal, err = orderItemsFromQuote(quoted, now)
	} else {
		items, subtotal, err = s.buildOrderItems(ctx, req, projectID, now)
	}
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

	userID, err := s.resolveDraftUserID(ctx, req)
	if err != nil {
		return nil, err
	}
	assessment, err := s.resolveOrderCoupon(ctx, req, items, subtotal, userID, toOrderRate, createdVia == ordermodel.CreatedViaCheckout)
	if err != nil {
		return nil, err
	}
	var appliedCoupon *ordermodel.CouponEntity
	discount := int64(0)
	if assessment != nil {
		appliedCoupon = assessment.Coupon
		discount = assessment.Discount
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

	rules, err := s.listDiscountRulesCached(ctx, projectID, req.SourceSiteID)
	if err != nil {
		return nil, err
	}
	rulesApplied, rerr := s.evaluateDiscountRules(ctx, projectID, req, rules, items, subtotal, userID, now)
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
	allowUnreserved := false
	if st, serr := s.GetOrderSettings(ctx, projectID); serr == nil && st != nil {
		if st.ReturnWindowDays > 0 {
			returnWindowDays = st.ReturnWindowDays
		}
		allowUnreserved = st.AllowUnreservedOrder
	}

	var sourceSiteID *string
	if sid := strings.TrimSpace(req.SourceSiteID); sid != "" {
		sourceSiteID = &sid
	}
	sourceDomain := strings.ToLower(strings.TrimSpace(req.SourceDomain))
	head := &ordermodel.OrderEntity{
		CheckoutActorHash:        checkoutActorHash(req.CheckoutActorKey),
		ProjectID:                projectID,
		SourceSiteID:             sourceSiteID,
		SourceDomain:             sourceDomain,
		OrderNo:                  orderNo,
		Status:                   ordermodel.OrderStatusPending,
		ReserveStatus:            ordermodel.ReserveStatusReserved,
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
		projectID:        projectID,
		head:             head,
		items:            items,
		appliedCoupon:    appliedCoupon,
		couponAssessment: assessment,
		couponScope:      couponScope{Country: req.Shipping.Country, Province: req.Shipping.Province, SiteID: req.SourceSiteID, AuthenticatedUserID: req.AuthenticatedUserID, Items: items, Subtotal: subtotal, Email: req.CustomerEmail, Authenticated: req.AuthenticatedUserID != nil && *req.AuthenticatedUserID > 0, UserID: userID, Rate: toOrderRate},
		allowUnreserved:  allowUnreserved,
		subtotal:         subtotal,
		couponDiscount:   discount,
		rulesDiscount:    rulesDiscount,
		rulesApplied:     rulesApplied,
		shippingTotal:    shipping,
		now:              now,
	}

	if appliedCoupon != nil {
		basis := *appliedCoupon
		basis.UsedCount = 0
		basis.UpdateTime = time.Time{}
		d.couponBasis, err = json.Marshal(basis)
		if err != nil {
			return nil, err
		}
	}
	// 保留实际规则依据，避免同金额换规则或资格变化被忽略。
	d.ruleBasis, err = json.Marshal(rules)
	if err != nil {
		return nil, err
	}
	if err = s.applyLineMoney(ctx, d, userID); err != nil {
		return nil, err
	}
	if req.AutomaticShipping {
		if s.projects != nil {
			policy, err := s.projects.ShippingPolicyOf(ctx, projectID)
			if err != nil {
				return nil, err
			}
			d.shippingBase, d.shippingThreshold = policy.BaseFeeCents, policy.FreeThresholdCents
		}
		d.shippingTotal = d.shippingBase
		net := d.subtotal - d.head.DiscountAmount
		if freeShipping || d.member != nil && d.member.FreeShipping || d.shippingThreshold > 0 && net >= d.shippingThreshold {
			d.shippingTotal = 0
		}
		// 运费重算不再次读取会员，也不改变已分配的商品折扣。
		d.head.ShippingTotal = d.shippingTotal
		d.head.CustomerShippingFee = d.shippingTotal
		if d.shippingTotal < 0 || net > math.MaxInt64-d.shippingTotal {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		d.head.Total = net + d.shippingTotal
		d.head.BaseTotal = convertCents(d.head.Total, s.orderBaseRate(d.head))
		d.head.BaseCustomerShippingFee = convertCents(d.shippingTotal, s.orderBaseRate(d.head))
	}
	if err := s.applyTaxes(ctx, d, req); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) applyLineMoney(ctx context.Context, d *orderDraft, userID *uint64) error {
	if d == nil || d.head == nil {
		return nil
	}
	var member *membershipcontract.Membership
	if s.membership != nil && userID != nil && *userID > 0 {
		var err error
		member, err = s.membership.Resolve(ctx, d.projectID, *userID)
		if err != nil && facing.KeyOf(err) != membershipcontract.ErrNotConfigured {
			return err
		}
	}
	d.member = member
	membership := int64(0)
	if member != nil {
		membership = membershipDiscountAmount(d.subtotal, d.subtotal-d.couponDiscount, member.DiscountPercent)
	}
	rulesDiscount, err := allocateFrozenOrderDiscounts(d, membership)
	if err != nil {
		return err
	}
	d.rulesDiscount = rulesDiscount
	net := d.subtotal - d.couponDiscount - membership - rulesDiscount
	if net < 0 || d.shippingTotal < 0 || net > math.MaxInt64-d.shippingTotal {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}

	d.head.MembershipDiscountTotal = membership
	d.head.DiscountTotal = d.couponDiscount
	d.head.Total = d.subtotal - d.couponDiscount - membership - rulesDiscount + d.shippingTotal
	// 阶段 E：冻结汇率同时写主币种金额快照（下单时锁定，之后汇率变动不影响）。
	rate := s.orderBaseRate(d.head)
	d.head.CustomerShippingFee = d.shippingTotal
	d.head.DiscountAmount = d.couponDiscount + membership + rulesDiscount
	d.head.BaseTotal = convertCents(d.head.Total, rate)
	d.head.BaseCustomerShippingFee = convertCents(d.shippingTotal, rate)
	return nil
}

func (s *Service) resolveDraftUserID(ctx context.Context, req *orderdto.CreateOrderReq) (*uint64, error) {
	if req == nil {
		return nil, nil
	}
	if req.PricingIdentityFrozen {
		return req.PricingUserID, nil
	}
	if req.UserID != nil || s.guest == nil {
		return req.UserID, nil
	}
	if req.ProvisionGuestAccount != nil && !*req.ProvisionGuestAccount {
		return nil, nil
	}
	uid, found, err := s.guest.LookupGuestAccount(ctx, strings.TrimSpace(req.CustomerEmail))
	if err != nil {
		return nil, err
	}
	if found && uid != 0 {
		return &uid, nil
	}
	return nil, nil
}

func (s *Service) buildOrderItems(ctx context.Context, req *orderdto.CreateOrderReq, projectID string, now time.Time) ([]*ordermodel.OrderItemEntity, int64, error) {
	quote, err := s.product.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: projectID, SiteID: req.SourceSiteID, PublishedOnly: req.RequirePublished}, purchaseLinesOf(req.Items))
	if err != nil {
		if facing.KeyOf(err) == productenums.ErrNotFound {
			return nil, 0, orderenums.Err(orderenums.ErrVariantNotFound)
		}
		return nil, 0, err
	}
	if err := validatePurchaseAvailability(quote); err != nil {
		return nil, 0, err
	}
	return orderItemsFromQuote(quote, now)
}

// 结账和下单重验均使用最新报价。购物车读取会试算待调整行的优惠，不能在共享金额转换时拒绝。
func validatePurchaseAvailability(quote *productcontract.PurchaseQuote) error {
	if quote == nil {
		return orderenums.Err(orderenums.ErrVariantNotFound)
	}
	for _, line := range quote.Lines {
		if line == nil || line.Variant == nil {
			return orderenums.Err(orderenums.ErrVariantNotFound)
		}
		if line.Available != nil && line.Quantity > *line.Available {
			return orderenums.Err(orderenums.ErrStockInsufficient)
		}
	}
	return nil
}
func purchaseLinesOf(items []orderdto.OrderItemReq) []productcontract.PurchaseLineReq {
	out := make([]productcontract.PurchaseLineReq, 0, len(items))
	for _, it := range items {
		out = append(out, productcontract.PurchaseLineReq{LineID: it.LineID, VariantID: strings.TrimSpace(it.VariantID), Quantity: it.Quantity, Selections: it.Selections})
	}
	return out
}
func orderItemsFromQuote(quote *productcontract.PurchaseQuote, now time.Time) ([]*ordermodel.OrderItemEntity, int64, error) {
	if quote == nil {
		return nil, 0, orderenums.Err(orderenums.ErrVariantNotFound)
	}
	items := make([]*ordermodel.OrderItemEntity, 0, len(quote.Lines))
	for _, q := range quote.Lines {
		if q == nil || q.Variant == nil {
			return nil, 0, orderenums.Err(orderenums.ErrVariantNotFound)
		}
		sn := q.Variant
		frozen, err := json.Marshal(q.Snapshot)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, &ordermodel.OrderItemEntity{ProductID: sn.ProductID, VariantID: sn.VariantID, ProductName: sn.ProductName, VariantLabel: sn.VariantLabel, SKU: sn.SKU, UnitPrice: q.UnitPrice, Quantity: q.Quantity, LineSubtotal: q.LineTotal, LineTotal: q.LineTotal, CategorySnapshot: json.Or(sn.CategorySnapshot, "[]"), BrandSnapshot: sn.BrandSnapshot, ImageURL: sn.ImageURL, IsBundle: sn.IsBundle, SKULines: encodeSnapshotSKULines(sn.SKULines), PurchaseSnapshot: frozen, CreateTime: now})
	}
	return items, quote.Subtotal, nil
}
func (s *Service) verifyPurchaseDraftTx(ctx context.Context, tx *gorm.DB, req *orderdto.CreateOrderReq, items []*ordermodel.OrderItemEntity) error {
	quote, err := s.product.QuotePurchaseLinesTx(ctx, tx, productcontract.PurchaseScope{ProjectID: req.ProjectID, SiteID: req.SourceSiteID, PublishedOnly: req.RequirePublished}, purchaseLinesOf(req.Items))
	if err != nil {
		if facing.KeyOf(err) == productenums.ErrNotFound {
			return orderenums.Err(orderenums.ErrPurchaseChanged)
		}
		return err
	}
	if err := validatePurchaseAvailability(quote); err != nil {
		return err
	}
	if len(quote.Lines) != len(items) {
		return orderenums.Err(orderenums.ErrVariantNotFound)
	}
	for i, q := range quote.Lines {
		line := items[i]
		var stored productcontract.PurchaseSnapshot
		if json.Unmarshal(line.PurchaseSnapshot, &stored) != nil {
			return orderenums.Err(orderenums.ErrPurchaseChanged)
		}
		expectedPrice := q.UnitPrice
		if stored.OverrideUnitPrice != nil {
			expectedPrice = *stored.OverrideUnitPrice
		}
		stored.OverrideUnitPrice = nil
		original, err := json.Marshal(stored)
		if err != nil {
			return err
		}
		frozen, err := json.Marshal(q.Snapshot)
		if err != nil {
			return err
		}
		if q.Variant.ProductID != line.ProductID || q.Variant.SKU != line.SKU || expectedPrice != line.UnitPrice || q.Quantity != line.Quantity || !bytes.Equal(line.SKULines, encodeSnapshotSKULines(q.Variant.SKULines)) || !bytes.Equal(frozen, original) {
			return orderenums.Err(orderenums.ErrPurchaseChanged)
		}
	}
	return nil
}

func variantIDsOf(req *orderdto.CreateOrderReq) []string {
	out := make([]string, 0, len(req.Items))
	for _, it := range req.Items {
		out = append(out, strings.TrimSpace(it.VariantID))
	}
	return out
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
	name := utils.FirstNonEmpty(bill.Name, req.CustomerName, req.Shipping.Name)
	phone := utils.FirstNonEmpty(bill.Phone, req.CustomerPhone, req.Shipping.Phone)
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
	if err := s.redeemCouponTx(ctx, tx, d); err != nil {
		return err
	}

	return s.reserveOrderDraftTx(ctx, tx, d)
}

func (s *Service) reserveStockTx(ctx context.Context, tx *gorm.DB, d *orderDraft) error {
	if s.inventory == nil {
		return nil
	}
	lines := buildOrderReserveLines(d.items)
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
