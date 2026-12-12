package feature

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	"go_wp/pkg/facing"
)

func TestInventoryBulkRejectsMissingOrReferencedRows(t *testing.T) {
	svc, db, project := newFixture(t)
	if db == nil {
		return
	}
	ctx := t.Context()
	warehouse := seedWarehouse(t, db, project, "WH1", true, 1)
	for _, sku := range []string{"USED-1", "FREE-1"} {
		if _, err := svc.CreateSKU(ctx, &inventorydto.CreateSKUReq{ProjectID: project, SKUCode: sku, Name: sku}); err != nil {
			t.Fatal(err)
		}
	}
	seedStock(t, db, project, warehouse, "USED-1", 5, 0)
	checkRejected := func(t *testing.T, err error, blockedID string) {
		t.Helper()
		var blocked facing.BlockedError
		if !errors.As(err, &blocked) || len(blocked.BlockedItems()) != 1 || blocked.BlockedItems()[0].ID != blockedID {
			t.Fatalf("批次应拒绝并标明 %s，实际 %v", blockedID, err)
		}
	}
	t.Run("SKU", func(t *testing.T) {
		checkRejected(t, svc.BulkDeleteSKUs(ctx, &inventorydto.BulkDeleteSKUReq{ProjectID: project, IDs: []string{"FREE-1", "USED-1"}}), "USED-1")
		if err := svc.BulkDeleteSKUs(ctx, &inventorydto.BulkDeleteSKUReq{ProjectID: project, IDs: []string{"FREE-1"}}); err != nil {
			t.Fatalf("被拒绝的混合批次应保留可删除的 SKU：%v", err)
		}
	})
	t.Run("变动原因", func(t *testing.T) {
		const missing = "123456789"
		reason, err := svc.CreateReason(ctx, &inventorydto.CreateReasonReq{ProjectID: project, Code: "ui_example", Name: "验收原因", Direction: "adjust"})
		if err != nil {
			t.Fatal(err)
		}
		id := reason.ID
		checkRejected(t, svc.BulkDeleteReasons(ctx, &inventorydto.DeleteReasonsReq{ProjectID: project, IDs: []string{id, missing}}), missing)
		if err := svc.BulkDeleteReasons(ctx, &inventorydto.DeleteReasonsReq{ProjectID: project, IDs: []string{id, "0" + id, "+" + id}}); err != nil {
			t.Fatalf("被拒绝的混合批次应保留可删除的原因：%v", err)
		}
	})
	t.Run("库存预警", func(t *testing.T) {
		var id string
		if err := db.Table("inventory_stocks").Select("id").Where("project_id = ? AND sku_code = ?", project, "USED-1").Scan(&id).Error; err != nil || id == "" {
			t.Fatalf("查找库存行失败：%v", err)
		}
		missing := uuid.NewString()
		_, err := svc.BulkUpdateStockAlertThreshold(ctx, &inventorydto.BulkStockAlertThresholdReq{ProjectID: project, IDs: []string{id, missing}, AlertThreshold: 37})
		checkRejected(t, err, missing)
		var found int64
		if err := db.Table("inventory_skus").Select("alert_fixed_threshold").Where("project_id = ? AND sku_code = ?", project, "USED-1").Scan(&found).Error; err != nil || found != 0 {
			t.Fatalf("被拒绝的库存阈值不应写入：%d，%v", found, err)
		}
	})
}

func TestTransferBulkReusesStatusRulesAndRollsBack(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	_, stock := mustTransferStock(t, f, from.ID, "批量调拨", 10)
	create := func() string {
		t.Helper()
		result, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
			ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
			Lines: []inventorydto.TransferLineReq{{StockID: stock, Quantity: 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return result.ID
	}
	first, second := create(), create()
	if _, err := f.inventory.CancelTransfer(ctx, &inventorydto.TransferCancelReq{ProjectID: f.projectID, ID: second}); err != nil {
		t.Fatal(err)
	}
	for _, act := range []func(req *inventorydto.TransferBulkReq) error{
		func(req *inventorydto.TransferBulkReq) error { return f.inventory.BulkApproveTransfers(ctx, req) },
		func(req *inventorydto.TransferBulkReq) error { return f.inventory.BulkCancelTransfers(ctx, req) },
	} {
		err := act(&inventorydto.TransferBulkReq{ProjectID: f.projectID, IDs: []string{first, second}})
		if !errors.Is(err, inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)) {
			t.Fatalf("已取消调拨单应拒绝混合批次：%v", err)
		}
		row, err := f.inventory.GetTransfer(ctx, &inventorydto.GetTransferReq{ProjectID: f.projectID, ID: first})
		if err != nil || row == nil || row.Transfer == nil || row.Transfer.Status != "requested" {
			t.Fatalf("混合批次改动了待审核调拨单：%v，%v", row, err)
		}
	}
	if err := f.inventory.BulkApproveTransfers(ctx, &inventorydto.TransferBulkReq{ProjectID: f.projectID, IDs: []string{first, create()}}); err != nil {
		t.Fatalf("正常调拨批次应可全部审核：%v", err)
	}
}
