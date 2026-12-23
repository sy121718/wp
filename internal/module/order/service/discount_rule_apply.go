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
	now := time.Now()
	s.settingsMu.RLock()
	if entry, ok := s.discountRulesCache[pid]; ok && now.Before(entry.expires) {
		rows := entry.rows
		s.settingsMu.RUnlock()
		return rows, nil
	}
	s.settingsMu.RUnlock()
	rows, err := s.orders.ListDiscountRules(ctx, pid)
	if err != nil {
		return nil, err
	}
	s.settingsMu.Lock()
	if s.discountRulesCache == nil {
		s.discountRulesCache = make(map[string]cachedDiscountRules)
	}
	s.discountRulesCache[pid] = cachedDiscountRules{rows: rows, expires: now.Add(orderSettingsCacheTTL)}
	s.settingsMu.Unlock()
	return rows, nil
}

func (s *Service) invalidateDiscountRules(projectID string) {
	pid := strings.TrimSpace(projectID)
	s.settingsMu.Lock()
	delete(s.discountRulesCache, pid)
	s.settingsMu.Unlock()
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
		if s.users != nil {
			if roles, rerr := s.users.UserRoles(ctx, []uint64{*userID}); rerr == nil {
				c.UserRoles = roles[*userID]
			}
		}
	}
	c.OrderCount, c.TotalSpent, _ = s.orders.CustomerOrderStats(ctx, projectID, userID, req.CustomerEmail)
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
