package inventoryhttp

import (
	"net/http"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

// InventoryStockImportPreviewTemplate 是 Excel 批量更新库存的核对表片段。
const InventoryStockImportPreviewTemplate = "admin/inventory/drawers/inventory_stock_import_preview.html"

// InventoryStockImportFormTemplate 是 Excel 批量更新库存第一步（选仓 + 选表格）抽屉。
const InventoryStockImportFormTemplate = "admin/inventory/drawers/inventory_stock_import_form.html"

// InventoryStockImportForm 渲染「选目标仓 + 从媒体库选表格」的第一步抽屉。
func (h *Handle) InventoryStockImportForm(c *web.Ctx) (web.Result, error) {
	d, _, _, _, _, err := h.stockSKUFormPage(c)
	if err != nil {
		return nil, err
	}
	return c.Fragment(InventoryStockImportFormTemplate, d), nil
}

// InventoryStockImportTemplate 下载导入模板：列名与解析器认的列一一对应，
// 让人不必靠猜去拼表头（猜错的表现是「解析出 0 行」而不是报错）。
func (h *Handle) InventoryStockImportTemplate(c *web.Ctx) {
	c.SetHeader("Content-Type", "text/csv; charset=utf-8")
	c.SetHeader("Content-Disposition", "attachment; filename=inventory-import-template.csv")
	// BOM 让 Excel 按 UTF-8 打开，否则中文列名会变乱码。
	c.String(http.StatusOK, "\ufeffskuCode,name,quantity\r\nSKU-001,示例商品,10\r\n")
}

// InventoryStockImportPreview 解析已入库的表格附件，返回逐行核对表。
//
// 文件先经媒体库上传（唯一的入库通道），这里只按附件 id 读内容；
// 前端两步走：本端点出核对表 → 用户确认后提交 Commit。
func (h *Handle) InventoryStockImportPreview(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[inventorydto.StockImportQuery](c)
	if err != nil {
		return nil, err
	}
	attachmentID := query.FirstAttachmentID()
	if attachmentID == 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	res, err := h.svc.ParseStockImportAttachment(c.Request().Context(),
		query.ProjectID, query.WarehouseID, attachmentID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(InventoryStockImportPreviewTemplate, res), nil
}

// InventoryStockImportCommit 提交整批校准：任一行失败整批回滚。
func (h *Handle) InventoryStockImportCommit(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.StockImportCommitReq](c)
	if err != nil {
		return nil, err
	}
	// 操作人身份只从会话取，不接受客户端绑定。
	req.OperatorID = builtin.CurrentUserIDText(c)
	req.OperatorName = builtin.OperatorName(c)
	if _, err := h.svc.CommitStockImport(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
