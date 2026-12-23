package feature

import (
	"context"
	"testing"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
)

// mustPurchaseOrderWithFees 建一张带整单额外费用的采购单。
func mustPurchaseOrderWithFees(t *testing.T, f *purchaseFixture, code, sourceID, warehouseID string,
	lines []purchasedto.PurchaseLineReq, shipping, tax, other *float64) *purchasedto.PurchaseOrderResp {
	t.Helper()
	res, err := f.purchase.CreatePurchaseOrder(context.Background(), &purchasedto.CreatePurchaseOrderReq{
		ProjectID: f.projectID, Code: code, SourceID: sourceID, WarehouseID: warehouseID, Lines: lines,
		ShippingFee: shipping, TaxFee: tax, OtherFee: other,
	})
	if err != nil {
		t.Fatalf("建带费用的采购单 %s 失败: %v", code, err)
	}
	return res
}

// stockCostInPurchase 读该变体在仓里的库存行成本。
func stockCostInPurchase(t *testing.T, f *purchaseFixture, variantID, warehouseID string) *float64 {
	t.Helper()
	var row struct {
		Cost *float64 `gorm:"column:cost"`
	}
	if err := f.db.Raw("SELECT cost_price AS cost FROM inventory_stocks WHERE variant_id = ? AND warehouse_id = ?",
		variantID, warehouseID).Scan(&row).Error; err != nil {
		t.Fatalf("读库存行成本失败: %v", err)
	}
	return row.Cost
}

// receiptItemUnitPrice 读入库单行的成交单价。
func receiptItemUnitPrice(t *testing.T, f *purchaseFixture, receiptCode string) float64 {
	t.Helper()
	var price float64
	if err := f.db.Raw("SELECT i.unit_price FROM inventory_purchase_receipt_items AS i "+
		"JOIN inventory_purchase_receipts AS r ON r.id = i.receipt_id WHERE r.code = ?",
		receiptCode).Scan(&price).Error; err != nil {
		t.Fatalf("读入库单行单价失败: %v", err)
	}
	return price
}

// 到岸成本：整单运费/税费/其他费按本批到货件数平摊进「库存行成本」，
// 入库单行的成交单价保持供货商报价不变。
func TestReceiptAllocatesLandedCostByPiece(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	source := mustPurchaseSource(t, f, "SUP_LANDED", "跨境供应商", "external")
	p := mustProductPriced(t, f, "到岸成本", 100)
	v := f.firstVariant(t, p.ID)

	shipping, tax, other := 120.0, 60.0, 20.0
	order := mustPurchaseOrderWithFees(t, f, "PO-LANDED-1", source.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 10, 100)},
		&shipping, &tax, &other)

	// 10 件 → 每件分摊 (120+60+20)/10 = 20 元。
	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 10, "PO-LANDED-1-R1")

	if got := stockCostInPurchase(t, f, v.ID, wh.ID); got == nil || *got != 120 {
		t.Fatalf("库存行成本应为 100 元成交价 + 20 元到岸分摊 = 120，实际 %v", got)
	}
	if got := receiptItemUnitPrice(t, f, "PO-LANDED-1-R1"); got != 100 {
		t.Fatalf("入库单行单价必须保持成交价 100（运费是另一笔账），实际 %v", got)
	}
}

// 分批到货时按本批件数分摊：整单费用不会在第一批就被全部摊掉。
func TestLandedCostSpreadAcrossPartialReceipts(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	wh := f.createWarehouse(t, "SH", "上海仓", true)
	source := mustPurchaseSource(t, f, "SUP_PART", "分批供应商", "external")
	p := mustProductPriced(t, f, "分批到货", 50)
	v := f.firstVariant(t, p.ID)

	shipping := 100.0
	order := mustPurchaseOrderWithFees(t, f, "PO-LANDED-2", source.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 10, 50)},
		&shipping, nil, nil)

	// 整单 10 件、运费 100 元：每件固定摊 10 元，与本批收多少件无关。
	// 第一批 4 件：单位成本 50+10=60。
	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 4, "PO-LANDED-2-R1")
	if got := stockCostInPurchase(t, f, v.ID, wh.ID); got == nil || *got != 60 {
		t.Fatalf("首批 4 件成本应为 50+10=60，实际 %v", got)
	}

	// 第二批 6 件：仍摊 10 元/件 → 60；两批加权仍是 60。
	// 关键：整单 100 元运费只被摊一次，不会被每批重复计入。
	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 6, "PO-LANDED-2-R2")
	if got := stockCostInPurchase(t, f, v.ID, wh.ID); got == nil || *got != 60 {
		t.Fatalf("分批收货不得重复分摊运费，两批后成本应仍为 60，实际 %v", got)
	}
}

// 收货凭证写入回执；未给凭证也能收货（凭证非强制，强制在订单出库那一环）。
func TestReceiptStoresVoucher(t *testing.T) {
	f := newPurchaseFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "GZ", "广州仓", true)
	source := mustPurchaseSource(t, f, "SUP_VOUCHER", "凭证供应商", "external")
	p := mustProductPriced(t, f, "凭证收货", 10)
	v := f.firstVariant(t, p.ID)
	order := mustPurchaseOrder(t, f, "PO-VOUCHER-1", source.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 2, 10)})
	for _, ids := range [][]int64{nil, {0, -1}} {
		_, err := f.purchase.RegisterReceipt(ctx, &purchasedto.RegisterReceiptReq{
			ProjectID: f.projectID, OrderID: order.ID, RequestID: "PO-VOUCHER-1-R1", AttachmentIDs: ids,
			Lines: []purchasedto.ReceiptLineReq{{LineID: order.Lines[0].ID, Quantity: 2}},
		})
		if err == nil || err.Error() != purchaseenums.ErrAttachmentRequired || orderReceiptCount(t, f, order.ID) != 0 {
			t.Fatalf("默认强制有效凭证 %v，实际 %v", ids, err)
		}
	}
	att1, att2 := mustAttachmentID(t, f.db), mustAttachmentID(t, f.db)

	res, err := f.purchase.RegisterReceipt(ctx, &purchasedto.RegisterReceiptReq{
		ProjectID: f.projectID, OrderID: order.ID, RequestID: "PO-VOUCHER-1-R1",
		AttachmentIDs: []int64{att1, att2},
		Lines:         []purchasedto.ReceiptLineReq{{LineID: order.Lines[0].ID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("带凭证的收货失败: %v", err)
	}
	if len(res.AttachmentIDs) != 2 || res.AttachmentIDs[0] != att1 || res.AttachmentIDs[1] != att2 {
		t.Fatalf("回执应带回两张凭证 [%d %d]，实际 %v", att1, att2, res.AttachmentIDs)
	}
}
