package orderservice

import (
	"context"
	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
)

// QuoteCheckout 统一产生商品、券、会员、促销、币种和运费依据，供可信购物车服务提交成交前复核。
func (s *Service) QuoteCheckout(ctx context.Context, req *orderdto.CreateOrderReq) (*orderdto.CheckoutQuote, error) {
	if err := validateCreateOrderReq(req); err != nil {
		return nil, err
	}
	existing, err := s.scopedRequestOrder(ctx, req)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return &orderdto.CheckoutQuote{ExistingOrderID: existing.ID}, nil
	}
	req.RequirePublished = true
	req.AutomaticShipping = true
	req.PricingUserID, err = s.resolveDraftUserID(ctx, req)
	if err != nil {
		return nil, err
	}
	req.PricingIdentityFrozen = true
	draft, err := s.buildOrderDraft(ctx, req, req.ProjectID, ordermodel.CreatedViaCheckout, nil)
	if err != nil {
		if existing, replayErr := s.scopedRequestOrder(ctx, req); replayErr == nil && existing != nil {
			return &orderdto.CheckoutQuote{ExistingOrderID: existing.ID}, nil
		}
		return nil, err
	}
	return checkoutQuoteOf(req, draft), nil
}
func checkoutQuoteOf(req *orderdto.CreateOrderReq, d *orderDraft) *orderdto.CheckoutQuote {
	out := &orderdto.CheckoutQuote{TaxTotal: d.head.TaxTotal, TaxAddedTotal: d.head.TaxAddedTotal, NetSubtotal: d.head.NetSubtotal, PricesIncludeTax: d.head.PricesIncludeTax, TaxSnapshot: d.head.TaxSnapshot, UserID: req.PricingUserID, Currency: d.head.Currency, Subtotal: d.subtotal, CouponDiscount: d.couponDiscount, MembershipDiscount: d.head.MembershipDiscountTotal, RulesDiscount: d.head.DiscountAmount - d.couponDiscount - d.head.MembershipDiscountTotal, ShippingTotal: d.shippingTotal, Total: d.head.Total, ShippingBase: d.shippingBase, ShippingThreshold: d.shippingThreshold, CouponBasis: d.couponBasis, RuleBasis: d.ruleBasis}
	if d.couponAssessment != nil {
		a := d.couponAssessment
		out.CouponName = a.Coupon.Name
		out.AutomaticCoupon = a.Automatic
		out.EligibleSubtotal = a.Subtotal
		if !a.Automatic {
			out.CouponCode = a.Coupon.Code
		}
	}

	if d.head.FXRate != nil {
		out.FXRate = *d.head.FXRate
	}
	if d.member != nil {
		out.MemberTierID = d.member.TierID
		out.MemberPercent = d.member.DiscountPercent
		out.MemberFreeShipping = d.member.FreeShipping
	}
	for i, line := range d.items {
		id := ""
		if i < len(req.Items) {
			id = req.Items[i].LineID
		}
		out.Lines = append(out.Lines, orderdto.CheckoutLineBasis{LineID: id, ProductID: line.ProductID, VariantID: line.VariantID, Quantity: line.Quantity, UnitPrice: line.UnitPrice, SKULines: line.SKULines, PurchaseSnapshot: line.PurchaseSnapshot})
	}
	return out
}
