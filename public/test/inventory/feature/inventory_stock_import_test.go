package feature

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
)

// buildImportXLSX 造一张三列表格：编码 / 名称 / 数量。
func buildImportXLSX(t *testing.T, rows [][]string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := "Sheet1"
	_ = f.SetSheetRow(sheet, "A1", &[]string{"编码", "名称", "数量"})
	for i, r := range rows {
		cellRow := make([]any, len(r))
		for j := range r {
			cellRow[j] = r[j]
		}
		_ = f.SetSheetRow(sheet, "A"+itoa(i+2), &cellRow)
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("生成 xlsx 失败: %v", err)
	}
	return buf.Bytes()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	out := ""
	for n > 0 {
		out = string(rune('0'+n%10)) + out
		n /= 10
	}
	return out
}

// Excel 直传内容解析（不经过媒体库）：精确匹配 ×2 + 未匹配 1。
func TestStockImportPreviewMatchesWarehouseSKUs(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "导入匹配")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, wh.ID, 10, "purchase_in")
	existingSKU := f.stockSKUOf(t, v.ID, wh.ID)

	second := createStock(t, f, wh.ID, "IMPORT_EXTRA", 3, true)

	content := buildImportXLSX(t, [][]string{
		{existingSKU, "", "20"},
		{"IMPORT_EXTRA", "", "8"},
		{"GHOST_999", "没有这行", "5"},
	})
	preview, err := f.inventory.ParseStockImportFile(ctx, f.projectID, wh.ID, "stock.xlsx", content)
	if err != nil {
		t.Fatalf("解析预览失败: %v", err)
	}
	if len(preview.Rows) != 3 {
		t.Fatalf("应解析出 3 行，实际 %d", len(preview.Rows))
	}
	if preview.Rows[0].MatchedBy != "exact" || preview.Rows[0].CurrentQuantity != 10 ||
		preview.Rows[0].Delta != 10 {
		t.Fatalf("首行应按编码精确命中、当前 10、差额 +10，实际 %+v", preview.Rows[0])
	}
	if preview.Rows[1].MatchedStockID != second.ID {
		t.Fatalf("第二行应命中 IMPORT_EXTRA，实际 %+v", preview.Rows[1])
	}
	if preview.Rows[2].MatchedStockID != "" {
		t.Fatalf("第三行不该匹配到任何货行，实际 %+v", preview.Rows[2])
	}
}

// 整批提交：已有货行校准 + 未匹配行显式新建，按差额写盘点流水。
func TestStockImportCommitAdjustsAndCreates(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "导入提交")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, wh.ID, 10, "purchase_in")
	existingSKU := f.stockSKUOf(t, v.ID, wh.ID)

	res, err := f.inventory.CommitStockImport(ctx, &inventorydto.StockImportCommitReq{
		ProjectID: f.projectID, WarehouseID: wh.ID, Remark: "月度盘点",
		OperatorID: "1", OperatorName: "张三",
		Rows: []inventorydto.StockImportCommitRow{
			{SKUCode: existingSKU, TargetQuantity: 4},
			{SKUCode: "NEW_ROW_1", Name: "新进货", TargetQuantity: 7, CreateNew: true},
		},
	})
	if err != nil {
		t.Fatalf("整批提交失败: %v", err)
	}
	if res.Adjusted != 2 || res.Created != 1 {
		t.Fatalf("应调整 2 行、新建 1 行，实际 %+v", res)
	}
	if got := f.stockQty(t, v.ID, wh.ID); got != 4 {
		t.Fatalf("已有货行应校准为 4，实际 %d", got)
	}
	var newQty int
	if err := f.db.Raw("SELECT quantity FROM inventory_stocks WHERE warehouse_id = ? AND sku_code = ?",
		wh.ID, "NEW_ROW_1").Scan(&newQty).Error; err != nil {
		t.Fatalf("读新建货行失败: %v", err)
	}
	if newQty != 7 {
		t.Fatalf("新建货行应为 7 件，实际 %d", newQty)
	}
	// 两条调整 / 新建都应写盘点流水，且带操作人姓名。
	var n int
	if err := f.db.Raw("SELECT COUNT(*) FROM inventory_stock_movements WHERE project_id = ? "+
		"AND source_type = ? AND operator_name = ?", f.projectID, "batch_import", "张三").
		Scan(&n).Error; err != nil {
		t.Fatalf("读流水失败: %v", err)
	}
	if n != 2 {
		t.Fatalf("应写 2 条批量导入流水（带操作人），实际 %d", n)
	}
}

// 目标低于已预占：整批回滚，任何一行都不生效。
func TestStockImportCommitRejectsBelowReservedAtomically(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p1 := mustProduct(t, f, "导入回滚 A")
	v1 := f.firstVariant(t, p1.ID)
	changeIn(t, f, p1, v1, wh.ID, 10, "purchase_in")
	sku1 := f.stockSKUOf(t, v1.ID, wh.ID)

	p2 := mustProduct(t, f, "导入回滚 B")
	v2 := f.firstVariant(t, p2.ID)
	changeIn(t, f, p2, v2, wh.ID, 10, "purchase_in")
	sku2 := f.stockSKUOf(t, v2.ID, wh.ID)

	// 把 v2 的 6 件预占掉。
	if _, err := f.inventory.ReserveStock(ctx, &inventorydto.ReserveStockReq{
		ProjectID: f.projectID, SourceType: "order", SourceRef: "SO-import",
		Lines: []inventorydto.ReserveStockLine{{VariantID: v2.ID, Quantity: 6, WarehouseID: wh.ID}},
	}); err != nil {
		t.Fatalf("预占失败: %v", err)
	}

	_, err := f.inventory.CommitStockImport(ctx, &inventorydto.StockImportCommitReq{
		ProjectID: f.projectID, WarehouseID: wh.ID,
		Rows: []inventorydto.StockImportCommitRow{
			{SKUCode: sku1, TargetQuantity: 5},
			{SKUCode: sku2, TargetQuantity: 3}, // 3 < 已预占 6，必须被拒
		},
	})
	if err == nil {
		t.Fatalf("目标低于预占数应整批失败")
	}
	if got := f.stockQty(t, v1.ID, wh.ID); got != 10 {
		t.Fatalf("整批回滚后 v1 应仍为 10，实际 %d", got)
	}
	if got := f.stockQty(t, v2.ID, wh.ID); got != 10 {
		t.Fatalf("整批回滚后 v2 应仍为 10，实际 %d", got)
	}
}

// 体积 / 类型 / 空内容都按明确的业务错误拒绝。
func TestStockImportRejectsBadFiles(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)

	if _, err := f.inventory.ParseStockImportFile(ctx, f.projectID, wh.ID, "x.txt", []byte("a,b")); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrImportFileTypeInvalid)) {
		t.Fatalf("非表格扩展名应报 ErrImportFileTypeInvalid，实际 %v", err)
	}
	if _, err := f.inventory.ParseStockImportFile(ctx, f.projectID, wh.ID, "x.csv", nil); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrImportFileEmpty)) {
		t.Fatalf("空内容应报 ErrImportFileEmpty，实际 %v", err)
	}
	// CSV 正常解析（表头中文关键字识别）。
	csvBody := strings.Join([]string{"编码,名称,数量", "CSV_SKU_1,红茶,3"}, "\n")
	preview, err := f.inventory.ParseStockImportFile(ctx, f.projectID, wh.ID, "x.csv", []byte(csvBody))
	if err != nil {
		t.Fatalf("CSV 解析失败: %v", err)
	}
	if len(preview.Rows) != 1 || preview.Rows[0].RawSKU != "CSV_SKU_1" || preview.Rows[0].RawQuantity != 3 {
		t.Fatalf("CSV 行解析不对: %+v", preview.Rows)
	}
}

// stockSKUOf 读该变体在仓里的货行编码。
func (f *invFixture) stockSKUOf(t *testing.T, variantID, warehouseID string) string {
	t.Helper()
	var sku string
	if err := f.db.Raw("SELECT sku_code FROM inventory_stocks WHERE variant_id = ? AND warehouse_id = ?",
		variantID, warehouseID).Scan(&sku).Error; err != nil {
		t.Fatalf("读货行编码失败: %v", err)
	}
	if sku == "" {
		t.Fatalf("变体 %s 在仓 %s 没有货行", variantID, warehouseID)
	}
	return sku
}

func TestStockImportRejectsForeignWarehouseStockID(t *testing.T) {
	f, from, to := newTransferFixture(t)
	if f == nil {
		return
	}
	first := createStock(t, f, from.ID, "SAME", 6, true)
	other := createStock(t, f, to.ID, "SAME", 8, true)
	before := f.movementCount(t)
	_, err := f.inventory.CommitStockImport(context.Background(), &inventorydto.StockImportCommitReq{
		ProjectID: f.projectID, WarehouseID: from.ID, Rows: []inventorydto.StockImportCommitRow{
			{StockID: first.ID, TargetQuantity: 3}, {StockID: other.ID, TargetQuantity: 1},
		},
	})
	if !errors.Is(err, inventoryenums.Err(inventoryenums.ErrItemNotInSourceWarehouse)) {
		t.Fatalf("应拒绝跨仓货行 %v", err)
	}
	if f.movementCount(t) != before {
		t.Fatal("失败导入不应新建流水")
	}
	for id, want := range map[string]int{first.ID: 6, other.ID: 8} {
		var qty int
		if err := f.db.Raw("SELECT quantity FROM inventory_stocks WHERE id = ?", id).Row().Scan(&qty); err != nil || qty != want {
			t.Fatalf("跨仓导入未回滚 %d %v", qty, err)
		}
	}
}
