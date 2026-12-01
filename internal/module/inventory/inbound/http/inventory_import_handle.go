package inventoryhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// InventoryStockImportPreviewTemplate 是 Excel 批量更新库存的核对表片段。
const InventoryStockImportPreviewTemplate = "admin/inventory/inventory_stock_import_preview.html"

// InventoryStockImportPreview 解析已入库的表格附件，返回逐行核对表。
//
// 文件先经媒体库上传（唯一的入库通道），这里只按附件 id 读内容；
// 前端两步走：本端点出核对表 → 用户确认后提交 Commit。
func (h *inventoryPageHandle) InventoryStockImportPreview(c *gin.Context) {
	query, err := binding.ParseQuery[inventorydto.StockImportQuery](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	res, perr := h.importService.ParseStockImportAttachment(c.Request.Context(),
		query.ProjectID, query.WarehouseID, query.AttachmentID)
	if perr != nil {
		inventoryFail(c, perr)
		return
	}
	pageview.RenderFragment(c, InventoryStockImportPreviewTemplate, res)
}

// InventoryStockImportCommit 提交整批校准：任一行失败整批回滚。
func (h *inventoryPageHandle) InventoryStockImportCommit(c *gin.Context) {
	req, err := binding.ParseJSON[inventorydto.StockImportCommitReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}
	// 操作人身份只从会话取，不接受客户端绑定。
	req.OperatorID = builtin.GetUsername(c)
	req.OperatorName = builtin.OperatorName(c)
	if _, cerr := h.importService.CommitStockImport(c.Request.Context(), req); cerr != nil {
		inventoryFail(c, cerr)
		return
	}
	inventoryWriteOK(c)
}
