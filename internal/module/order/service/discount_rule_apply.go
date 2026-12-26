package orderservice

import (
	"context"
	"math/big"
	"strings"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
)

// categoryIDsOf 解析订单行的分类快照（字符串数组）。
func categoryIDsOf(it *ordermodel.OrderItemEntity) []string {
	if it == nil || len(it.CategorySnapshot) == 0 {
		return nil
	}
	var ids []string
	if json.Unmarshal(it.CategorySnapshot, &ids) == nil {
		return ids
	}
	var objs []map[string]any
	if json.Unmarshal(it.CategorySnapshot, &objs) == nil {
		for _, o := range objs {
			if v, ok := o["id"].(string); ok && v != "" {
				ids = append(ids, v)
			}
		}
	}
	return ids
}

func (s *Service) listDiscountRulesCached(ctx context.Context, projectID string) ([]*ordermodel.DiscountRuleEntity, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, nil
	}
	if rows, ok := s.orderDiscountRulesCache().Get(pid); ok {
		return rows, nil
	}
	rows, err := s.orders.ListDiscountRules(ctx, pid)
	if err != nil {
		return nil, err
	}
	s.orderDiscountRulesCache().Set(pid, rows)
	return rows, nil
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
func (s *Service) evaluateDiscountRules(ctx context.Context, projectID string, req *orderdto.CreateOrderReq,
	items []*ordermodel.OrderItemEntity, subtotal int64, userID *uint64, now time.Time) ([]AppliedDiscount, error) {
	rules, err := s.listDiscountRulesCached(ctx, projectID)
	if err != nil {
		return nil, err
	}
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
