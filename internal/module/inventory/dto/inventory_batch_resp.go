package inventorydto

import "time"

// BatchAllocationFact 是单条批次扣减/追溯结果快照。
type BatchAllocationFact struct {
	BatchID       string  `json:"batchId"`
	BatchNo       string  `json:"batchNo"`
	Quantity      int     `json:"quantity"`
	UnitCost      float64 `json:"unitCost"`
	BaseUnitCost  float64 `json:"baseUnitCost"`
	TotalBaseCost float64 `json:"totalBaseCost"`
}

// DeductBatchResult 是批次扣减后的汇总成本与各批明细。
type DeductBatchResult struct {
	TotalQuantity   int                   `json:"totalQuantity"`
	TotalBaseCost   float64               `json:"totalBaseCost"`
	AvgBaseUnitCost float64               `json:"avgBaseUnitCost"`
	Allocations     []BatchAllocationFact `json:"allocations"`
}

// BatchOptionsResp 是发包抽屉可用批次与按需求量计算的 FIFO 预分配事实。
type BatchOptionsResp struct {
	Batches        []InventoryBatchItemResp `json:"batches"`
	TotalAvailable int                      `json:"totalAvailable"`
	Picks          []BatchAllocationPick    `json:"picks"`
	Shortfall      int                      `json:"shortfall"`
	HasEnough      bool                     `json:"hasEnough"`
}

// InventoryBatchItemResp 是单条批次记录视图。
type InventoryBatchItemResp struct {
	ID                string    `json:"id"`
	WarehouseID       string    `json:"warehouseId"`
	WarehouseName     string    `json:"warehouseName"`
	StockID           string    `json:"stockId"`
	SKUCode           string    `json:"skuCode"`
	BatchNo           string    `json:"batchNo"`
	SourceType        string    `json:"sourceType"`
	SourceRef         string    `json:"sourceRef"`
	ReceivedAt        time.Time `json:"receivedAt"`
	InitialQuantity   int       `json:"initialQuantity"`
	RemainingQuantity int       `json:"remainingQuantity"`
	Currency          string    `json:"currency"`
	UnitCost          float64   `json:"unitCost"`
	UnitFreight       float64   `json:"unitFreight"`
	BaseUnitCost      float64   `json:"baseUnitCost"`
	Status            string    `json:"status"`
	Remark            string    `json:"remark"`
}

// StockBatchSummary 是 SKU 管理列表批次列的摘要事实。
type StockBatchSummary struct {
	StockID             string                   `json:"stockId"`
	ActiveBatchCount    int                      `json:"activeBatchCount"`
	TotalBatchRemaining int                      `json:"totalBatchRemaining"`
	LatestBatchNo       string                   `json:"latestBatchNo"`
	LatestReceivedAt    *time.Time               `json:"latestReceivedAt,omitempty"`
	EarliestBatchNo     string                   `json:"earliestBatchNo"`
	EarliestReceivedAt  *time.Time               `json:"earliestReceivedAt,omitempty"`
	TopBatches          []InventoryBatchItemResp `json:"topBatches,omitempty"`
}

// BatchAllocationItemResp 是批次追溯流水的展示行。
type BatchAllocationItemResp struct {
	ID            string    `json:"id"`
	BatchID       string    `json:"batchId"`
	BatchNo       string    `json:"batchNo"`
	WarehouseID   string    `json:"warehouseId"`
	WarehouseName string    `json:"warehouseName"`
	SKUCode       string    `json:"skuCode"`
	ActionType    string    `json:"actionType"`
	RefType       string    `json:"refType"`
	RefID         string    `json:"refId"`
	RefItemID     string    `json:"refItemId"`
	Quantity      int       `json:"quantity"`
	UnitCost      float64   `json:"unitCost"`
	BaseUnitCost  float64   `json:"baseUnitCost"`
	TotalBaseCost float64   `json:"totalBaseCost"`
	Remark        string    `json:"remark"`
	OperatorName  string    `json:"operatorName"`
	CreateTime    time.Time `json:"createTime"`
}

// BatchDrawerResp 是 SKU 批次详情抽屉的渲染数据。
type BatchDrawerResp struct {
	SelectedProject     string
	Stock               *StockResp
	Batches             []InventoryBatchItemResp
	Allocations         []BatchAllocationItemResp
	TotalBatchRemaining int
	HasMismatch         bool
	Diff                int
}

// BatchReconcilePageResp 是批次对账巡检页的渲染数据。
type BatchReconcilePageResp struct {
	Title           string `view:"title"`
	Projects        []ProjectOptionResp
	SelectedProject string
	Mismatches      []BatchReconcileMismatchResp
	TotalMismatches int
}

// BatchReconcileMismatchResp 是单条批次余量 vs 仓库总在库差异巡检项。
type BatchReconcileMismatchResp struct {
	StockID        string  `json:"stockId"`
	WarehouseID    string  `json:"warehouseId"`
	WarehouseName  string  `json:"warehouseName"`
	SKUCode        string  `json:"skuCode"`
	StockQuantity  int     `json:"stockQuantity"`
	BatchRemaining int     `json:"batchRemaining"`
	Diff           int     `json:"diff"` // StockQuantity - BatchRemaining
	StockUnitCost  float64 `json:"stockUnitCost"`
}

// CostAdjustmentItemResp 是显式成本调整 / 发货冲销 / 对账修复单展示行。
type CostAdjustmentItemResp struct {
	ID            string    `json:"id"`
	AdjustmentNo  string    `json:"adjustmentNo"`
	AdjustType    string    `json:"adjustType"`
	RefType       string    `json:"refType"`
	RefID         string    `json:"refId"`
	WarehouseID   string    `json:"warehouseId"`
	SKUCode       string    `json:"skuCode"`
	BatchID       string    `json:"batchId"`
	QuantityDelta int       `json:"quantityDelta"`
	CostDelta     float64   `json:"costDelta"`
	Currency      string    `json:"currency"`
	Reason        string    `json:"reason"`
	OperatorName  string    `json:"operatorName"`
	CreateTime    time.Time `json:"createTime"`
}
