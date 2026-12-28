package orderservice

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"math/big"
	"slices"
	"strings"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
)

// categoryIDsOf 从购买事实取分类身份；展示快照保留名称，不能把名称当成促销条件的ID。
func categoryIDsOf(it *ordermodel.OrderItemEntity) []string {
	if it == nil {
		return nil
	}
	var fact productcontract.PurchaseSnapshot
	if json.Unmarshal(it.PurchaseSnapshot, &fact) != nil {
		return nil
	}
	return fact.CategoryIDs
}

// 以同一次读取构造两组规则，站点切换不必重扫缓存，含买赠的组合规则整体停用。
type discountRuleSets struct {
	all, regular []*ordermodel.DiscountRuleEntity
}

func (s *Service) listDiscountRulesCached(ctx context.Context, projectID, siteID string) ([]*ordermodel.DiscountRuleEntity, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, nil
	}
	cache := s.orderDiscountRulesCache()
	sets, hit := cache.Get(pid)
	inTx := database.InTx(ctx)
	if !hit || inTx {
		rows, err := s.orders.ListDiscountRules(ctx, pid)
		if err != nil {
			return nil, err
		}
		sets = discountRuleSets{all: rows, regular: rows}
		hasBogo := func(rule *ordermodel.DiscountRuleEntity) bool {
			return rule != nil && slices.ContainsFunc(rule.Actions, func(a *ordermodel.DiscountActionEntity) bool { return a != nil && a.Kind == "bogo" })
		}
		if slices.ContainsFunc(rows, hasBogo) {
			sets.regular = slices.DeleteFunc(slices.Clone(rows), hasBogo)
		}
		if !inTx {
			cache.Set(pid, sets)
		}
	}
	if s.enabledFeatures(pid, siteID).Has(projectcontract.FeatureBogo) {
		return sets.all, nil
	}
	return sets.regular, nil
}

func (s *Service) invalidateDiscountRules(projectID string) {
	pid := strings.TrimSpace(projectID)
	s.orderDiscountRulesCache().Delete(pid)
}

// 仅当生效规则使用角色条件时才读取角色，读取失败不能当作无角色继续计价。
func discountNeedsRoles(rules []*ordermodel.DiscountRuleEntity, now time.Time) bool {
	for _, rule := range rules {
		if !discountRuleActive(rule, now) {
			continue
		}
		for _, cond := range rule.Conditions {
			if cond != nil && cond.Kind == "user_roles" {
				return true
			}
		}
	}
	return false
}

// evaluateDiscountRules 按工程规则评估本次下单可享的折扣规则金额（分），不改其它状态。
func (s *Service) evaluateDiscountRules(ctx context.Context, projectID string, req *orderdto.CreateOrderReq, rules []*ordermodel.DiscountRuleEntity,
	items []*ordermodel.OrderItemEntity, subtotal int64, userID *uint64, now time.Time) ([]AppliedDiscount, error) {
	var err error
	if len(rules) == 0 {
		return nil, nil
	}
	var toOrderRate *big.Rat
	if fx, ferr := s.orderFXSnapshot(ctx, projectID, orderCurrencyOf(req), orderCurrency()); ferr == nil && fx != nil {
		if r, ok := new(big.Rat).SetString(strings.TrimSpace(fx.Rate)); ok && r.Sign() > 0 {
			toOrderRate = new(big.Rat).Inv(r)
		}
	}
	c := &DiscountContext{
		ProjectID: projectID, Now: now, Subtotal: subtotal,
		ToOrderRate:      toOrderRate,
		PaymentMethod:    strings.TrimSpace(req.PaymentMethod),
		ShippingCountry:  strings.TrimSpace(req.Shipping.Country),
		ShippingProvince: strings.TrimSpace(req.Shipping.Province),
		ShippingCity:     strings.TrimSpace(req.Shipping.City),
		ShippingZip:      strings.TrimSpace(req.Shipping.Zip),
	}
	if userID != nil {
		c.UserID, c.LoggedIn = *userID, true
		if s.customers != nil && discountNeedsRoles(rules, now) {
			roles, err := s.customers.UserRoles(ctx, []uint64{*userID})
			if err != nil {
				return nil, err
			}
			c.UserRoles = roles[*userID]
		}
	}
	if c.OrderCount, c.TotalSpent, err = s.orders.CustomerOrderStats(ctx, projectID, userID, req.CustomerEmail); err != nil {
		return nil, err
	}
	for _, it := range items {
		if it == nil || it.ParentItemID != nil {
			continue
		}
		c.Items = append(c.Items, DiscountItem{
			ProductID: it.ProductID, VariantID: it.VariantID, SKU: it.SKU,
			CategoryIDs: categoryIDsOf(it), Quantity: it.Quantity,
			UnitPrice: it.UnitPrice, LineTotal: it.LineSubtotal,
		})
	}
	applied := EvaluateDiscountRules(rules, c)
	return applied, nil
}
