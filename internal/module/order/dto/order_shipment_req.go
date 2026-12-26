package orderdto

type ShipLineReq struct {
	OrderItemID uint64 `form:"orderItemId" json:"orderItemId" binding:"required"`

	WarehouseID string `form:"warehouseId" json:"warehouseId"`
	Quantity    int    `form:"quantity" json:"quantity"`
}

type ShipOrderReq struct {
	OrderID   uint64 `form:"orderId" json:"orderId" binding:"required"`
	ProjectID string `form:"projectId" json:"projectId"`
	RequestID string `form:"requestId" json:"requestId"`

	CarrierID   string `form:"carrierId" json:"carrierId"`
	CarrierName string `form:"carrierName" json:"carrierName"`
	TrackingNo  string `form:"trackingNo" json:"trackingNo"`
	Remark      string `form:"remark" json:"remark"`

	OperatorID   int64  `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`

	Lines []ShipLineReq `form:"-" json:"lines"`
}

type ListShipmentReq struct {
	OrderID   uint64 `form:"orderId" json:"orderId" binding:"required"`
	ProjectID string `form:"projectId" json:"projectId"`
}

type CarrierCreateReq struct {
	ProjectID           string `form:"projectId" json:"projectId"`
	Code                string `form:"code" json:"code" binding:"required"`
	Name                string `form:"name" json:"name" binding:"required"`
	TrackingURLTemplate string `form:"trackingUrlTemplate" json:"trackingUrlTemplate"`
	Sort                int    `form:"sort" json:"sort"`
}

type CarrierUpdateReq struct {
	ID        string  `form:"id" json:"id" binding:"required"`
	ProjectID string  `form:"projectId" json:"projectId"`
	Code      *string `form:"code" json:"code"`
	Name      *string `form:"name" json:"name"`

	TrackingURLTemplate *string `form:"trackingUrlTemplate" json:"trackingUrlTemplate"`
	Status              *string `form:"status" json:"status"`
	Sort                *int    `form:"sort" json:"sort"`
}

// CarrierFormReq 是承运商新建 / 编辑页的共用表单：ID 为空时新建。
type CarrierFormReq struct {
	ID                  string `form:"id"`
	ProjectID           string `form:"projectId"`
	Code                string `form:"code" binding:"required"`
	Name                string `form:"name" binding:"required"`
	TrackingURLTemplate string `form:"trackingUrlTemplate"`
	Sort                int    `form:"sort"`
}

// CarrierDeleteReq 是承运商删除的入参：只带 id 与工程，删除前的引用检查在 service。
type CarrierDeleteReq struct {
	ID        string `form:"id" binding:"required"`
	ProjectID string `form:"projectId"`
}

// CarrierBulkStatusReq 是承运商批量启用/停用表单。
type CarrierBulkStatusReq struct {
	ProjectID string   `form:"projectId"`
	IDs       []string `form:"ids"`
	Status    string   `form:"status" binding:"required"`
}

// CarrierBulkDeleteReq 是承运商批量删除表单。
type CarrierBulkDeleteReq struct {
	ProjectID string   `form:"projectId"`
	IDs       []string `form:"ids"`
}

type ListCarrierReq struct {
	ProjectID string `form:"projectId" json:"projectId"`

	IncludeDisabled bool `form:"includeDisabled" json:"includeDisabled"`
}

type PendingShipReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	Keyword   string `form:"keyword" json:"keyword"`
	Page      int    `form:"page" json:"page"`
	Offset    int    `form:"offset" json:"offset"`
	Limit     int    `form:"limit" json:"limit"`
}

type ShipmentPageQueryReq struct {
	ProjectID string `form:"project" json:"project"`
	Keyword   string `form:"keyword" json:"keyword"`
	Page      int    `form:"page" json:"page"`
	Limit     int    `form:"limit" json:"limit"`
}

// 三个表单数组按同一行提交，必须等长，避免数量错配到其它订单项。
type ShipOrderFormReq struct {
	ShipOrderReq
	LineItemIDs      []string `form:"lines[][orderItemId]" json:"-"`
	LineQuantities   []string `form:"lines[][quantity]" json:"-"`
	LineWarehouseIDs []string `form:"lines[][warehouseId]" json:"-"`
}
