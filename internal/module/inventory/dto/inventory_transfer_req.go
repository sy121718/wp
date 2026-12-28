package inventorydto

type TransferLineReq struct {
	StockID  string `form:"stockId" json:"stockId" binding:"required"`
	Quantity int    `form:"quantity" json:"quantity"`
}

type CreateTransferReq struct {
	ProjectID       string `form:"projectId" json:"projectId"`
	FromWarehouseID string `form:"fromWarehouseId" json:"fromWarehouseId" binding:"required"`
	// ToWarehouseID 可留空：留空 = 目标仓签收时再定。
	ToWarehouseID string            `form:"toWarehouseId" json:"toWarehouseId"`
	Remark        string            `form:"remark" json:"remark"`
	OperatorID    int64             `form:"-" json:"-"`
	OperatorName  string            `form:"-" json:"-"`
	RequestID     string            `form:"requestId" json:"requestId"`
	Lines         []TransferLineReq `form:"lines" json:"lines" binding:"required"`

	AttachmentIDs []int64 `form:"attachmentIds" json:"attachmentIds"`
}

type TransferShipReq struct {
	ProjectID        string  `form:"projectId" json:"projectId"`
	ID               string  `form:"id" json:"id" binding:"required"`
	ShippingCurrency string  `form:"shippingCurrency" json:"shippingCurrency"`
	ShippingCost     string  `form:"shippingCost" json:"shippingCost"`
	Remark           string  `form:"remark" json:"remark"`
	OperatorID       int64   `form:"-" json:"-"`
	OperatorName     string  `form:"-" json:"-"`
	AttachmentIDs    []int64 `form:"attachmentIds" json:"attachmentIds"`
}

type TransferReceiveReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	ID        string `form:"id" json:"id" binding:"required"`
	// ToWarehouseID 是签收落仓：发起时没定目标仓就必须在这里给出。
	ToWarehouseID string  `form:"toWarehouseId" json:"toWarehouseId"`
	Remark        string  `form:"remark" json:"remark"`
	OperatorID    int64   `form:"-" json:"-"`
	OperatorName  string  `form:"-" json:"-"`
	AttachmentIDs []int64 `form:"attachmentIds" json:"attachmentIds"`

	// 逐行实收数量与差异原因（与 itemIds 并行；留空时默认全部按应发数量全额签收）。
	ItemIDs            []int64  `form:"itemIds" json:"itemIds"`
	ReceivedQuantities []string `form:"receivedQuantities" json:"receivedQuantities"`
	DiscrepancyReasons []string `form:"discrepancyReasons" json:"discrepancyReasons"`
}

type TransferReturnReq struct {
	ProjectID    string `form:"projectId" json:"projectId"`
	ID           string `form:"id" json:"id" binding:"required"`
	Reason       string `form:"reason" json:"reason" binding:"required"`
	OperatorID   int64  `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

type TransferApproveReq struct {
	ProjectID     string `form:"projectId" json:"projectId"`
	ID            string `form:"id" json:"id" binding:"required"`
	ToWarehouseID string `form:"toWarehouseId" json:"toWarehouseId"`
	Remark        string `form:"remark" json:"remark"`

	OperatorID   int64  `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

type TransferRejectReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	ID        string `form:"id" json:"id" binding:"required"`
	Reason    string `form:"reason" json:"reason" binding:"required"`

	OperatorID   int64  `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

type TransferCancelReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	ID        string `form:"id" json:"id" binding:"required"`
	Remark    string `form:"remark" json:"remark"`
}

type TransferBulkReq struct {
	ProjectID    string   `form:"projectId" json:"projectId"`
	IDs          []string `form:"ids" json:"ids"`
	OperatorID   int64    `form:"-" json:"-"`
	OperatorName string   `form:"-" json:"-"`
}

type TransferStockOptionReq struct {
	ProjectID   string `form:"projectId" json:"projectId"`
	WarehouseID string `form:"warehouseId" json:"warehouseId" binding:"required"`
	Keyword     string `form:"keyword" json:"keyword"`

	Limit int `form:"limit" json:"limit"`
}

type ListTransferReq struct {
	ListQuery string   `form:"-" json:"-" listquery:"projectId,status[],keyword,page,size"`
	ProjectID string   `form:"projectId" json:"projectId"`
	Status    string   `form:"-" json:"status"`
	Statuses  []string `form:"status" json:"statuses"`
	Keyword   string   `form:"keyword" json:"keyword"`
	Page      int      `form:"page" json:"page"`
	Size      int      `form:"size" json:"size"`
}

type GetTransferReq struct {
	ListQuery string `form:"-" json:"-" listquery:"projectId,status[],keyword,page,size"`
	ProjectID string `form:"projectId" json:"projectId"`
	ID        string `form:"id" json:"id" binding:"required"`
}
