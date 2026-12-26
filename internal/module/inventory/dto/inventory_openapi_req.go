package inventorydto

type WarehouseQuery struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
}

type WarehouseCreate struct {
	ProjectID string `json:"projectId" binding:"required,uuid"`
	Code      string `json:"code" binding:"required,max=32"`
	Name      string `json:"name" binding:"required,max=100"`
}

type WarehouseRename struct {
	ProjectID    string `json:"projectId" binding:"required,uuid"`
	ID           string `json:"id" binding:"required,uuid"`
	Name         string `json:"name" binding:"required,max=100"`
	ExpectedName string `json:"expectedName" binding:"required,max=100"`
}

type StockQuery struct {
	ProjectID   string `form:"projectId" binding:"required,uuid"`
	WarehouseID string `form:"warehouseId" binding:"omitempty,uuid"`
	SKUCode     string `form:"skuCode" binding:"max=128"`
	Page        int    `form:"page" binding:"min=0,max=10000"`
}

type TransferRequest struct {
	ProjectID       string `json:"projectId" binding:"required,uuid"`
	FromWarehouseID string `json:"fromWarehouseId" binding:"required,uuid"`
	ToWarehouseID   string `json:"toWarehouseId" binding:"required,uuid"`
	StockID         string `json:"stockId" binding:"required,uuid"`
	Quantity        int    `json:"quantity" binding:"required,min=1,max=1000000"`
}
