package feature

import (
	"context"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

func TestExpirePendingOrdersUsesProjectUnpaidCancelMinutes(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	if err := f.orders.SaveOrderSettings(ctx, f.projectID, &orderdto.OrderSettingsReq{
		UnpaidCancelMinutes: 5,
		PendingRemindDays:   3,
		ReturnWindowDays:    7,
		AutoFinishDays:      14,
	}, "1", "admin"); err != nil {
		t.Fatalf("save order settings failed: %v", err)
	}

	_, vid := f.addProduct(t, "待付款超时设置商品", 40, 20)
	req1 := f.createBaseReq(vid, 1)
	req1.CustomerEmail = "expire-old@example.com"
	oOld, err := f.orders.CreateOrder(ctx, req1)
	if err != nil {
		t.Fatalf("create old order failed: %v", err)
	}

	req2 := f.createBaseReq(vid, 1)
	req2.CustomerEmail = "expire-fresh@example.com"
	oFresh, err := f.orders.CreateOrder(ctx, req2)
	if err != nil {
		t.Fatalf("create fresh order failed: %v", err)
	}

	if err := f.db.Exec("UPDATE orders SET create_time = NOW() - INTERVAL '10 minutes' WHERE id = ?", oOld.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("UPDATE orders SET create_time = NOW() - INTERVAL '1 minute' WHERE id = ?", oFresh.ID).Error; err != nil {
		t.Fatal(err)
	}

	expired, err := f.orders.ExpirePendingOrders(ctx, 0, 50)
	if err != nil {
		t.Fatalf("ExpirePendingOrders failed: %v", err)
	}
	if expired != 1 {
		t.Fatalf("expected 1 expired order using 5m setting, got %d", expired)
	}

	oldDetail, _ := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: oOld.ID})
	freshDetail, _ := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: oFresh.ID})
	if oldDetail == nil || oldDetail.Head.Status != ordermodel.OrderStatusCancelled {
		t.Fatalf("expected expired order cancelled, got %+v", oldDetail)
	}
	if freshDetail == nil || freshDetail.Head.Status != ordermodel.OrderStatusPending {
		t.Fatalf("expected fresh order still pending, got %+v", freshDetail)
	}
}

func TestRequestReturnEnforcesReturnWindowDaysSnapshot(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	if err := f.orders.SaveOrderSettings(ctx, f.projectID, &orderdto.OrderSettingsReq{
		UnpaidCancelMinutes: 30,
		PendingRemindDays:   3,
		ReturnWindowDays:    3,
		AutoFinishDays:      14,
	}, "1", "admin"); err != nil {
		t.Fatalf("save order settings failed: %v", err)
	}

	_, vid := f.addProduct(t, "售后期限快照商品", 60, 20)
	expiredOrderID, expiredUID, expiredItemID := f.paidOrder(t, "window-expired@example.com", vid, 1)
	validOrderID, validUID, validItemID := f.paidOrder(t, "window-valid@example.com", vid, 1)

	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: expiredOrderID})
	if err != nil || detail.Head == nil || detail.Head.ReturnWindowDaysSnapshot != 3 {
		t.Fatalf("expected ReturnWindowDaysSnapshot=3, got err=%v detail=%+v", err, detail)
	}

	if err := f.db.Exec("UPDATE orders SET status = ?, completed_at = NOW() - INTERVAL '5 days' WHERE id = ?", ordermodel.OrderStatusCompleted, expiredOrderID).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("UPDATE orders SET status = ?, completed_at = NOW() - INTERVAL '1 day' WHERE id = ?", ordermodel.OrderStatusCompleted, validOrderID).Error; err != nil {
		t.Fatal(err)
	}

	expiredReq := f.returnReq(t, expiredOrderID, []orderdto.ReturnItemReq{{OrderItemID: expiredItemID, Quantity: 1}})
	expiredReq.UserID = expiredUID
	if _, err := f.orders.RequestReturn(ctx, expiredReq); err == nil || !strings.Contains(err.Error(), orderenums.ErrReturnOrderNotReturnable) {
		t.Fatalf("expected return past 3-day snapshot rejected with %s, got %v", orderenums.ErrReturnOrderNotReturnable, err)
	}

	validReq := f.returnReq(t, validOrderID, []orderdto.ReturnItemReq{{OrderItemID: validItemID, Quantity: 1}})
	validReq.UserID = validUID
	if _, err := f.orders.RequestReturn(ctx, validReq); err != nil {
		t.Fatalf("expected return within 3-day snapshot to succeed, got %v", err)
	}
}
