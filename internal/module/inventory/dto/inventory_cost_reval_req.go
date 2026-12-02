package inventorydto

// CostRevalForm 是成本重估单的抽屉表单。
type CostRevalForm struct {
	ProjectID     string  `form:"projectId"`
	WarehouseID   string  `form:"warehouseId" binding:"required"`
	SKUCode       string  `form:"skuCode" binding:"required"`
	AfterCost     float64 `form:"afterCost"`
	Reason        string  `form:"reason"`
	AttachmentIDs []int64 `form:"attachmentIds"`
}
