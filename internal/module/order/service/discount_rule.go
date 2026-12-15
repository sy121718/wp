package orderservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
)

var discountConditionKinds = map[string]bool{
	"products": true, "categories": true, "skus": true, "user_roles": true, "logged_in": true,
	"first_order": true, "min_orders": true, "min_spent": true, "min_subtotal": true, "min_items": true,
	"payment_method": true, "shipping_country": true, "shipping_province": true,
	"weekday": true, "date_range": true, "time_range": true,
}

var discountActionKinds = map[string]bool{
	"percent": true, "fixed": true, "free_shipping": true, "bogo": true, "cheapest": true, "set_price": true,
}

// ListDiscountRules 取工程折扣规则（按 priority 升序）。
func (s *Service) ListDiscountRules(ctx context.Context, projectID string) ([]*orderdto.DiscountRuleResp, error) {
	if strings.TrimSpace(projectID) == "" {
		return []*orderdto.DiscountRuleResp{}, nil
	}
	rows, err := s.orders.ListDiscountRules(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]*orderdto.DiscountRuleResp, 0, len(rows))
	for _, r := range rows {
		item := &orderdto.DiscountRuleResp{
			ID: r.ID, ProjectID: r.ProjectID, Name: r.Name, Status: r.Status,
			Priority: r.Priority, Stackable: r.Stackable, StopFurther: r.StopFurther,
		}
		if r.StartsAt != nil {
			item.StartsAt = r.StartsAt.Format("2006-01-02T15:04")
		}
		if r.EndsAt != nil {
			item.EndsAt = r.EndsAt.Format("2006-01-02T15:04")
		}
		for _, c := range r.Conditions {
			var vals []string
			_ = json.Unmarshal(c.Values, &vals)
			item.Conditions = append(item.Conditions, orderdto.DiscountRuleConditionReq{Kind: c.Kind, Values: vals})
		}
		for _, a := range r.Actions {
			act := orderdto.DiscountRuleActionReq{
				Kind: a.Kind, Value: a.Value,
				BuyQty: paramInt(a.Params, "buy_qty"), GetQty: paramInt(a.Params, "get_qty"), GetPct: paramInt(a.Params, "get_percent"),
			}
			item.Actions = append(item.Actions, act)
		}
		out = append(out, item)
	}
	return out, nil
}

func parseDiscountTime(raw string) (*time.Time, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, v, time.UTC); err == nil {
			return &t, nil
		}
	}
	return nil, orderenums.Err(orderenums.ErrInvalidParam)
}

// SaveDiscountRule 新建或更新一条折扣规则（含条件/动作整体替换）。
func (s *Service) SaveDiscountRule(ctx context.Context, in *orderdto.DiscountRuleResp) error {
	if in == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(in.ProjectID)
	name := strings.TrimSpace(in.Name)
	if projectID == "" || name == "" || len(name) > 120 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if in.Status != 0 && in.Status != 1 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if in.Priority < 1 || in.Priority > 100000 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if len(in.Conditions) > 50 || len(in.Actions) > 20 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	e := &ordermodel.DiscountRuleEntity{
		ID: id, ProjectID: projectID, Name: name, Status: in.Status, Priority: in.Priority,
		Stackable: in.Stackable, StopFurther: in.StopFurther, CreateTime: now, UpdateTime: now,
	}
	var err error
	if e.StartsAt, err = parseDiscountTime(in.StartsAt); err != nil {
		return err
	}
	if e.EndsAt, err = parseDiscountTime(in.EndsAt); err != nil {
		return err
	}
	if e.StartsAt != nil && e.EndsAt != nil && !e.EndsAt.After(*e.StartsAt) {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	for _, c := range in.Conditions {
		if !discountConditionKinds[strings.TrimSpace(c.Kind)] {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		raw, jerr := json.Marshal(c.Values)
		if jerr != nil {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		e.Conditions = append(e.Conditions, &ordermodel.DiscountConditionEntity{
			ID: uuid.NewString(), ProjectID: projectID, RuleID: id, Kind: strings.TrimSpace(c.Kind),
			Values: raw, CreateTime: now,
		})
	}
	for _, a := range in.Actions {
		kind := strings.TrimSpace(a.Kind)
		if !discountActionKinds[kind] {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		if kind == "percent" && (a.Value < 1 || a.Value > 100) {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		if (kind == "fixed" || kind == "set_price") && a.Value < 0 {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		if kind == "bogo" && (a.BuyQty <= 0 || a.GetQty <= 0) {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		params := map[string]any{}
		if kind == "bogo" {
			params["buy_qty"] = a.BuyQty
			params["get_qty"] = a.GetQty
			params["get_percent"] = a.GetPct
		}
		raw, jerr := json.Marshal(params)
		if jerr != nil {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		e.Actions = append(e.Actions, &ordermodel.DiscountActionEntity{
			ID: uuid.NewString(), ProjectID: projectID, RuleID: id, Kind: kind, Value: a.Value,
			Params: raw, CreateTime: now,
		})
	}
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if strings.TrimSpace(in.ID) == "" {
			return s.orders.CreateDiscountRuleTx(ctx, tx, e)
		}
		return s.orders.UpdateDiscountRuleTx(ctx, tx, e)
	})
}

// DeleteDiscountRule 删除一条折扣规则。
func (s *Service) DeleteDiscountRule(ctx context.Context, projectID, id string) error {
	projectID, id = strings.TrimSpace(projectID), strings.TrimSpace(id)
	if projectID == "" || id == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		return s.orders.DeleteDiscountRuleTx(ctx, tx, projectID, id)
	})
}

// OrderDiscountDetails 读订单的折扣规则命中明细（只读展示）。
func (s *Service) OrderDiscountDetails(ctx context.Context, projectID string, orderID uint64) ([]*orderdto.OrderDiscountDetailResp, error) {
	rows, err := s.orders.ListDiscountDetails(ctx, projectID, orderID)
	if err != nil {
		return nil, err
	}
	out := make([]*orderdto.OrderDiscountDetailResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, &orderdto.OrderDiscountDetailResp{RuleName: r.RuleName, Kind: r.Kind, Amount: r.Amount})
	}
	return out, nil
}

// QuoteDiscountRules 试算当前购物车可享的折扣规则（不写库，供购物车展示）。
func (s *Service) QuoteDiscountRules(ctx context.Context, req *orderdto.DiscountQuoteReq) (*orderdto.DiscountQuoteResp, error) {
	out := &orderdto.DiscountQuoteResp{}
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || len(req.Items) == 0 {
		return out, nil
	}
	now := time.Now()
	cr := &orderdto.CreateOrderReq{
		ProjectID: req.ProjectID, CustomerEmail: req.CustomerEmail,
		PaymentMethod: req.PaymentMethod, Items: req.Items,
	}
	items, subtotal, err := s.buildOrderItems(ctx, cr, req.ProjectID, now)
	if err != nil {
		return nil, err
	}
	applied, err := s.evaluateDiscountRules(ctx, req.ProjectID, cr, items, subtotal, req.UserID, now)
	if err != nil {
		return nil, err
	}
	var total int64
	for _, a := range applied {
		total += a.Amount
		if a.FreeShipping {
			out.FreeShipping = true
		}
	}
	if total > subtotal {
		total = subtotal
	}
	out.Amount = total
	return out, nil
}
