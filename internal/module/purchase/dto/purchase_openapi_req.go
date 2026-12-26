package purchasedto

type PurchaseCatalogQuery struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	Keyword   string `form:"keyword" binding:"max=100"`
	Page      int    `form:"page" binding:"min=0,max=10000"`
}

type PurchaseDraftReq struct {
	ProjectID   string `json:"projectId" binding:"required,uuid"`
	Code        string `json:"code" binding:"required,max=32"`
	SourceID    string `json:"sourceId" binding:"required,uuid"`
	WarehouseID string `json:"warehouseId" binding:"required,uuid"`
	SKUCode     string `json:"skuCode" binding:"required,max=100"`
	Quantity    int    `json:"quantity" binding:"required,min=1,max=1000000"`
	Currency    string `json:"currency" binding:"required,len=3,alpha"`
	UnitPrice   string `json:"unitPrice" binding:"required,max=16"`
	Remark      string `json:"remark" binding:"max=256"`
}

type PurchaseRemarkReq struct {
	ProjectID      string  `json:"projectId" binding:"required,uuid"`
	ID             string  `json:"id" binding:"required,uuid"`
	ExpectedRemark *string `json:"expectedRemark" binding:"required,max=256"`
	Remark         string  `json:"remark" binding:"required,max=256"`
}
