package feature

import (
	"errors"
	"testing"

	"go_wp/pkg/risk"
	"go_wp/pkg/web/actor"
)

func TestRiskOrderCreationScopeAndReplay(t *testing.T) {
	f := newOrderFixture(t)
	_, vid := f.addProduct(t, "风控订单", 10, 5)
	req := f.createBaseReq(vid, 1)
	req.RequestID = "risk-create-order"
	denied := errors.New("拒绝")
	ctx := risk.WithCheck(actor.WithActor(t.Context(), actor.Actor{ID: 42}), func(action risk.Action, sub risk.Subject) error {
		if action != risk.CreateOrder || sub != (risk.Subject{Account: "42", Project: f.projectID}) {
			t.Fatal("代客建单必须按商品归属和操作人计数")
		}
		return denied
	})
	if result, err := f.orders.CreateAPIOrder(ctx, req); result != nil || err != denied {
		t.Fatalf("API 建单未拒绝，得到 %v", err)
	}
	if result, err := f.orders.CreateAdminOrder(ctx, req); result != nil || err != denied {
		t.Fatalf("后台建单未拒绝，得到 %v", err)
	}
	if n := f.reservedOf(t, vid); n != 0 {
		t.Fatalf("拒绝后预占库存 %d", n)
	}
	made, err := f.orders.CreateAdminOrder(t.Context(), req)
	if err != nil || made.Duplicated {
		t.Fatalf("拒绝后首次建单失败，得到 %v", err)
	}
	replay, err := f.orders.CreateAdminOrder(ctx, req)
	if err != nil || !replay.Duplicated || replay.ID != made.ID || f.reservedOf(t, vid) != 1 {
		t.Fatalf("幂等重放失败，得到 %v", err)
	}
}
