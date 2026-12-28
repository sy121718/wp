package cartservice

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	giftcardcontract "go_wp/internal/module/giftcard/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"strings"
	"time"
)

const checkoutQuoteLifetime = 10 * time.Minute

// CheckoutQuote 不调用写入、预占、核销、开户或支付端口，仅复用正式结算的统一计价事实。
func (s *Service) CheckoutQuote(ctx context.Context, req *cartdto.CartCheckoutReq) (*cartdto.CheckoutQuoteResp, error) {
	input, err := s.checkoutOrderRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	quote, err := s.orders.QuoteCheckout(ctx, input)
	if err != nil {
		return nil, err
	}
	if quote == nil {
		return nil, cartenums.Err(cartenums.ErrInternal)
	}
	if quote.ExistingOrderID != 0 {
		return nil, cartenums.Err(cartenums.ErrQuoteExisting)
	}
	if strings.TrimSpace(quote.Currency) == "" || quote.Subtotal < 0 || quote.CouponDiscount < 0 || quote.EligibleSubtotal < 0 || quote.MembershipDiscount < 0 || quote.RulesDiscount < 0 || quote.ShippingTotal < 0 || quote.Total < 0 {
		return nil, cartenums.Err(cartenums.ErrInternal)
	}
	expires := time.Now().UTC().Add(checkoutQuoteLifetime)
	token, err := s.issueCheckoutQuoteToken(req, input.SourceSiteID, quote, expires)
	if err != nil {
		return nil, err
	}
	var progress *cartdto.ShippingProgress
	if req.ShippingProgress && s.showShippingProgress(req.ProjectID, input.SourceSiteID) {
		net := quote.Subtotal - quote.CouponDiscount - quote.MembershipDiscount - quote.RulesDiscount
		progress = shippingProgress(net, quote.ShippingBase, quote.ShippingThreshold, quote.ShippingTotal)
	}
	return &cartdto.CheckoutQuoteResp{ShippingProgress: progress, TaxTotal: quote.TaxTotal, TaxAddedTotal: quote.TaxAddedTotal, NetSubtotal: quote.NetSubtotal, PricesIncludeTax: quote.PricesIncludeTax, Currency: quote.Currency, Subtotal: quote.Subtotal, CouponDiscount: quote.CouponDiscount, CouponName: quote.CouponName, EligibleSubtotal: quote.EligibleSubtotal, MembershipDiscount: quote.MembershipDiscount, RulesDiscount: quote.RulesDiscount, ShippingTotal: quote.ShippingTotal, Total: quote.Total, QuoteToken: token, ExpiresUnix: expires.Unix(), ExpiresAt: expires}, nil
}

type checkoutQuoteClaims struct {
	Project, Site, Actor, Pricing, GiftCard, GiftRequest string
	Expires                                              int64
}

func (s *Service) checkoutPricingIdentity(quote *ordercontract.CheckoutQuote) (string, error) {
	raw, err := json.Marshal(quote)
	if err != nil {
		return "", err
	}
	return s.codec.sign("checkout-pricing-v1:" + string(raw)), nil
}
func (s *Service) issueCheckoutQuoteToken(req *cartdto.CartCheckoutReq, site string, quote *ordercontract.CheckoutQuote, expires time.Time) (string, error) {
	pricing, err := s.checkoutPricingIdentity(quote)
	if err != nil {
		return "", err
	}
	claims := checkoutQuoteClaims{Project: req.ProjectID, Site: site, Actor: s.codec.sign("checkout-actor-v1:" + req.CheckoutActorKey), Pricing: pricing, Expires: expires.Unix()}
	if method := strings.TrimSpace(req.PaymentMethod); strings.HasPrefix(method, giftcardcontract.MethodPrefix) {
		claims.GiftCard = method
		claims.GiftRequest = strings.TrimSpace(req.RequestID)
		if claims.GiftRequest == "" {
			return "", cartenums.Err(cartenums.ErrQuoteChanged)
		}
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	return "cq1." + body + "." + s.codec.sign("checkout-quote-v1:"+body), nil
}
func (s *Service) verifyCheckoutQuoteToken(req *cartdto.CartCheckoutReq, site string, quote *ordercontract.CheckoutQuote) error {
	stale := cartenums.Err(cartenums.ErrQuoteChanged)
	parts := strings.Split(req.QuoteToken, ".")
	if len(parts) != 3 || parts[0] != "cq1" || len(req.QuoteToken) > 4096 || !hmac.Equal([]byte(parts[2]), []byte(s.codec.sign("checkout-quote-v1:"+parts[1]))) {
		return stale
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return stale
	}
	var claims checkoutQuoteClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return stale
	}
	method := strings.TrimSpace(req.PaymentMethod)
	if (claims.GiftCard != "" || strings.HasPrefix(method, giftcardcontract.MethodPrefix)) && (method != claims.GiftCard || strings.TrimSpace(req.RequestID) != claims.GiftRequest) {
		return stale
	}
	if claims.Project != req.ProjectID || claims.Site != site || claims.Actor != s.codec.sign("checkout-actor-v1:"+req.CheckoutActorKey) || claims.Expires <= time.Now().Unix() {
		return stale
	}
	pricing, err := s.checkoutPricingIdentity(quote)
	if err != nil {
		return err
	}
	if !hmac.Equal([]byte(claims.Pricing), []byte(pricing)) {
		return stale
	}
	return nil
}

func (s *Service) showShippingProgress(project, site string) bool {
	return site != "" && s.features != nil && s.features.Features(project, site).Has(projectcontract.FeatureShippingProgress)
}

// 仅有真实基础运费、门槛和一致的配送结果时展示差额。会员或规则免邮以实际运费为准。
func shippingProgress(net, base, threshold, shipping int64) *cartdto.ShippingProgress {
	if net < 0 || base <= 0 || threshold <= 0 || shipping < 0 || shipping > 0 && net >= threshold {
		return nil
	}
	p := &cartdto.ShippingProgress{Net: net, Threshold: threshold, Eligible: shipping == 0}
	if shipping > 0 {
		p.Remaining = threshold - net
	}
	return p
}
