package orderdto

type VisitorOrderListReq struct {
	SiteID    string `json:"-" form:"-"`
	ProjectID string `json:"projectId" form:"projectId" binding:"required,uuid"`
	Status    string `json:"status" form:"status"`
	Page      int    `json:"page" form:"page" binding:"min=0"`
	Limit     int    `json:"limit" form:"limit" binding:"min=0,max=50"`
	UserID    uint64 `json:"-" form:"-"`
}

type VisitorOrderDetailReq struct {
	SiteID    string `json:"-" form:"-"`
	OrderID   uint64 `json:"orderId" form:"orderId" binding:"required"`
	ProjectID string `json:"projectId" form:"projectId" binding:"required,uuid"`
	UserID    uint64 `json:"-" form:"-"`
}

type VisitorOrderToolsReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	OrderID   uint64 `form:"orderId" binding:"required"`
	Tracking  bool   `form:"tracking"`
	Reorder   bool   `form:"reorder"`
	SiteID    string `form:"-" json:"-"`
	SalesMode string `form:"-" json:"-"`
	UserID    uint64 `form:"-" json:"-"`
}
