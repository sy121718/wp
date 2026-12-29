package feature

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventoryservice "go_wp/internal/module/inventory/service"
	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

type stubAttachments struct {
	mediacontract.MediaService
	known  map[int64]bool
	onList func([]uint64)
}

func (s *stubAttachments) ListByIDs(_ context.Context, ids []uint64) ([]*mediadto.AttachmentResp, error) {
	if s.onList != nil {
		s.onList(ids)
	}
	out := make([]*mediadto.AttachmentResp, 0, len(ids))
	for _, id := range ids {
		if !s.known[int64(id)] {
			return nil, inventoryenums.Err(inventoryenums.ErrAttachmentNotFound)
		}
		out = append(out, &mediadto.AttachmentResp{ID: id, FileName: "voucher.pdf"})
	}
	return out, nil
}

func mustApproveTransfer(t *testing.T, f *invFixture, id string) {
	t.Helper()
	if _, err := f.inventory.ApproveTransfer(context.Background(), &inventorydto.TransferApproveReq{
		ProjectID: f.projectID, ID: id,
	}); err != nil {
		t.Fatalf("同意调拨失败: %v", err)
	}
}

func (f *invFixture) transferStockID(t *testing.T, variantID, warehouseID string) string {
	t.Helper()
	var id string
	if err := f.db.Raw("SELECT id FROM inventory_stocks WHERE variant_id = ? AND warehouse_id = ?",
		variantID, warehouseID).Scan(&id).Error; err != nil {
		t.Fatalf("读库存行 id 失败: %v", err)
	}
	if id == "" {
		t.Fatalf("该变体在仓 %s 没有库存行", warehouseID)
	}
	return id
}

func (f *invFixture) unclaimedStockID(t *testing.T, warehouseID, sku string) string {
	t.Helper()
	var id string
	if err := f.db.Raw("SELECT id FROM inventory_stocks WHERE warehouse_id = ? AND sku_code = ? AND variant_id IS NULL",
		warehouseID, sku).Scan(&id).Error; err != nil {
		t.Fatalf("读未认领行 id 失败: %v", err)
	}
	if id == "" {
		t.Fatalf("仓 %s 里没有未认领行 %s", warehouseID, sku)
	}
	return id
}

type savedTransferItem struct {
	Vouchers []struct {
		AttachmentID int64     `json:"attachment_id"`
		UsageType    string    `json:"usage_type"`
		Sort         int       `json:"sort"`
		CreateTime   time.Time `json:"create_time"`
	} `json:"vouchers"`
	Extra int64 `json:"extra"`
}

func (f *invFixture) transferItem(t *testing.T, transferID string) savedTransferItem {
	t.Helper()
	var row struct{ Item json.RawMessage }
	err := rls.InProjectScope(context.Background(), f.db, f.projectID, func(tx *gorm.DB) error {
		return tx.Table("inventory_transfers").Select("item").
			Where("project_id = ? AND id = ?", f.projectID, transferID).Take(&row).Error
	})
	if err != nil {
		t.Fatalf("读取调拨单扩展数据失败 %v", err)
	}
	var item savedTransferItem
	if err := json.Unmarshal(row.Item, &item); err != nil {
		t.Fatalf("解析调拨单扩展数据失败 %v", err)
	}
	return item
}

func newTransferFixture(t *testing.T) (*invFixture, *inventorydto.WarehouseResp, *inventorydto.WarehouseResp) {
	t.Helper()
	f := newInvFixture(t)
	if f == nil {
		return nil, nil, nil
	}

	f.createWarehouse(t, "DF", "默认仓", true)
	from := f.createWarehouse(t, "SZ", "苏州仓", false)
	to := f.createWarehouse(t, "SH", "上海仓", false)
	return f, from, to
}

// 发起时不预设目标仓：签收那一步选仓并把货写进该仓；未指定仓的签收必须被拦住。
func TestTransferTargetChosenAtReceive(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	f.createWarehouse(t, "DF", "默认仓", true)
	from := f.createWarehouse(t, "SZ", "苏州仓", false)
	to := f.createWarehouse(t, "SH", "上海仓", false)
	p := mustProduct(t, f, "调拨签选定仓")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 5, "purchase_in")
	stockID := f.transferStockID(t, v.ID, from.ID)

	created, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("不预设目标仓的发起应成功，实际 %v", err)
	}
	if created.ToWarehouseID != "" {
		t.Fatalf("未预设目标仓时 ToWarehouseID 应为空，实际 %q", created.ToWarehouseID)
	}
	if _, err := f.inventory.ApproveTransfer(ctx, &inventorydto.TransferApproveReq{
		ProjectID: f.projectID, ID: created.ID,
	}); err != nil {
		t.Fatalf("审批未定目标仓的调拨应成功（签收再定），实际 %v", err)
	}
	if _, err := f.inventory.ShipTransfer(ctx, &inventorydto.TransferShipReq{
		ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{f.voucher(t)},
	}); err != nil {
		t.Fatalf("出货失败: %v", err)
	}
	if got := f.stockQty(t, v.ID, from.ID); got != 3 {
		t.Fatalf("出货后源仓应剩 3 件，实际 %d", got)
	}

	// 签收不带目标仓：必须拒绝，且货不能落到任何仓。
	if _, err := f.inventory.ReceiveTransfer(ctx, &inventorydto.TransferReceiveReq{
		ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{f.voucher(t)},
	}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrTransferToWarehouseRequired)) {
		t.Fatalf("未指定目标仓的签收应报 ErrTransferToWarehouseRequired，实际 %v", err)
	}
	if got := f.stockQty(t, v.ID, to.ID); got != 0 {
		t.Fatalf("签收被拒时目标仓不得入货，实际 %d 件", got)
	}

	// 签收选目标仓：货进该仓，单据落 completed。
	done, err := f.inventory.ReceiveTransfer(ctx, &inventorydto.TransferReceiveReq{
		ProjectID: f.projectID, ID: created.ID, ToWarehouseID: to.ID, AttachmentIDs: []int64{f.voucher(t)},
	})
	if err != nil {
		t.Fatalf("带目标仓的签收应成功，实际 %v", err)
	}
	if done.Status != "completed" || done.ToWarehouseID != to.ID {
		t.Fatalf("签收后应 completed 且目标仓为 SH，实际 %q / %q", done.Status, done.ToWarehouseID)
	}
	if got := f.stockQty(t, v.ID, to.ID); got != 2 {
		t.Fatalf("签收后目标仓应到 2 件，实际 %d", got)
	}
}

func TestTransferSameWarehouseRejected(t *testing.T) {
	f, from, _ := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	p := mustProduct(t, f, "调拨同仓")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 5, "purchase_in")
	stockID := f.transferStockID(t, v.ID, from.ID)

	_, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: from.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 1}},
	})
	if !errors.Is(err, inventoryenums.Err(inventoryenums.ErrTransferSameWarehouse)) {
		t.Fatalf("源仓 = 目标仓应报 ErrTrfSameWh，实际 %v", err)
	}
}

func TestTransferItemMustBelongToSourceWarehouse(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	p := mustProduct(t, f, "调拨跨仓明细")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 5, "purchase_in")
	changeIn(t, f, p, v, to.ID, 5, "purchase_in")

	toStockID := f.transferStockID(t, v.ID, to.ID)

	_, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: toStockID, Quantity: 1}},
	})
	if !errors.Is(err, inventoryenums.Err(inventoryenums.ErrItemNotInSourceWarehouse)) {
		t.Fatalf("明细里塞别的仓的 stock_id 应报 ErrSrcWhNoItem，实际 %v", err)
	}
}

func TestTransferRejectsInsufficientAvailable(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	p := mustProduct(t, f, "调拨可售")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 10, "purchase_in")

	if _, err := f.inventory.ReserveStock(ctx, &inventorydto.ReserveStockReq{
		ProjectID: f.projectID, SourceType: "order", SourceRef: "SO-transfer",
		Lines: []inventorydto.ReserveStockLine{{VariantID: v.ID, Quantity: 8, WarehouseID: from.ID}},
	}); err != nil {
		t.Fatalf("预占失败: %v", err)
	}
	stockID := f.transferStockID(t, v.ID, from.ID)

	_, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 5}},
	})
	if !errors.Is(err, inventoryenums.Err(inventoryenums.ErrStockNotEnough)) {
		t.Fatalf("可售不足（10−8=2，要调 5）应报 ErrStkTooLow，实际 %v", err)
	}
}

func TestTransferRequiresVoucherOnShipAndReceive(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	atts := &stubAttachments{known: map[int64]bool{1: true, 2: true}}
	f.inventory = inventoryservice.NewService(f.db, f.projects, "", atts)
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})

	p := mustProduct(t, f, "调拨凭证")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 5, "purchase_in")
	stockID := f.transferStockID(t, v.ID, from.ID)

	created, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}

	mustApproveTransfer(t, f, created.ID)
	if _, err := f.inventory.ShipTransfer(ctx, &inventorydto.TransferShipReq{ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{0, -1}}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)) {
		t.Fatalf("无有效凭证：%v", err)
	}
	if _, err := f.inventory.ShipTransfer(ctx, &inventorydto.TransferShipReq{
		ProjectID: f.projectID, ID: created.ID,
	}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)) {
		t.Fatalf("无凭证出货应报 ErrAttachNeed，实际 %v", err)
	}

	detail, gerr := f.inventory.GetTransfer(ctx, &inventorydto.GetTransferReq{ProjectID: f.projectID, ID: created.ID})
	if gerr != nil {
		t.Fatalf("读调拨单失败: %v", gerr)
	}
	if detail.Transfer.Status != "pending" {
		t.Fatalf("被拒的出货不该改状态，实际 %q", detail.Transfer.Status)
	}
	if got := f.stockQty(t, v.ID, from.ID); got != 5 {
		t.Fatalf("被拒的出货不该动源仓数量，实际 %d", got)
	}

	shipped, err := f.inventory.ShipTransfer(ctx, &inventorydto.TransferShipReq{
		ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{1},
	})
	if err != nil {
		t.Fatalf("带凭证出货失败: %v", err)
	}
	if shipped.Status != "in_transit" {
		t.Fatalf("出货后状态应为 in_transit，实际 %q", shipped.Status)
	}

	if _, err := f.inventory.ReceiveTransfer(ctx, &inventorydto.TransferReceiveReq{
		ProjectID: f.projectID, ID: created.ID,
	}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)) {
		t.Fatalf("无凭证签收应报 ErrAttachNeed，实际 %v", err)
	}
	detail, _ = f.inventory.GetTransfer(ctx, &inventorydto.GetTransferReq{ProjectID: f.projectID, ID: created.ID})
	if detail.Transfer.Status != "in_transit" {
		t.Fatalf("被拒的签收不该改状态，实际 %q", detail.Transfer.Status)
	}
}

func TestTransferUnknownAttachmentRollsBack(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	atts := &stubAttachments{known: map[int64]bool{1: true}}
	f.inventory = inventoryservice.NewService(f.db, f.projects, "", atts)
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})

	p := mustProduct(t, f, "调拨坏凭证")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 5, "purchase_in")
	stockID := f.transferStockID(t, v.ID, from.ID)
	created, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}

	mustApproveTransfer(t, f, created.ID)
	if _, err := f.inventory.ShipTransfer(ctx, &inventorydto.TransferShipReq{
		ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{1, 999},
	}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrAttachmentNotFound)) {
		t.Fatalf("凭证不存在应报 ErrAttMissing，实际 %v", err)
	}
	if got := len(f.transferItem(t, created.ID).Vouchers); got != 0 {
		t.Fatalf("被拒的出货不该留下凭证行，实际 %d 条", got)
	}
	if got := f.stockQty(t, v.ID, from.ID); got != 5 {
		t.Fatalf("被拒的出货不该动源仓数量，实际 %d", got)
	}
}

func TestTransferFullChain(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	atts := &stubAttachments{known: map[int64]bool{1: true, 2: true}}
	f.inventory = inventoryservice.NewService(f.db, f.projects, "", atts)
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})

	p := mustProduct(t, f, "调拨全链路")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 10, "purchase_in")
	stockID := f.transferStockID(t, v.ID, from.ID)
	before := f.movementCount(t)

	created, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 5}},
	})
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}

	mustApproveTransfer(t, f, created.ID)
	if _, err := f.inventory.ShipTransfer(ctx, &inventorydto.TransferShipReq{
		ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{1},
	}); err != nil {
		t.Fatalf("出货失败: %v", err)
	}
	if got := f.stockQty(t, v.ID, from.ID); got != 5 {
		t.Fatalf("出货后源仓应剩 5，实际 %d", got)
	}
	if got := f.movementCount(t); got != before+1 {
		t.Fatalf("出货应写 1 条流水，期望 %d，实际 %d", before+1, got)
	}
	var sourceType, sourceRef, reason string
	if qerr := f.db.Raw("SELECT source_type, source_ref, reason_code FROM inventory_stock_movements "+
		"WHERE project_id = ? ORDER BY create_time DESC LIMIT 1", f.projectID).
		Row().Scan(&sourceType, &sourceRef, &reason); qerr != nil {
		t.Fatalf("读流水失败: %v", qerr)
	}
	if sourceType != "transfer" || reason != "transfer_out" {
		t.Fatalf("出货流水的来源/原因不对：%q / %q", sourceType, reason)
	}

	received, err := f.inventory.ReceiveTransfer(ctx, &inventorydto.TransferReceiveReq{
		ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{2},
	})
	if err != nil {
		t.Fatalf("签收失败: %v", err)
	}
	if received.Status != "completed" {
		t.Fatalf("签收后状态应为 completed，实际 %q", received.Status)
	}
	var toQty int
	if qerr := f.db.Raw("SELECT quantity FROM inventory_stocks WHERE variant_id = ? AND warehouse_id = ?",
		v.ID, to.ID).Row().Scan(&toQty); qerr != nil {
		t.Fatalf("读目标仓库存失败: %v", qerr)
	}
	if toQty != 5 {
		t.Fatalf("签收后目标仓应有 5 件，实际 %d", toQty)
	}

	vouchers := f.transferItem(t, created.ID).Vouchers
	if len(vouchers) != 2 || vouchers[0].UsageType != "receive" || vouchers[0].AttachmentID != 2 ||
		vouchers[1].UsageType != "ship" || vouchers[1].AttachmentID != 1 {
		t.Fatalf("主单应保留签收和出货凭证，实际 %+v", vouchers)
	}
}

func TestTransferUnclaimedStock(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	atts := &stubAttachments{known: map[int64]bool{1: true, 2: true}}
	f.inventory = inventoryservice.NewService(f.db, f.projects, "", atts)
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})

	loose := createStock(t, f, from.ID, "TRANSFER_ORPHAN", 6, true)
	created, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: loose.ID, Quantity: 4}},
	})
	if err != nil {
		t.Fatalf("未认领行的调拨建单失败: %v", err)
	}
	mustApproveTransfer(t, f, created.ID)
	if _, err := f.inventory.ShipTransfer(ctx, &inventorydto.TransferShipReq{
		ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{1},
	}); err != nil {
		t.Fatalf("未认领行出货失败: %v", err)
	}
	if _, err := f.inventory.ReceiveTransfer(ctx, &inventorydto.TransferReceiveReq{
		ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{2},
	}); err != nil {
		t.Fatalf("未认领行签收失败: %v", err)
	}

	var variantID *string
	var qty int
	if qerr := f.db.Raw("SELECT variant_id, quantity FROM inventory_stocks "+
		"WHERE warehouse_id = ? AND sku_code = ?", to.ID, "TRANSFER_ORPHAN").
		Row().Scan(&variantID, &qty); qerr != nil {
		t.Fatalf("读目标仓未认领行失败: %v", qerr)
	}
	if variantID != nil {
		t.Fatalf("未认领的货调拨之后目标仓仍应是未认领（variant_id 为 NULL），实际 %v", *variantID)
	}
	if qty != 4 {
		t.Fatalf("目标仓该行应有 4 件，实际 %d", qty)
	}
}

func TestTransferIdempotentByRequestID(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	p := mustProduct(t, f, "调拨幂等")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 5, "purchase_in")
	stockID := f.transferStockID(t, v.ID, from.ID)

	req := &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		RequestID: "transfer-req-1",
		Lines:     []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 1}},
	}
	first, err := f.inventory.CreateTransfer(ctx, req)
	if err != nil {
		t.Fatalf("首次建单失败: %v", err)
	}
	second, err := f.inventory.CreateTransfer(ctx, req)
	if err != nil {
		t.Fatalf("重复建单应幂等成功: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("同一 request_id 应命中同一张单，实际 %s vs %s", first.ID, second.ID)
	}
	var n int64
	if qerr := f.db.Raw("SELECT COUNT(*) FROM inventory_transfers WHERE project_id = ?",
		f.projectID).Scan(&n).Error; qerr != nil {
		t.Fatalf("查调拨单数失败: %v", qerr)
	}
	if n != 1 {
		t.Fatalf("同一 request_id 只该有 1 张单，实际 %d 张", n)
	}
}

func TestTransferVoucherStagesAndConcurrentShip(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	atts := &stubAttachments{known: map[int64]bool{1: true, 2: true, 3: true}}
	f.inventory = inventoryservice.NewService(f.db, f.projects, "", atts)
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})
	p := mustProduct(t, f, "调拨凭证分阶段")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 5, "purchase_in")
	stockID := f.transferStockID(t, v.ID, from.ID)
	created, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		Lines:         []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 1}},
		AttachmentIDs: []int64{3, 1, 3},
	})
	if err != nil {
		t.Fatalf("建单失败 %v", err)
	}
	other, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "调拨凭证隔离"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.inventory.GetTransfer(ctx, &inventorydto.GetTransferReq{ProjectID: other.ID, ID: created.ID}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrTransferNotFound)) {
		t.Fatalf("其他工程不应读到凭证 %v", err)
	}
	if _, err := f.inventory.ApproveTransfer(ctx, &inventorydto.TransferApproveReq{ProjectID: other.ID, ID: created.ID}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrTransferNotFound)) {
		t.Fatalf("其他工程不应能操作调拨单 %v", err)
	}
	item := f.transferItem(t, created.ID)
	if len(item.Vouchers) != 2 {
		t.Fatalf("申请凭证应去重 %+v", item.Vouchers)
	}
	// 模拟同一张调拨单上其他业务已经写入的扩展字段。
	const extra = 9007199254740993
	item.Extra = extra
	raw, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := rls.InProjectScope(ctx, f.db, f.projectID, func(tx *gorm.DB) error {
		return tx.Table("inventory_transfers").Where("project_id = ? AND id = ?", f.projectID, created.ID).Update("item", string(raw)).Error
	}); err != nil {
		t.Fatal(err)
	}
	mustApproveTransfer(t, f, created.ID)
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, shipErr := f.inventory.ShipTransfer(ctx, &inventorydto.TransferShipReq{
				ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{1, 1, 2},
			})
			results <- shipErr
		}()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)) || f.stockQty(t, v.ID, from.ID) != 4 {
		t.Fatalf("并发出货应只成功并扣库一次 %v / %v", first, second)
	}
	if _, err := f.inventory.ReceiveTransfer(ctx, &inventorydto.TransferReceiveReq{
		ProjectID: f.projectID, ID: created.ID, AttachmentIDs: []int64{3, 3},
	}); err != nil {
		t.Fatal(err)
	}
	got := f.transferItem(t, created.ID)
	if got.Extra != extra || len(got.Vouchers) != 5 {
		t.Fatalf("主单扩展字段或阶段凭证丢失 %+v", got)
	}
	var batches [][]uint64
	atts.onList = func(ids []uint64) { batches = append(batches, ids) }
	detail, err := f.inventory.GetTransfer(ctx, &inventorydto.GetTransferReq{ProjectID: f.projectID, ID: created.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || len(batches[0]) != 3 {
		t.Fatalf("跨阶段的 5 条凭证只需一次批量查询 3 个附件，实际 %v", batches)
	}
	if len(detail.ShipAttachments) != 2 || len(detail.RequestAttachments) != 2 || len(detail.ReceiveAttachments) != 1 || len(detail.Transfer.Attachments) != 5 {
		t.Fatalf("凭证分组错误 %+v", detail)
	}
	for i, want := range []struct {
		stage string
		id    int64
		sort  int
	}{
		{"receive", 3, 0}, {"request", 3, 0}, {"request", 1, 1}, {"ship", 1, 0}, {"ship", 2, 1},
	} {
		row, brief := got.Vouchers[i], detail.Transfer.Attachments[i]
		if row.UsageType != want.stage || row.AttachmentID != want.id || row.Sort != want.sort || row.CreateTime.IsZero() ||
			brief.UsageType != want.stage || brief.AttachmentID != want.id || brief.FileName != "voucher.pdf" {
			t.Fatalf("第 %d 个凭证的存储或附件回读错误 %+v / %+v", i, row, brief)
		}
	}
}

func TestTransferCancelOnlyPending(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	atts := &stubAttachments{known: map[int64]bool{1: true}}
	f.inventory = inventoryservice.NewService(f.db, f.projects, "", atts)
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})
	p := mustProduct(t, f, "调拨取消")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 5, "purchase_in")
	stockID := f.transferStockID(t, v.ID, from.ID)

	pending, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	if _, err := f.inventory.CancelTransfer(ctx, &inventorydto.TransferCancelReq{
		ProjectID: f.projectID, ID: pending.ID, Remark: "计划改了",
	}); err != nil {
		t.Fatalf("pending 的单取消应成功: %v", err)
	}

	shipped, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{
		ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID,
		Lines: []inventorydto.TransferLineReq{{StockID: stockID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("建第二张单失败: %v", err)
	}
	mustApproveTransfer(t, f, shipped.ID)
	if _, err := f.inventory.ShipTransfer(ctx, &inventorydto.TransferShipReq{
		ProjectID: f.projectID, ID: shipped.ID, AttachmentIDs: []int64{1},
	}); err != nil {
		t.Fatalf("出货失败: %v", err)
	}
	if _, err := f.inventory.CancelTransfer(ctx, &inventorydto.TransferCancelReq{
		ProjectID: f.projectID, ID: shipped.ID,
	}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)) {
		t.Fatalf("in_transit 的单取消应报 ErrTrfStatusBad，实际 %v", err)
	}
}

func TestTransferUnclaimedRechecksReservedAndAuditsActors(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	f.inventory = inventoryservice.NewService(f.db, f.projects, "", &stubAttachments{known: map[int64]bool{1: true, 2: true}})
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})
	src := createStock(t, f, from.ID, "TR-LOOSE", 6, true)
	dst := createStock(t, f, to.ID, "TR-LOOSE", 3, true)
	v := f.firstVariant(t, mustProduct(t, f, "目标归属").ID)
	if err := f.db.Exec("UPDATE inventory_stocks SET variant_id=?, cost_price=2 WHERE id=?", v.ID, dst.ID).Error; err != nil {
		t.Fatal(err)
	}
	tr, err := f.inventory.CreateTransfer(ctx, &inventorydto.CreateTransferReq{ProjectID: f.projectID, FromWarehouseID: from.ID, ToWarehouseID: to.ID, Lines: []inventorydto.TransferLineReq{{StockID: src.ID, Quantity: 3}}})
	if err != nil {
		t.Fatal(err)
	}
	mustApproveTransfer(t, f, tr.ID)
	if err := f.db.Exec("UPDATE inventory_stocks SET reserved_quantity=4,cost_price=4 WHERE id=?", src.ID).Error; err != nil {
		t.Fatal(err)
	}
	before := f.movementCount(t)
	ship := &inventorydto.TransferShipReq{ProjectID: f.projectID, ID: tr.ID, OperatorID: 41, OperatorName: "发货人", AttachmentIDs: []int64{1}}
	if _, err := f.inventory.ShipTransfer(ctx, ship); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrStockNotEnough)) {
		t.Fatalf("发货必须复核预占 %v", err)
	}
	if f.movementCount(t) != before || len(f.transferItem(t, tr.ID).Vouchers) != 0 {
		t.Fatal("拒绝后不应有流水或出货凭证")
	}
	if err := f.db.Exec("UPDATE inventory_stocks SET reserved_quantity=3 WHERE id=?", src.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.inventory.ShipTransfer(ctx, ship); err != nil {
		t.Fatal(err)
	}
	if f.movementCount(t) != before+1 {
		t.Fatal("发货后应立即记录一条出库流水")
	}
	receive := &inventorydto.TransferReceiveReq{ProjectID: f.projectID, ID: tr.ID, OperatorID: 42, OperatorName: "签收人", AttachmentIDs: []int64{2}}
	if _, err := f.inventory.ReceiveTransfer(ctx, receive); err != nil {
		t.Fatal(err)
	}
	if _, err := f.inventory.ReceiveTransfer(ctx, receive); err == nil {
		t.Fatal("重复签收应拒绝")
	}
	if f.movementCount(t) != before+2 {
		t.Fatal("应有且仅有两条调拨流水")
	}
	var qty, reserved int
	if err := f.db.Raw("SELECT quantity,reserved_quantity FROM inventory_stocks WHERE id=?", src.ID).Row().Scan(&qty, &reserved); err != nil || qty != 3 || reserved != 3 {
		t.Fatalf("源仓预占异常 %d %d %v", qty, reserved, err)
	}
	var cost float64
	if err := f.db.Raw("SELECT quantity,cost_price FROM inventory_stocks WHERE id=? AND variant_id=?", dst.ID, v.ID).Row().Scan(&qty, &cost); err != nil || qty != 6 || cost != 3 {
		t.Fatalf("目标仓未合并或丢失归属 %d %v %v", qty, cost, err)
	}
	for _, want := range []struct {
		id, operator, name string
		delta              int
	}{{src.ID, "41", "发货人", -3}, {dst.ID, "42", "签收人", 3}} {
		var n int
		err := f.db.Raw("SELECT COUNT(*) FROM inventory_stock_movements WHERE stock_id=? AND source_type='transfer' AND source_ref=? AND operator_id=? AND operator_name=? AND delta=? AND total_cost=?", want.id, tr.TransferNo, want.operator, want.name, want.delta, want.delta*4).Row().Scan(&n)
		if err != nil || n != 1 {
			t.Fatalf("调拨流水错误 %+v %d %v", want, n, err)
		}
	}
}

func TestCreateTransferConcurrent(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	p := mustProduct(t, f, "并发调拨")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, from.ID, 100, "purchase_in")
	stock := f.transferStockID(t, v.ID, from.ID)
	type result struct {
		request string
		resp    *inventorydto.TransferResp
		err     error
	}
	const requests = 6
	ch := make(chan result, requests*2)
	start := make(chan struct{})
	for i := range requests * 2 {
		go func() {
			<-start
			id := fmt.Sprintf("req-%d", i%requests)
			r, err := f.inventory.CreateTransfer(context.Background(), &inventorydto.CreateTransferReq{ProjectID: f.projectID, RequestID: id, FromWarehouseID: from.ID, ToWarehouseID: to.ID, Lines: []inventorydto.TransferLineReq{{StockID: stock, Quantity: 1}}})
			ch <- result{id, r, err}
		}()
	}
	close(start)
	seen := map[string]string{}
	numbers := map[string]string{}
	for range requests * 2 {
		x := <-ch
		if x.err != nil {
			t.Error(x.err)
			continue
		}
		if old := seen[x.request]; old != "" && old != x.resp.ID {
			t.Errorf("请求重复建单：%s", x.request)
		}
		if old := numbers[x.resp.TransferNo]; old != "" && old != x.request {
			t.Errorf("调拨号冲突：%s", x.resp.TransferNo)
		}
		seen[x.request] = x.resp.ID
		numbers[x.resp.TransferNo] = x.request
	}
	if len(seen) != requests || len(numbers) != requests {
		t.Fatalf("并发建单结果不符 %v %v", seen, numbers)
	}
}
