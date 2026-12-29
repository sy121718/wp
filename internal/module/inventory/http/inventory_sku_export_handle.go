package inventoryhttp

import (
	"fmt"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/utils/export"
	"go_wp/pkg/web"
)

func stockSKUExportColumns() []export.Column[inventorydto.StockSKUExportRow] {
	return []export.Column[inventorydto.StockSKUExportRow]{
		{Key: "skuCode", Label: "SKU 编码", Extract: func(r inventorydto.StockSKUExportRow) any { return r.SKUCode }},
		{Key: "name", Label: "商品名称", Extract: func(r inventorydto.StockSKUExportRow) any { return r.Name }},
		{Key: "warehouseName", Label: "仓库", Extract: func(r inventorydto.StockSKUExportRow) any { return r.WarehouseName }},
		{Key: "warehouseCode", Label: "仓库编码", Extract: func(r inventorydto.StockSKUExportRow) any { return r.WarehouseCode }},
		{Key: "externalSku", Label: "外部编码", Extract: func(r inventorydto.StockSKUExportRow) any { return r.ExternalSKU }},
		{Key: "barcode", Label: "条码", Extract: func(r inventorydto.StockSKUExportRow) any { return r.Barcode }},
		{Key: "quantity", Label: "在库数量", Extract: func(r inventorydto.StockSKUExportRow) any {
			if !r.TrackQuantity {
				return "∞"
			}
			return r.Quantity
		}},
		{Key: "reservedQuantity", Label: "预占", Extract: func(r inventorydto.StockSKUExportRow) any { return r.ReservedQuantity }},
		{Key: "availableQuantity", Label: "可售", Extract: func(r inventorydto.StockSKUExportRow) any {
			if !r.TrackQuantity {
				return "∞"
			}
			return r.AvailableQuantity
		}},
		{Key: "alertThreshold", Label: "预警阈值", Extract: func(r inventorydto.StockSKUExportRow) any { return r.AlertThreshold }},
		{Key: "costPrice", Label: "成本", Extract: func(r inventorydto.StockSKUExportRow) any {
			if r.CostPrice == nil {
				return ""
			}
			return *r.CostPrice
		}},
		{Key: "freightPrice", Label: "运费", Extract: func(r inventorydto.StockSKUExportRow) any {
			if r.FreightPrice == nil {
				return ""
			}
			return *r.FreightPrice
		}},
		{Key: "status", Label: "状态", Extract: func(r inventorydto.StockSKUExportRow) any { return r.Status }},
		{Key: "remark", Label: "备注", Extract: func(r inventorydto.StockSKUExportRow) any { return r.Remark }},
		{Key: "updatedAt", Label: "更新时间", Extract: func(r inventorydto.StockSKUExportRow) any { return r.UpdatedAt }},
	}
}

// InventoryStockSKUsExport 按当前筛选条件或勾选 ID 导出仓库 SKU；xlsx 格式按仓库分工作表。
func (h *Handle) InventoryStockSKUsExport(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[inventorydto.StockSKUExportQuery](c)
	if err != nil {
		return nil, err
	}
	format, err := export.ParseFormat(query.Format)
	if err != nil {
		return nil, err
	}
	cols, err := export.ResolveColumns(stockSKUExportColumns(), query.Fields)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	rawProject := strings.TrimSpace(query.Project)
	if rawProject == "" {
		rawProject = strings.TrimSpace(query.ProjectID)
	}
	selected := projectcontract.PickSelected(rawProject, projects)
	rows, err := h.stock.ExportWarehouseSKUs(ctx, selected, query)
	if err != nil {
		return nil, err
	}

	baseName := fmt.Sprintf("inventory-skus-%s", selected[:min(8, len(selected))])
	if format != export.FormatXLSX {
		return export.Serve(c, inventoryErrScene, baseName, "仓库SKU", format, cols, rows)
	}
	return export.ServeXLSXSheets(c, inventoryErrScene, baseName, cols, groupStockSKUSheetsByWarehouse(rows))
}

func groupStockSKUSheetsByWarehouse(rows []inventorydto.StockSKUExportRow) []export.Sheet[inventorydto.StockSKUExportRow] {
	if len(rows) == 0 {
		return []export.Sheet[inventorydto.StockSKUExportRow]{{Name: "仓库SKU"}}
	}
	sheets := make([]export.Sheet[inventorydto.StockSKUExportRow], 0, 4)
	index := make(map[string]int, 4)
	for _, r := range rows {
		key := strings.TrimSpace(r.WarehouseID)
		if key == "" {
			key = strings.TrimSpace(r.WarehouseCode)
		}
		if key == "" {
			key = "default"
		}
		pos, ok := index[key]
		if !ok {
			label := strings.TrimSpace(r.WarehouseName)
			if label == "" {
				label = strings.TrimSpace(r.WarehouseCode)
			}
			if label == "" {
				label = "仓库SKU"
			}
			pos = len(sheets)
			index[key] = pos
			sheets = append(sheets, export.Sheet[inventorydto.StockSKUExportRow]{Name: label})
		}
		sheets[pos].Rows = append(sheets[pos].Rows, r)
	}
	return sheets
}
