package orderdto

// OrderReserveDrawerQuery 是打开预占异常处理抽屉的查询参数。
type OrderReserveDrawerQuery struct {
	Project string `form:"project"`
	OrderID string `form:"orderId"`
}

// RetryOrderReserveReq 是一键重试预占的表单提交请求。
type RetryOrderReserveReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	OrderID   uint64 `form:"orderId" json:"orderId" binding:"required"`
}

// OrderReserveDrawerResp 是预占异常处理抽屉的渲染视图（由 service 一次算齐）。
type OrderReserveDrawerResp struct {
	SelectedProject string
	OrderID         uint64
	OrderNo         string
	Status          string
	ReserveStatus   string
	FulfillError    string
	MissingSKUs     []string
	CanRetry        bool
}
