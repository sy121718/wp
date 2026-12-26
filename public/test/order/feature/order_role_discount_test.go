package feature

import (
	"context"
	"errors"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	orderservice "go_wp/internal/module/order/service"
	usercontract "go_wp/internal/module/user/contract"
)

type orderRoleReader struct {
	usercontract.BasicCustomerReader
	failure error
}

func (r *orderRoleReader) UserRoles(_ context.Context, ids []uint64) (map[uint64][]string, error) {
	if r.failure != nil {
		return nil, r.failure
	}
	return map[uint64][]string{ids[0]: {"vip"}}, nil
}

func TestOrderRoleReadFailureStopsQuoteAndCreation(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	_, vid := f.addProduct(t, "会员角色商品", 100, 10)
	req := f.createBaseReq(vid, 1)
	user, err := f.users.EnsureGuestAccount(ctx, &usercontract.GuestAccountInput{Email: req.CustomerEmail, Name: req.CustomerName})
	if err != nil {
		t.Fatal(err)
	}
	req.UserID = &user.UserID
	failure := errors.New("用户角色查询失败")
	reader := &orderRoleReader{BasicCustomerReader: f.users, failure: failure}
	svc := orderservice.NewService(orderservice.ServiceDeps{
		DB: f.db, Product: f.products, Inventory: f.inventory, Projects: f.projects, Guest: f.users, Customers: reader,
	})
	rule := &orderdto.DiscountRuleResp{ProjectID: f.projectID, Name: "会员角色九折", Status: 1, Priority: 1,
		Actions: []orderdto.DiscountRuleActionReq{{Kind: "percent", Value: 10}},
	}
	if err := svc.SaveDiscountRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	quote := &orderdto.DiscountQuoteReq{ProjectID: f.projectID, Items: req.Items, UserID: req.UserID}
	if got, err := svc.QuoteDiscountRules(ctx, quote); err != nil || got == nil || got.Amount != 1000 {
		t.Fatalf("全场折扣不依赖角色: %+v %v", got, err)
	}
	rule.Conditions = []orderdto.DiscountRuleConditionReq{{Kind: "user_roles", Values: []string{"vip"}}}
	if err := svc.SaveDiscountRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.QuoteDiscountRules(ctx, quote); !errors.Is(err, failure) || got != nil {
		t.Fatalf("试算未返回角色读取错误: %+v %v", got, err)
	}
	if got, err := svc.CreateOrder(ctx, req); !errors.Is(err, failure) || got != nil {
		t.Fatalf("建单未返回角色读取错误: %+v %v", got, err)
	}
	var count int64
	if err := f.db.Table("orders").Where("project_id = ?", f.projectID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 || f.reservedOf(t, vid) != 0 {
		t.Fatal("角色读取失败不应落单或预占库存")
	}
	reader.failure = nil
	if got, err := svc.QuoteDiscountRules(ctx, quote); err != nil || got == nil || got.Amount != 1000 {
		t.Fatalf("恢复后试算未按角色折扣: %+v %v", got, err)
	}
	if got, err := svc.CreateOrder(ctx, req); err != nil || got == nil || got.Total != 9000 {
		t.Fatalf("恢复后建单未按角色折扣: %+v %v", got, err)
	}
}
