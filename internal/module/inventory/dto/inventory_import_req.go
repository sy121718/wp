package inventorydto

// StockImportPreviewRow 是预览表的一行：原表三列 + 匹配到的仓库 SKU + 目标差额。
type StockImportPreviewRow struct {
	Index int

	RawSKU      string
	RawName     string
	RawQuantity int

	// MatchedStockID 为空 = 这一行没有匹配到仓库 SKU（可显式新建）。
	MatchedStockID  string
	MatchedSKU      string
	MatchedName     string
	MatchedBy       string // exact / fuzzy / ""
	CurrentQuantity int
	Delta           int
}

// StockImportPreviewResp 是解析完成后返回给核对表的渲染数据。
type StockImportPreviewResp struct {
	ProjectID      string
	WarehouseID    string
	WarehouseCode  string
	WarehouseName  string
	FileName       string
	TotalCount     int
	MatchedCount   int
	UnmatchedCount int
	Rows           []StockImportPreviewRow
}

// StockImportCommitRow 是提交时的一行：用户确认后的目标值（不是原表值）。
type StockImportCommitRow struct {
	StockID        string `json:"stockId"`
	SKUCode        string `json:"skuCode"`
	Name           string `json:"name"`
	TargetQuantity int    `json:"targetQuantity"`
	// CreateNew 表示该行在提交时若找不到仓库 SKU 就按 SKUCode + Name 新建一条。
	CreateNew bool `json:"createNew"`
}

// StockImportCommitReq 是整批提交：所有行要么全部生效，要么全部回滚。
type StockImportCommitReq struct {
	ProjectID   string                 `json:"projectId" form:"projectId"`
	WarehouseID string                 `json:"warehouseId" form:"warehouseId" binding:"required"`
	Remark      string                 `json:"remark" form:"remark"`
	Rows        []StockImportCommitRow `json:"rows" form:"rows" binding:"required"`

	// 操作人由控制器从会话注入。
	OperatorID   string `json:"-" form:"-"`
	OperatorName string `json:"-" form:"-"`
}

type StockImportCommitResp struct {
	Adjusted int
	Created  int
}

// StockImportQuery 是 Excel 批量导入预览的查询参数：媒体库表格附件 id + 目标仓。
// 媒体库选择控件是多选，第一步只需一张表：多给时取第一个有效 id。
type StockImportQuery struct {
	ProjectID    string  `form:"projectId"`
	WarehouseID  string  `form:"warehouseId" binding:"required"`
	AttachmentID []int64 `form:"attachmentId" binding:"required"`
}

// FirstAttachmentID 取请求里的第一个有效附件 id；没有则返回 0。
func (q *StockImportQuery) FirstAttachmentID() int64 {
	for _, id := range q.AttachmentID {
		if id > 0 {
			return id
		}
	}
	return 0
}
