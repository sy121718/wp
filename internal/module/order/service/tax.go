package orderservice

import (
	"context"
	"github.com/google/uuid"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	projectcontract "go_wp/internal/module/project/contract"
	"slices"

	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const taxDenominator int64 = 1000000

func taxRate(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 12 || !regexp.MustCompile(`^[0-9]+(?:\.[0-9]{1,4})?$`).MatchString(raw) {
		return 0, orderenums.Err(orderenums.ErrTaxRule)
	}
	v, ok := new(big.Rat).SetString(raw)
	if !ok || v.Sign() < 0 || v.Cmp(big.NewRat(100, 1)) > 0 {
		return 0, orderenums.Err(orderenums.ErrTaxRule)
	}
	v.Mul(v, big.NewRat(10000, 1))
	if !v.IsInt() || !v.Num().IsInt64() {
		return 0, orderenums.Err(orderenums.ErrTaxRule)
	}
	return v.Num().Int64(), nil
}
func taxRateText(v int64) string {
	if v%10000 == 0 {
		return strconv.FormatInt(v/10000, 10)
	}
	return strconv.FormatInt(v/10000, 10) + "." + strings.TrimRight(strconv.FormatInt(10000+v%10000, 10)[1:], "0")
}
func regionCode(raw string, country bool) (string, error) {
	v := strings.ToUpper(strings.TrimSpace(raw))
	if v == "" || v == "*" {
		return "*", nil
	}
	if country && len(v) != 2 || !country && len([]rune(v)) > 60 {
		return "", orderenums.Err(orderenums.ErrTaxRule)
	}
	for _, c := range v {
		if country {
			if c < 'A' || c > 'Z' {
				return "", orderenums.Err(orderenums.ErrTaxRule)
			}
		} else if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '-' && c != ' ' {
			return "", orderenums.Err(orderenums.ErrTaxRule)
		}
	}
	return v, nil
}

// 仅列表未指定工程时自动选择。编辑与写操作必须给出当前可用工程，不以站点或功能开关替代归属校验。
func (s *Service) validateTaxScope(ctx context.Context, req *orderdto.TaxScopeReq, allowDefault bool) error {
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return err
	}
	if req.ProjectID == "" && allowDefault {
		for _, id := range ids {
			if s.enabledFeatures(id, "").Has(projectcontract.FeatureTax) {
				req.ProjectID = id
				break
			}
		}
	}
	if uuid.Validate(req.ProjectID) != nil {
		return orderenums.Err(orderenums.ErrProjectRequired)
	}
	if !slices.Contains(ids, req.ProjectID) {
		return orderenums.Err(orderenums.ErrActionDenied)
	}
	if !s.enabledFeatures(req.ProjectID, req.SiteID).Has(projectcontract.FeatureTax) {
		return orderenums.Err(orderenums.ErrActionDenied)
	}
	if req.SiteID != "" {
		p := s.sites
		if p == nil {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		site, err := p.GetSite(ctx, req.ProjectID, req.SiteID)
		if err != nil {
			return err
		}
		if site == nil || site.ProjectID != req.ProjectID || site.ID != req.SiteID {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
	}
	return nil
}
func (s *Service) TaxRules(ctx context.Context, req *orderdto.TaxScopeReq) (*orderdto.TaxRulesResp, error) {
	if req == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if err := s.validateTaxScope(ctx, req, true); err != nil {
		return nil, err
	}
	rows, err := s.orders.TaxRules(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	out := &orderdto.TaxRulesResp{ProjectID: req.ProjectID, SiteID: req.SiteID, Rules: []orderdto.TaxRuleResp{}}
	if s.sites != nil {
		out.Sites, err = s.sites.ListSites(ctx, req.ProjectID)
		if err != nil {
			return nil, err
		}
	}
	out.Sites = slices.DeleteFunc(slices.Clone(out.Sites), func(site projectcontract.SiteResp) bool {
		return !s.enabledFeatures(req.ProjectID, site.ID).Has(projectcontract.FeatureTax)
	})
	siteNames := map[string]string{}
	for _, site := range out.Sites {
		siteNames[site.ID] = site.Name
	}
	for _, r := range rows {
		if r.SiteID != "" && !s.enabledFeatures(req.ProjectID, r.SiteID).Has(projectcontract.FeatureTax) {
			continue
		}
		if req.SiteID != "" && r.SiteID != "" && req.SiteID != r.SiteID {
			continue
		}
		out.Rules = append(out.Rules, taxRuleResponse(r, siteNames[r.SiteID]))
	}
	return out, nil
}
func taxRuleResponse(r ordermodel.TaxRuleEntity, siteName string) orderdto.TaxRuleResp {
	return orderdto.TaxRuleResp{ID: r.ID, ProjectID: r.ProjectID, SiteID: r.SiteID, SiteName: siteName, Name: r.Name, Country: r.Country, Province: r.Province, Rate: taxRateText(r.RatePPM), PricesIncludeTax: r.PricesIncludeTax, TaxShipping: r.TaxShipping, Enabled: r.Enabled}
}

func (s *Service) TaxRule(ctx context.Context, req *orderdto.TaxRuleQueryReq) (*orderdto.TaxRuleResp, error) {
	if req == nil || uuid.Validate(req.ID) != nil {
		return nil, orderenums.Err(orderenums.ErrTaxRule)
	}
	if err := s.validateTaxScope(ctx, &req.TaxScopeReq, false); err != nil {
		return nil, err
	}
	rule, err := s.orders.TaxRule(ctx, req.ProjectID, req.SiteID, req.ID)
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, orderenums.Err(orderenums.ErrTaxRule)
	}
	out := taxRuleResponse(*rule, "")
	return &out, nil
}
func (s *Service) SaveTaxRule(ctx context.Context, req *orderdto.TaxRuleSaveReq) error {
	if req == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if err := s.validateTaxScope(ctx, &req.TaxScopeReq, false); err != nil {
		return err
	}
	if req.Compound || req.TaxClass != "" || req.Postcode != "" {
		return orderenums.Err(orderenums.ErrTaxMode)
	}
	rate, err := taxRate(req.Rate)
	if err != nil {
		return err
	}
	country, err := regionCode(req.Country, true)
	if err != nil {
		return err
	}
	province, err := regionCode(req.Province, false)
	if err != nil {
		return err
	}
	if country == "*" && province != "*" {
		return orderenums.Err(orderenums.ErrTaxRule)
	}
	if strings.TrimSpace(req.Name) == "" || len(req.Name) > 80 {
		return orderenums.Err(orderenums.ErrTaxRule)
	}
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, req.ProjectID); err != nil {
			return err
		}
		if err := rls.LockProjectContentWrite(ctx, tx, req.ProjectID); err != nil {
			return err
		}
		rows, err := s.orders.TaxRulesTx(ctx, tx, req.ProjectID)
		if err != nil {
			return err
		}
		id := req.ID
		if id == "" {
			id = uuid.NewString()
		} else if uuid.Validate(id) != nil {
			return orderenums.Err(orderenums.ErrTaxRule)
		}
		found := req.ID == ""
		for _, r := range rows {
			if r.ID == id {
				found = true
				if r.SiteID != req.SiteID {
					return orderenums.Err(orderenums.ErrTaxRule)
				}
			}
			if r.ID != id && r.SiteID == req.SiteID && r.Country == country && r.Province == province {
				return orderenums.Err(orderenums.ErrTaxRule)
			}
		}
		if !found {
			return orderenums.Err(orderenums.ErrTaxRule)
		}
		row := &ordermodel.TaxRuleEntity{ID: id, ProjectID: req.ProjectID, SiteID: req.SiteID, Name: strings.TrimSpace(req.Name), Country: country, Province: province, RatePPM: rate, PricesIncludeTax: req.PricesIncludeTax, TaxShipping: req.TaxShipping, Enabled: req.Enabled, UpdateBy: req.OperatorID, UpdateTime: time.Now().UTC()}
		if req.ID == "" {
			return s.orders.CreateTaxRuleTx(ctx, tx, row)
		}
		return s.orders.ReplaceTaxRuleTx(ctx, tx, row)
	})
}
func (s *Service) DeleteTaxRule(ctx context.Context, req *orderdto.TaxRuleDeleteReq) error {
	if req == nil || uuid.Validate(req.ID) != nil {
		return orderenums.Err(orderenums.ErrTaxRule)
	}
	if err := s.validateTaxScope(ctx, &req.TaxScopeReq, false); err != nil {
		return err
	}
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, req.ProjectID); err != nil {
			return err
		}
		if err := rls.LockProjectContentWrite(ctx, tx, req.ProjectID); err != nil {
			return err
		}
		rows, err := s.orders.TaxRulesTx(ctx, tx, req.ProjectID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.ID == req.ID && r.SiteID == req.SiteID {
				return s.orders.DeleteTaxRuleTx(ctx, tx, req.ProjectID, req.ID)
			}
		}
		return orderenums.Err(orderenums.ErrTaxRule)
	})
}
func selectTaxRule(rows []ordermodel.TaxRuleEntity, site, country, province string) (*ordermodel.TaxRuleEntity, error) {
	country, province = strings.ToUpper(strings.TrimSpace(country)), strings.ToUpper(strings.TrimSpace(province))
	score := -1
	var result *ordermodel.TaxRuleEntity
	enabled := false
	for _, r := range rows {
		if !r.Enabled || r.SiteID != "" && r.SiteID != site {
			continue
		}
		enabled = true
		if r.Country != "*" && r.Country != country || r.Province != "*" && r.Province != province {
			continue
		}
		n := 0
		if r.SiteID != "" {
			n += 4
		}
		if r.Country != "*" {
			n += 2
		}
		if r.Province != "*" {
			n++
		}
		if n > score {
			copy := r
			result = &copy
			score = n
		}
	}
	if enabled && country != "" {
		c, err := regionCode(country, true)
		if err != nil || c == "*" {
			return nil, orderenums.Err(orderenums.ErrTaxRegion)
		}
		for _, r := range rows {
			if r.Enabled && (r.SiteID == "" || r.SiteID == site) && r.Country == country && r.Province != "*" && province == "" {
				return nil, orderenums.Err(orderenums.ErrTaxRegion)
			}
		}
	}
	if enabled && country == "" {
		return nil, orderenums.Err(orderenums.ErrTaxRegion)
	}
	return result, nil
}

// taxOf 半分向上，使用大整数中间值；含税从成交价抽税，未税只新增税额。
func taxOf(amount, rate int64, included bool) (int64, error) {
	if amount < 0 || rate < 0 || rate > taxDenominator {
		return 0, orderenums.Err(orderenums.ErrTaxRule)
	}
	den := taxDenominator
	if included {
		den += rate
	}
	v := new(big.Int).Mul(big.NewInt(amount), big.NewInt(rate))
	v.Add(v, big.NewInt(den/2))
	v.Quo(v, big.NewInt(den))
	if !v.IsInt64() {
		return 0, orderenums.Err(orderenums.ErrTaxRule)
	}
	return v.Int64(), nil
}
func (s *Service) applyTaxes(ctx context.Context, d *orderDraft, req *orderdto.CreateOrderReq) error {
	// 地址尚未填写的购物车只展示商品估算，最终结算须有地址再核税。
	if req.DeferTax || !s.enabledFeatures(d.projectID, req.SourceSiteID).Has(projectcontract.FeatureTax) {
		d.head.NetSubtotal = d.subtotal - d.head.DiscountAmount
		return nil
	}
	locked := database.InTx(ctx)
	return rls.InProjectScope(ctx, s.orders.DB(ctx), d.projectID, func(tx *gorm.DB) error {
		if locked {
			if err := rls.LockProjectContentWrite(ctx, tx, d.projectID); err != nil {
				return err
			}
		}
		rows, err := s.orders.TaxRulesTx(ctx, tx, d.projectID)
		if err != nil {
			return err
		}
		r, err := selectTaxRule(rows, req.SourceSiteID, req.Shipping.Country, req.Shipping.Province)
		if err != nil {
			return err
		}
		fact := orderdto.TaxSnapshot{NetSubtotal: d.subtotal - d.head.DiscountAmount}
		if r != nil {
			fact.RuleID = r.ID
			fact.Name = r.Name
			fact.Country = r.Country
			fact.Province = r.Province
			fact.RatePPM = r.RatePPM
			fact.PricesIncludeTax = r.PricesIncludeTax
			fact.TaxShipping = r.TaxShipping
		}
		var productTax int64
		for _, it := range d.items {
			net := it.LineSubtotal - it.LineDiscount
			tax, err := taxOf(net, fact.RatePPM, fact.PricesIncludeTax)
			if err != nil {
				return err
			}
			if tax > math.MaxInt64-productTax {
				return orderenums.Err(orderenums.ErrTaxRule)
			}
			productTax += tax
			it.LineTax = tax
			if !fact.PricesIncludeTax {
				if net > math.MaxInt64-tax {
					return orderenums.Err(orderenums.ErrTaxRule)
				}
				it.LineTotal = net + tax
			}
			lineFact := fact
			lineFact.NetSubtotal = net
			if fact.PricesIncludeTax {
				lineFact.NetSubtotal -= tax
			}
			lineFact.TaxTotal = tax
			raw, err := json.Marshal(lineFact)
			if err != nil {
				return err
			}
			it.TaxSnapshot = raw
		}
		if fact.PricesIncludeTax {
			fact.NetSubtotal -= productTax
		}
		if fact.TaxShipping {
			fact.ShippingTax, err = taxOf(d.shippingTotal, fact.RatePPM, fact.PricesIncludeTax)
			if err != nil {
				return err
			}
		}
		if productTax > math.MaxInt64-fact.ShippingTax {
			return orderenums.Err(orderenums.ErrTaxRule)
		}
		fact.TaxTotal = productTax + fact.ShippingTax
		d.head.TaxTotal = fact.TaxTotal
		d.head.PricesIncludeTax = fact.PricesIncludeTax
		d.head.NetSubtotal = fact.NetSubtotal
		if !fact.PricesIncludeTax {
			d.head.TaxAddedTotal = fact.TaxTotal
			if d.head.Total > math.MaxInt64-fact.TaxTotal {
				return orderenums.Err(orderenums.ErrTaxRule)
			}
			d.head.Total += fact.TaxTotal
		}
		raw, err := json.Marshal(fact)
		if err != nil {
			return err
		}
		d.head.TaxSnapshot = raw
		d.head.BaseTotal = convertCents(d.head.Total, s.orderBaseRate(d.head))
		return nil
	})
}
func (s *Service) recordTaxRefundTx(ctx context.Context, tx *gorm.DB, row *ordermodel.OrderEntity, amount int64, source, returnNo string, at time.Time) error {
	if row.TaxTotal == 0 {
		return nil
	}
	prior, tax, err := s.orders.TaxRefundTotalsTx(ctx, tx, row.ProjectID, row.ID)
	if err != nil {
		return err
	}
	if prior > row.Total || amount > row.Total-prior {
		return orderenums.Err(orderenums.ErrTaxRule)
	}
	target := mulDivInt64(row.TaxTotal, prior+amount, row.Total)
	delta := target - tax
	exact, known, err := s.orders.ReturnTaxByNumberTx(ctx, tx, row.ProjectID, row.ID, returnNo)
	if err != nil {
		return err
	}
	if known {
		delta = exact
	}
	if delta > row.TaxTotal-tax {
		delta = row.TaxTotal - tax
	}
	if delta < 0 || delta > amount {
		return orderenums.Err(orderenums.ErrTaxRule)
	}
	return s.orders.CreateTaxRefundTx(ctx, tx, &ordermodel.TaxRefundEntity{ID: uuid.NewString(), ProjectID: row.ProjectID, OrderID: row.ID, SourceRef: source, RefundAmount: amount, TaxAmount: delta, CreateTime: at})
}

func (s *Service) verifyTaxDraftTx(ctx context.Context, d *orderDraft, req *orderdto.CreateOrderReq) error {
	if !s.enabledFeatures(d.projectID, req.SourceSiteID).Has(projectcontract.FeatureTax) {
		if len(d.head.TaxSnapshot) > 0 {
			return orderenums.Err(orderenums.ErrPurchaseChanged)
		}
		return nil
	}
	copy := *d
	head := *d.head
	copy.head = &head
	copy.items = make([]*ordermodel.OrderItemEntity, 0, len(d.items))
	for _, it := range d.items {
		v := *it
		copy.items = append(copy.items, &v)
	}
	head.Total = d.subtotal - d.head.DiscountAmount + d.shippingTotal
	if err := s.applyTaxes(ctx, &copy, req); err != nil {
		return err
	}
	if string(head.TaxSnapshot) != string(d.head.TaxSnapshot) || head.Total != d.head.Total {
		return orderenums.Err(orderenums.ErrPurchaseChanged)
	}
	return nil
}

func hasFrozenTaxRule(order *ordermodel.OrderEntity) bool {
	if order.TaxTotal > 0 {
		return true
	}
	var fact orderdto.TaxSnapshot
	return json.Unmarshal(order.TaxSnapshot, &fact) == nil && fact.RuleID != ""
}
