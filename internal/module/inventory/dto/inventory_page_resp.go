package inventorydto

import "go_wp/pkg/pagination"

// OptionResp 是页面下拉项：只交值与顺序，标签由模板取词。
type OptionResp struct {
	Value string
	Label string
}

// ProjectOptionResp 是工程下拉项的渲染数据。
type ProjectOptionResp struct {
	ID   string
	Name string
}

// VariantOptionResp 是商品变体下拉项的渲染数据。
type VariantOptionResp struct {
	VariantID string
	ProductID string
	SKUCode   string
	Label     string
}

// StockByWarehouseRowResp 是某 SKU 在各仓库存的渲染行。
type StockByWarehouseRowResp struct {
	WarehouseID   string
	WarehouseName string
	WarehouseCode string

	Present   bool
	VariantID string
	SKUCode   string

	ExternalSKU string

	TrackQuantity bool
	Quantity      int

	ReservedQuantity  int
	AvailableQuantity int

	// 数量展示由模板决定：TrackQuantity 与 Quantity 就是全部事实。
	UpdatedAt string
}

// MovementRowResp 是库存流水行的渲染数据。
type MovementRowResp struct {
	ID      string
	StockID string
	SKUCode string

	StockName     string
	StockImageURL string
	WarehouseName string
	WarehouseCode string
	Direction     string
	Quantity      int

	Delta          int
	QuantityBefore int
	QuantityAfter  int
	ReasonName     string
	ReasonCode     string
	SourceType     string
	SourceRef      string
	Remark         string
	OperatorID     string
	BatchID        string

	UnitCostText string
	CreatedAt    string
}

// ReasonRowResp 是变动原因字典页的行渲染数据。
type ReasonRowResp struct {
	ID        string
	Code      string
	Name      string
	Direction string
	IsBuiltin bool
	Status    string
	Sort      int
}

// ReasonFormResp 是原因表单的渲染数据。
type ReasonFormResp struct {
	SelectedProject string
	Directions      []any
}

// WarehouseTypeOptionResp 是仓库类型下拉项。
type WarehouseTypeOptionResp struct {
	Value string
	Label string
}

// WarehouseRowResp 是仓库行的渲染数据。
type WarehouseRowResp struct {
	ID        string
	Code      string
	Name      string
	Type      string
	Status    string
	IsDefault bool
	Sort      int

	DeductPriority int

	ThirdParty *WarehouseThirdPartyResp
}

// WarehouseFormResp 是仓库表单的渲染数据。
type WarehouseFormResp struct {
	IsEdit          bool
	Row             *WarehouseRowResp
	SelectedProject string
	WarehouseTypes  []WarehouseTypeOptionResp
}

// WarehousesPageResp 是仓库管理页的渲染数据。
type WarehousesPageResp struct {
	Title           string
	Menu            string
	Projects        []any
	SelectedProject string

	Warehouses          []WarehouseRowResp
	WarehouseTypes      []WarehouseTypeOptionResp
	WarehouseCreateForm *WarehouseFormResp

	ListQuery string
}

// InventoryPageResp 是库存管理首页、流水页与原因页共用的渲染数据。
type InventoryPageResp struct {
	Title string `view:"title"`
	Menu  string `view:"menu"`

	Projects        []ProjectOptionResp
	SelectedProject string

	Warehouses      []WarehouseRowResp
	VariantOptions  []VariantOptionResp
	SelectedSKU     string
	SelectedVariant string
	StockRows       []StockByWarehouseRowResp
	Reasons         []ReasonRowResp

	AdjustReasons    []ReasonRowResp
	AdjustDirections []OptionResp
	Directions       []OptionResp
	Movements        []MovementRowResp

	FilterSKU       string
	FilterWarehouse string
	FilterDirection string
	FilterReason    string
	FilterTimeFrom  string
	FilterTimeTo    string

	ListQuery string

	Pagination pagination.Page

	WarehouseTypes      []WarehouseTypeOptionResp
	WarehouseCreateForm *WarehouseFormResp

	ReasonCreateForm *ReasonFormResp
}

// TransferListPageResp 是调拨单页的渲染数据。
type TransferListPageResp struct {
	Title string `view:"title"`
	Menu  string `view:"menu"`

	Projects        []ProjectOptionResp
	SelectedProject string
	Warehouses      []WarehouseRowResp

	Rows          []*TransferRowResp
	FilterStatus  string
	Keyword       string
	StatusOptions []OptionResp

	ListQuery  string
	Pagination pagination.Page
}

// StockSKUListPageResp 是仓库商品 SKU 页的渲染数据。
type StockSKUListPageResp struct {
	Title string `view:"title"`
	Menu  string `view:"menu"`

	Projects        []ProjectOptionResp
	SelectedProject string
	Warehouses      []WarehouseRowResp

	Rows            []StockSKURowResp
	FilterWarehouse string
	FilterKeyword   string
	FilterStatus    string
	StatusOptions   []OptionResp

	ListQuery  string
	Pagination pagination.Page
}
