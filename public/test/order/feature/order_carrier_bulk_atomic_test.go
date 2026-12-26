package feature

import (
	"errors"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/facing"
)

func TestCarrierBatchRejectsReferencedCarrierWithoutDeletion(t *testing.T) {
	f := newCouponBulkFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	create := func(code string) string {
		t.Helper()
		carrier, err := f.svc.CreateCarrier(ctx, &orderdto.CarrierCreateReq{ProjectID: f.projectID, Code: code, Name: code})
		if err != nil {
			t.Fatal(err)
		}
		return carrier.ID
	}
	free, used := create("FREE"), create("USED")
	aliases := []string{free, strings.ReplaceAll(free, "-", "")}
	n, err := f.svc.BulkUpdateCarrierStatus(ctx, &orderdto.CarrierBulkStatusReq{ProjectID: f.projectID, IDs: aliases, Status: "disabled"})
	if err != nil || n != 1 {
		t.Fatalf("同一承运商的不同 UUID 写法只更新一次：%d / %v", n, err)
	}
	if err := f.db.Exec(`INSERT INTO order_shipments(project_id, order_id, shipment_no, carrier_id) VALUES (?, 1, 'TEST-SHIPMENT', ?)`, f.projectID, used).Error; err != nil {
		t.Fatal(err)
	}
	err = f.svc.BulkDeleteCarriers(ctx, &orderdto.CarrierBulkDeleteReq{ProjectID: f.projectID, IDs: []string{free, used}})
	var blocked facing.BlockedError
	if !errors.As(err, &blocked) || len(blocked.BlockedItems()) != 1 || blocked.BlockedItems()[0].ID != used || blocked.BlockedItems()[0].Name != "USED" {
		t.Fatalf("应返回被发货记录引用的承运商：%v", err)
	}
	other := create("OTHER")
	if err := f.svc.BulkDeleteCarriers(ctx, &orderdto.CarrierBulkDeleteReq{ProjectID: f.projectID, IDs: append(aliases, other)}); err != nil {
		t.Fatalf("首次批次失败后可用承运商应保留：%v", err)
	}
	rows, err := f.svc.ListCarriers(ctx, &orderdto.ListCarrierReq{ProjectID: f.projectID, IncludeDisabled: true})
	if err != nil {
		t.Fatal(err)
	}
	foundUsed := false
	for _, row := range rows {
		switch row.ID {
		case used:
			foundUsed = true
		case free, other:
			t.Fatalf("未引用承运商应全部删除，残留 %s", row.ID)
		}
	}
	if !foundUsed {
		t.Fatal("历史发货单引用的承运商应保留")
	}
}
