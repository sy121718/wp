package orderservice

import (
	"context"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	projectcontract "go_wp/internal/module/project/contract"
)

// QuoteCartPricing 复用订单整套商品优惠决策；金额及活动资格不在购物车或模板补算。
func (s *Service) QuoteCartPricing(ctx context.Context, req *orderdto.CartPricingReq) (*orderdto.CartPricingResp, error) {
	if req == nil || req.PurchaseQuote == nil || len(req.Items) != len(req.PurchaseQuote.Lines) {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	for i, line := range req.Items {
		q := req.PurchaseQuote.Lines[i]
		if q == nil || q.Variant == nil || !q.PriceValid || q.Variant.VariantID != line.VariantID || q.Quantity != line.Quantity {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
	}
	email := ""
	if req.UserID != nil && *req.UserID > 0 && s.customers != nil {
		rows, err := s.customers.ByIDs(ctx, []uint64{*req.UserID})
		if err != nil {
			return nil, err
		}
		if user := rows[*req.UserID]; user != nil {
			email = user.Email
		}
	}
	noGuest := false
	create := &orderdto.CreateOrderReq{DeferTax: true, AuthenticatedUserID: req.UserID, ProjectID: req.ProjectID, SourceSiteID: req.SiteID, UserID: req.UserID, Items: req.Items, CustomerEmail: email, ProvisionGuestAccount: &noGuest, PricingIdentityFrozen: true, PricingUserID: req.UserID}
	// 只有实际请求进度的站点才读配送策略，复用结账同一草稿计算优惠后运费。
	create.AutomaticShipping = req.ShippingProgress && req.SiteID != "" && s.enabledFeatures(req.ProjectID, req.SiteID).Has(projectcontract.FeatureShippingProgress)
	draft, err := s.buildOrderDraft(ctx, create, req.ProjectID, ordermodel.CreatedViaCheckout, req.PurchaseQuote)
	if err != nil {
		return nil, err
	}
	out := &orderdto.CartPricingResp{CouponDiscount: draft.couponDiscount, MembershipDiscount: draft.head.MembershipDiscountTotal, RulesDiscount: draft.head.DiscountAmount - draft.couponDiscount - draft.head.MembershipDiscountTotal, Total: draft.head.Total - draft.shippingTotal, Currency: draft.head.Currency, ShippingThreshold: draft.shippingThreshold, ShippingTotal: draft.shippingTotal, ShippingBase: draft.shippingBase}
	if draft.couponAssessment != nil {
		out.CouponName = draft.couponAssessment.Coupon.Name
		out.AutomaticCoupon = draft.couponAssessment.Automatic
	}
	if draft.member != nil && draft.member.FreeShipping {
		out.FreeShipping = true
	}
	for _, rule := range draft.rulesApplied {
		out.FreeShipping = out.FreeShipping || rule.FreeShipping
	}
	return out, nil
}
