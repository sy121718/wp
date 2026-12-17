package inventoryhttp

import (
	"net/http"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// InventoryStockImportPreviewTemplate 是 Excel 批量更新库存的核对表片段。
const InventoryStockImportPreviewTemplate = "admin/inventory/drawers/inventory_stock_import_preview.html"

// InventoryStockImportFormTemplate 是 Excel 批量更新库存第一步（选仓 + 选表格）抽屉。
const InventoryStockImportFormTemplate = "admin/inventory/drawers/inventory_stock_import_form.html"

// InventoryStockImportForm 渲染「选目标仓 + 从媒体库选表格」的第一步抽屉。
func (h *Handle) InventoryStockImportForm(c *web.Ctx) {
	d, _, _, _, _ := h.stockSKUFormPage(c)
	if d == nil {
		return
	}
	pageview.RenderFragment(c, InventoryStockImportFormTemplate, d)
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
func (h *Handle) InventoryStockImportPreview(c *web.Ctx) {
	query, err := binding.ParseQuery[inventorydto.StockImportQuery](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	attachmentID := query.FirstAttachmentID()
	if attachmentID == 0 {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	res, perr := h.svc.ParseStockImportAttachment(c.Request().Context(),
		query.ProjectID, query.WarehouseID, attachmentID)
	if perr != nil {
		inventoryFail(c, perr)
		return
	}
	pageview.RenderFragment(c, InventoryStockImportPreviewTemplate, res)
}

// InventoryStockImportCommit 提交整批校准：任一行失败整批回滚。
func (h *Handle) InventoryStockImportCommit(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.StockImportCommitReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}
	// 操作人身份只从会话取，不接受客户端绑定。
	req.OperatorID = mw.GetUsername(c)
	req.OperatorName = builtin.OperatorName(c)
	if _, cerr := h.svc.CommitStockImport(c.Request().Context(), req); cerr != nil {
		inventoryFail(c, cerr)
		return
	}
	inventoryWriteOK(c)
}
