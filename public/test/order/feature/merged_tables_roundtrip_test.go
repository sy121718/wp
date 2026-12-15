package feature

import (
	"context"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
)

func TestMergedDiscountRulesAndNotifySettingsRoundTrip(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	// 1. 新建折扣规则（ID 留空走 CreateDiscountRuleTx）-> 列表读取 -> 编辑更新（带 ID 走 UpdateDiscountRuleTx）-> 下单持久化 orders.discount_details。
	err := f.orders.SaveDiscountRule(ctx, &orderdto.DiscountRuleResp{
		ProjectID: f.projectID,
		Name:      "全场九折",
		Status:    1,
		Priority:  10,
		Stackable: true,
		Conditions: []orderdto.DiscountRuleConditionReq{
			{Kind: "min_subtotal", Values: []string{"1000"}},
		},
		Actions: []orderdto.DiscountRuleActionReq{
			{Kind: "percent", Value: 10},
		},
	})
	if err != nil {
		t.Fatalf("保存折扣规则失败: %v", err)
	}
	rules, err := f.orders.ListDiscountRules(ctx, f.projectID)
	if err != nil || len(rules) != 1 || len(rules[0].Conditions) != 1 || len(rules[0].Actions) != 1 {
		t.Fatalf("读取合并后的折扣规则失败: len=%d err=%v", len(rules), err)
	}
	// 更新条件与折扣值。
	if uerr := f.orders.SaveDiscountRule(ctx, &orderdto.DiscountRuleResp{
		ID:        rules[0].ID,
		ProjectID: f.projectID,
		Name:      "全场八五折",
		Status:    1,
		Priority:  10,
		Stackable: true,
		Conditions: []orderdto.DiscountRuleConditionReq{
			{Kind: "min_subtotal", Values: []string{"1000"}},
		},
		Actions: []orderdto.DiscountRuleActionReq{
			{Kind: "percent", Value: 15},
		},
	}); uerr != nil {
		t.Fatalf("更新折扣规则失败: %v", uerr)
	}

	_, vid := f.addProduct(t, "折扣测试商品", 100, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("创建订单失败: %v", err)
	}
	details, err := f.orders.OrderDiscountDetails(ctx, f.projectID, created.ID)
	if err != nil || len(details) != 1 || details[0].RuleName != "全场八五折" || details[0].Amount <= 0 {
		t.Fatalf("读取 orders.discount_details 失败: %+v err=%v", details, err)
	}

	// 2. order_settings 与 notify_templates 同表独立更新互不覆盖。
	if err := f.orders.SaveOrderSettings(ctx, f.projectID, &orderdto.OrderSettingsReq{
		UnpaidCancelMinutes: 45, PendingRemindDays: 5, ReturnWindowDays: 10,
		OrderNoPrefix: "DM", AutoFinishEnabled: true, AutoFinishDays: 21,
	}, "1", "admin"); err != nil {
		t.Fatalf("保存订单基础设置失败: %v", err)
	}
	if err := f.orders.SaveOrderNotifySettings(ctx, f.projectID, &orderdto.OrderNotifySettingsResp{
		PaidTemplate:    "custom_paid_tpl",
		ShippedTemplate: "custom_shipped_tpl",
	}, "1", "admin"); err != nil {
		t.Fatalf("保存订单通知设置失败: %v", err)
	}
	if err := f.orders.SaveOrderSettings(ctx, f.projectID, &orderdto.OrderSettingsReq{
		UnpaidCancelMinutes: 60, PendingRemindDays: 5, ReturnWindowDays: 10,
		OrderNoPrefix: "DM", AutoFinishEnabled: true, AutoFinishDays: 21,
	}, "1", "admin"); err != nil {
		t.Fatalf("再次保存订单基础设置失败: %v", err)
	}

	gotBase, err := f.orders.GetOrderSettings(ctx, f.projectID)
	if err != nil || gotBase.UnpaidCancelMinutes != 60 || gotBase.OrderNoPrefix != "DM" {
		t.Fatalf("订单基础设置失真: %+v err=%v", gotBase, err)
	}
	gotNotify, err := f.orders.GetOrderNotifySettings(ctx, f.projectID)
	if err != nil || gotNotify.PaidTemplate != "custom_paid_tpl" || gotNotify.ShippedTemplate != "custom_shipped_tpl" {
		t.Fatalf("订单通知设置被基础设置覆盖: %+v err=%v", gotNotify, err)
	}
}
