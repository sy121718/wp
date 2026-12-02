package inventorydto

// CostRevalQuery 是成本重估抽屉的查询参数（带出仓库与 SKU 上下文）。
type CostRevalQuery struct {
	ProjectID   string `form:"projectId"`
	WarehouseID string `form:"warehouseId"`
	SKUCode     string `form:"skuCode"`
}

// CostRevalForm 是成本重估单的抽屉表单。
type CostRevalForm struct {
	ProjectID     string  `form:"projectId"`
	WarehouseID   string  `form:"warehouseId" binding:"required"`
	SKUCode       string  `form:"skuCode" binding:"required"`
	AfterCost     float64 `form:"afterCost"`
	Reason        string  `form:"reason"`
	AttachmentIDs []int64 `form:"attachmentIds"`
}
