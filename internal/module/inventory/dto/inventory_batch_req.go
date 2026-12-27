package inventorydto

import "time"

// CreateInboundBatchReq 是跨模块（采购收货/调拨签收/手工入库/盘盈）在事务内建批的请求。
type CreateInboundBatchReq struct {
	ProjectID    string
	WarehouseID  string
	StockID      string
	SKUCode      string
	SourceType   string // purchase | transfer | manual | import | return | reconcile
	SourceRef    string
	ReceivedAt   time.Time
	Quantity     int
	Currency     string
	FXRate       *float64
	UnitCost     float64
	UnitFreight  float64
	BaseUnitCost float64
	Remark       string
	OperatorID   string
	OperatorName string
}

// BatchAllocationPick 指定某条出库/调拨/退货行的批次分配。
type BatchAllocationPick struct {
	BatchID  string `json:"batchId"`
	Quantity int    `json:"quantity"`
}

// DeductBatchReq 是事务内按指定批次或 FIFO 扣减批次余量的请求。
type DeductBatchReq struct {
	ProjectID    string
	WarehouseID  string
	SKUCode      string
	ActionType   string // outbound | purchase_return | transfer_out | adjust_out
	RefType      string // outbound_order | purchase_return | transfer | stock_change
	RefID        string
	RefItemID    string
	Quantity     int
	Picks        []BatchAllocationPick // 为空时自动按最早入库时间 FIFO 扣减
	Remark       string
	OperatorID   string
	OperatorName string
}

// ReturnToBatchReq 是退货回原批次或兜底新建退货批的请求。
type ReturnToBatchReq struct {
	ProjectID    string
	WarehouseID  string
	StockID      string
	SKUCode      string
	SourceRef    string // 原出库单号或订单号（用于查找原消耗批次）
	RefType      string
	RefID        string
	RefItemID    string
	Quantity     int
	FallbackCost float64
	Remark       string
	OperatorID   string
	OperatorName string
}

// BatchOptionsQuery 是发包抽屉按仓库+SKU 查询可用批次的入参。
type BatchOptionsQuery struct {
	ProjectID   string `form:"projectId"`
	WarehouseID string `form:"warehouseId" binding:"required"`
	SKUCode     string `form:"skuCode" binding:"required"`
	Need        int    `form:"need"`
}

// BatchDrawerQuery 是打开 SKU 批次详情抽屉的入参。
type BatchDrawerQuery struct {
	ProjectID string `form:"project"`
	StockID   string `form:"stockId" binding:"required"`
}

// RepairBatchMismatchReq 是批次对账一键平账表单提交。
type RepairBatchMismatchReq struct {
	ProjectID    string `form:"projectId" json:"projectId"`
	StockID      string `form:"stockId" json:"stockId" binding:"required"`
	Reason       string `form:"reason" json:"reason"`
	OperatorID   string `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// ReverseOutboundReq 是仓库/订单侧发起发货冲销的请求。
type ReverseOutboundReq struct {
	ProjectID     string   `form:"projectId" json:"projectId"`
	OutboundID    string   `form:"outboundId" json:"outboundId" binding:"required"`
	Reason        string   `form:"reason" json:"reason" binding:"required"`
	AttachmentIDs []uint64 `form:"attachmentIds" json:"attachmentIds"`
	OperatorID    string   `form:"-" json:"-"`
	OperatorName  string   `form:"-" json:"-"`
}

// OrderCostAdjustReq 是显式成本调整单请求。
type OrderCostAdjustReq struct {
	ProjectID     string   `form:"projectId" json:"projectId"`
	RefType       string   `form:"refType" json:"refType"` // order | outbound_order
	RefID         string   `form:"refId" json:"refId" binding:"required"`
	SKUCode       string   `form:"skuCode" json:"skuCode"`
	CostDelta     float64  `form:"costDelta" json:"costDelta"`
	Currency      string   `form:"currency" json:"currency"`
	Reason        string   `form:"reason" json:"reason" binding:"required"`
	AttachmentIDs []uint64 `form:"attachmentIds" json:"attachmentIds"`
	OperatorID    string   `form:"-" json:"-"`
	OperatorName  string   `form:"-" json:"-"`
}
