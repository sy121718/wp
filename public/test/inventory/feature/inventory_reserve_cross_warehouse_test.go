package feature

import (
	"context"
	"strconv"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
)

// 跨仓预占按扣减优先级（deduct_priority ASC）拆分；默认仓停用后仍能预占成功。
// 这条路径保证「默认仓」不再是被订单预占的硬依赖：货摆在哪个仓就从哪个仓占。
func TestReserveAcrossWarehousesByPriorityWithoutDefault(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	def := f.createWarehouse(t, "DF", "默认仓", true)
	a := f.createWarehouseWithPriority(t, "AA", "A 仓", 10)
	b := f.createWarehouseWithPriority(t, "BB", "B 仓", 20)

	p := mustProduct(t, f, "ReserveAcross")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, a.ID, 3, "purchase_in")
	changeIn(t, f, p, v, b.ID, 10, "purchase_in")

	// 把默认仓迁到 B（默认仓本身不可被停用），再把原默认仓停掉：
	// 预占不得依赖「默认仓」这个标记，也不得依赖任一停用仓。
	yes := true
	if _, err := f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{
		ID: b.ID, IsDefault: &yes,
	}); err != nil {
		t.Fatalf("把默认仓迁到 B 失败: %v", err)
	}
	disabled := inventoryenums.StatusDisabled
	if _, err := f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{
		ID: def.ID, Status: &disabled,
	}); err != nil {
		t.Fatalf("停用原默认仓失败: %v", err)
	}

	res, err := f.inventory.ReserveStock(ctx, &inventorydto.ReserveStockReq{
		ProjectID: f.projectID, SourceType: "order", SourceRef: "SO-across",
		Lines: []inventorydto.ReserveStockLine{{VariantID: v.ID, Quantity: 5}},
	})
	if err != nil {
		t.Fatalf("未指定仓库的预占应按优先级跨仓成功，实际失败: %v", err)
	}
	if got := f.stockReserved(t, v.ID, a.ID); got != 3 {
		t.Fatalf("优先级 10 的仓应先占满 3 件，实际 %d", got)
	}
	if got := f.stockReserved(t, v.ID, b.ID); got != 2 {
		t.Fatalf("剩余 2 件应落在优先级 20 的仓，实际 %d", got)
	}
	if got := f.stockReserved(t, v.ID, def.ID); got != 0 {
		t.Fatalf("停用的默认仓不得被预占，实际 %d", got)
	}
	if len(res.Lines) != 2 {
		t.Fatalf("跨仓拆分应回两行分仓事实，实际 %d 行", len(res.Lines))
	}
}

// 分仓不足时整单拒绝：不能只占一部分再返回成功。
func TestReserveAcrossWarehousesRejectsWhenTotalShort(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	a := f.createWarehouseWithPriority(t, "AA", "A 仓", 10)
	b := f.createWarehouseWithPriority(t, "BB", "B 仓", 20)
	p := mustProduct(t, f, "ReserveShort")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, a.ID, 2, "purchase_in")
	changeIn(t, f, p, v, b.ID, 2, "purchase_in")

	if _, err := f.inventory.ReserveStock(ctx, &inventorydto.ReserveStockReq{
		ProjectID: f.projectID, SourceType: "order", SourceRef: "SO-short2",
		Lines: []inventorydto.ReserveStockLine{{VariantID: v.ID, Quantity: 5}},
	}); err == nil {
		t.Fatalf("跨仓合计只有 4 件，预占 5 件必须失败")
	}
	if got := f.stockReserved(t, v.ID, a.ID); got != 0 {
		t.Fatalf("整单拒绝时 A 仓预占必须回到 0，实际 %d", got)
	}
	if got := f.stockReserved(t, v.ID, b.ID); got != 0 {
		t.Fatalf("整单拒绝时 B 仓预占必须回到 0，实际 %d", got)
	}
}

// 显式指定仓库的行不受跨仓拆分影响。
func TestReserveExplicitWarehouseIgnoresPriority(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	a := f.createWarehouseWithPriority(t, "AA", "A 仓", 10)
	b := f.createWarehouseWithPriority(t, "BB", "B 仓", 20)
	p := mustProduct(t, f, "ReserveExplicit")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, a.ID, 9, "purchase_in")
	changeIn(t, f, p, v, b.ID, 9, "purchase_in")

	if _, err := f.inventory.ReserveStock(ctx, &inventorydto.ReserveStockReq{
		ProjectID: f.projectID, SourceType: "order", SourceRef: "SO-explicit",
		Lines: []inventorydto.ReserveStockLine{{VariantID: v.ID, Quantity: 4, WarehouseID: b.ID}},
	}); err != nil {
		t.Fatalf("显式选 B 仓预占失败: %v", err)
	}
	if got := f.stockReserved(t, v.ID, b.ID); got != 4 {
		t.Fatalf("显式选 B 仓应占满 4 件，实际 %d", got)
	}
	if got := f.stockReserved(t, v.ID, a.ID); got != 0 {
		t.Fatalf("优先级更高的 A 仓不该被占用，实际 %d", got)
	}
}

func TestOutboundConsumesOnlyOwnedReservation(t *testing.T) {
	f := newInvFixture(t)
	ctx := t.Context()
	a := f.createWarehouse(t, "A1", "甲仓", true)
	b := f.createWarehouseWithPriority(t, "B1", "乙仓", 20)
	p := mustProduct(t, f, "预占归属")
	v := f.firstVariant(t, p.ID)
	for _, wh := range []string{a.ID, b.ID} {
		changeIn(t, f, p, v, wh, 10, "purchase_in")
	}
	reserve := func(wh, ref string, n int) {
		if _, err := f.inventory.ReserveStock(ctx, &inventorydto.ReserveStockReq{ProjectID: f.projectID, SourceType: "order", SourceRef: ref, Lines: []inventorydto.ReserveStockLine{{VariantID: v.ID, SKUCode: v.SKUCode, WarehouseID: wh, Quantity: n}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.inventory.ReserveStock(ctx, &inventorydto.ReserveStockReq{ProjectID: f.projectID, SourceType: "order", Lines: []inventorydto.ReserveStockLine{{VariantID: v.ID, WarehouseID: a.ID, Quantity: 1}}}); err == nil {
		t.Fatal("来源为空不能混入同一笔预占")
	}
	reserve(a.ID, "A", 3)
	reserve(b.ID, "B", 5)
	ship := func(source, owner string, n int) error {
		order, err := f.inventory.CreateOutboundOrder(ctx, &inventorydto.CreateOutboundReq{ProjectID: f.projectID, SourceRef: source, ReservationRef: owner, Lines: []inventorydto.OutboundLineReq{{SKUCode: v.SKUCode, Quantity: n}}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.inventory.ShipOutbound(ctx, &inventorydto.ShipOutboundReq{
			ProjectID: f.projectID, ID: order.ID, CarrierName: "快递", TrackingNo: source, AttachmentIDs: []int64{f.voucher(t)},
			ItemID: []string{order.Items[0].ID}, ItemShipQty: []string{strconv.Itoa(n)}, ItemWarehouse: []string{b.ID},
		})
		return err
	}
	if err := ship("gift", "", 2); err != nil {
		t.Fatal(err)
	}
	if got := f.stockReserved(t, v.ID, b.ID); got != 5 {
		t.Fatalf("赠品挤占了其他订单 %d", got)
	}
	if err := ship("reship", "", 4); err == nil {
		t.Fatal("补发不能扣减预占")
	}
	if err := ship("no-ownership", "missing", 1); err == nil {
		t.Fatal("无归属凭据不能消费预占")
	}
	if err := ship("package", "A", 3); err != nil {
		t.Fatal(err)
	}
	if f.stockQty(t, v.ID, a.ID) != 10 || f.stockReserved(t, v.ID, a.ID) != 0 || f.stockQty(t, v.ID, b.ID) != 5 || f.stockReserved(t, v.ID, b.ID) != 5 {
		t.Fatal("跨仓出库没有按归属核销，或错误释放其他订单预占")
	}
}
