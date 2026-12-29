package inventorycontract

import "context"

// SKULine 是「SKU 编码 × 数量」——仓库域对外的唯一业务口径。
// 仓库域不 import 商品/订单/采购，只认 SKU 编码。
type SKULine struct {
	SKUCode  string `json:"skuCode"`
	Quantity int    `json:"quantity"`
}

// Ref 是不透明引用号：由调用方生成、仓库域原样回存与回读，不做语义解析。
type Ref struct {
	ProjectID string
	RefID     string
}

// SKUAvailability 是某 SKU 的可售聚合事实（仅计启用且参与销售的仓）。
type SKUAvailability struct {
	SKUCode   string
	Known     bool // false 表示没有完整的有限数量事实，不能把 Available 当成已跟踪的零。
	Available int
	Reserved  int
	OnHand    int
	// ByWarehouse 是分仓明细（仅供展示与人工决策，不代替预占优先级）。
	ByWarehouse []SKUWarehouseAvailability
}

type SKUWarehouseAvailability struct {
	WarehouseID   string
	WarehouseCode string
	WarehouseName string
	Available     int
	Reserved      int
	OnHand        int
}

// ReserveResult 是一次预占的结果行（按跨仓优先级分配到各仓后的实际分布）。
type ReserveResult struct {
	SKUCode     string
	WarehouseID string
	Quantity    int
	StockID     string
}

// SKUStockContract 供订单查询各 SKU 的可售库存。
type SKUStockContract interface {
	// AvailableBySKU 返回各 SKU 的可售聚合与分仓明细。
	AvailableBySKU(ctx context.Context, projectID string, skuCodes []string) ([]*SKUAvailability, error)
}
