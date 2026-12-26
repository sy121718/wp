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
	IsDefault     bool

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
	OperatorName   string
	AttachmentIDs  []int64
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

// WarehouseTypeOptionResp 是仓库类型下拉项。
type WarehouseTypeOptionResp struct {
	Value string
	Label string
}

// WarehouseRowResp 是仓库行的渲染数据。
type WarehouseRowResp struct {
	CanSetDefault bool
	ID            string
	Code          string
	Name          string
	Type          string
	Status        string
	IsDefault     bool
	Sellable      bool
	Sort          int

	DeductPriority int

	ThirdParty *WarehouseThirdPartyResp
}

// WarehousesPageResp 是仓库管理页的渲染数据。
type WarehousesPageResp struct {
	Title           string
	Projects        []any
	SelectedProject string

	Warehouses     []WarehouseRowResp
	WarehouseTypes []WarehouseTypeOptionResp

	ListQuery string
}

// InventoryPageResp 是库存流水、SKU 明细与原因页共用的渲染数据。
// MovementTotalsResp 是流水筛选结果的合计（按方向分列的件数绝对值 + 条数）。
type MovementTotalsResp struct {
	InQty     int64
	OutQty    int64
	AdjustQty int64
	Count     int64
}

type InventoryPageResp struct {
	Title string `view:"title"`

	Projects        []ProjectOptionResp
	SelectedProject string
	ReturnURL       string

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
	// MovementTotals 是同一筛选条件下的入库 / 出库 / 调整件数合计；nil 表示端口未装配。
	MovementTotals *MovementTotalsResp

	FilterSKU        string
	FilterWarehouse  string
	FilterWarehouses []string
	FilterDirection  string
	FilterReason     string
	FilterReasons    []string
	FilterTimeFrom   string
	FilterTimeTo     string
	HasFilter        bool

	ListQuery string

	Pagination pagination.Page

	WarehouseTypes []WarehouseTypeOptionResp
}

// ComputeHasFilter 判断库存流水列表当前是否启用了筛选条件。
func (r *InventoryPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return r.FilterTimeFrom != "" || r.FilterTimeTo != "" || r.FilterSKU != "" ||
		len(r.FilterWarehouses) > 0 || r.FilterWarehouse != "" || r.FilterDirection != "" ||
		len(r.FilterReasons) > 0 || r.FilterReason != ""
}

// TransferListPageResp 是调拨单页的渲染数据。
type TransferListPageResp struct {
	Title string `view:"title"`

	Projects        []ProjectOptionResp
	SelectedProject string
	Warehouses      []WarehouseRowResp

	Rows           []*TransferRowResp
	FilterStatus   string
	FilterStatuses []string
	Keyword        string
	HasFilter      bool
	StatusOptions  []OptionResp

	ListQuery  string
	Pagination pagination.Page
}

// ComputeHasFilter 判断调拨单列表当前是否启用了筛选条件。
func (r *TransferListPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return len(r.FilterStatuses) > 0 || r.FilterStatus != "" || r.Keyword != ""
}

// StockSKUListPageResp 是仓库商品 SKU 页的渲染数据。
type StockSKUListPageResp struct {
	Title string `view:"title"`

	Projects        []ProjectOptionResp
	SelectedProject string
	Warehouses      []WarehouseRowResp

	Rows             []StockSKURowResp
	FilterWarehouse  string
	FilterWarehouses []string
	FilterKeyword    string
	FilterStatus     string
	FilterProductID  string
	HasFilter        bool
	StatusOptions    []OptionResp

	ListQuery  string
	Pagination pagination.Page
}

// ComputeHasFilter 判断仓库 SKU 列表当前是否启用了筛选条件。
func (r *StockSKUListPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return len(r.FilterWarehouses) > 0 || r.FilterWarehouse != "" ||
		r.FilterKeyword != "" || r.FilterStatus != "" || r.FilterProductID != ""
}

// InventoryAdjustPageResp 是库存调整（盘点 / 报损）独立页的渲染数据。
type InventoryAdjustPageResp struct {
	Title string `view:"title"`

	Projects        []ProjectOptionResp
	SelectedProject string
	Warehouses      []WarehouseRowResp
	VariantOptions  []VariantOptionResp

	AdjustReasons    []ReasonRowResp
	AdjustDirections []OptionResp

	// 抽屉可通过 query 预填方向 / SKU / 仓库（如概览页「入库」「出库」动作）。
	SelectedVariant   string
	SelectedWarehouse string
	SelectedDirection string

	ListQuery string
}

// WarehouseFormPageResp 是仓库新建 / 编辑页的渲染数据。
type WarehouseFormPageResp struct {
	Title string `view:"title"`

	Projects        []ProjectOptionResp
	SelectedProject string

	IsEdit         bool
	Row            WarehouseRowResp
	HasRow         bool
	WarehouseTypes []WarehouseTypeOptionResp

	ListQuery string
}

type ReasonsPageResp struct {
	Projects        []any
	SelectedProject string
	Reasons         []*ReasonResp
	ListQuery       string
}

type ReasonFormPageResp struct {
	SelectedProject string
	Row             *ReasonResp
	Directions      []OptionResp
	ListQuery       string
}

// StockSKUFormPageResp 是仓库 SKU 新建 / 编辑页的渲染数据。
type StockSKUFormPageResp struct {
	Title string `view:"title"`

	Projects        []ProjectOptionResp
	SelectedProject string
	Warehouses      []WarehouseRowResp

	IsEdit bool
	Row    StockSKURowResp
	HasRow bool

	StatusOptions []OptionResp

	ListQuery string
}

// TransferDetailPageResp 是调拨单详情页的渲染数据（只读事实 + 状态）。
type TransferDetailPageResp struct {
	Title string `view:"title"`

	Projects        []ProjectOptionResp
	SelectedProject string

	Transfer    *TransferResp
	HasTransfer bool

	RequestAttachments []*TransferAttachmentResp
	ShipAttachments    []*TransferAttachmentResp
	ReceiveAttachments []*TransferAttachmentResp

	ListQuery string
}

// TransferCreatePageResp 是调拨单创建页的渲染数据。
type TransferCreatePageResp struct {
	Title string `view:"title"`

	Projects        []ProjectOptionResp
	SelectedProject string
	Warehouses      []WarehouseRowResp

	ListQuery string
}

// TransferActionPageResp 是调拨单审批 / 驳回 / 出货 / 签收动作页的渲染数据。
type TransferActionPageResp struct {
	Title string `view:"title"`

	Projects        []ProjectOptionResp
	SelectedProject string
	Warehouses      []WarehouseRowResp

	Action string

	Transfer    *TransferResp
	HasTransfer bool

	ListQuery string
}

// StockAlertRow 是库存预警的一行（实时计算）。
type StockAlertRow struct {
	SKUCode      string  `json:"skuCode"`
	Name         string  `json:"name"`
	Level        string  `json:"level"`
	Available    int     `json:"available"`
	OnHand       int     `json:"onHand"`
	Reserved     int     `json:"reserved"`
	InTransit    int     `json:"inTransit"`
	DailyAvg     float64 `json:"dailyAvg"`
	DOS          float64 `json:"dos"`
	ReorderPoint float64 `json:"reorderPoint"`
	SuggestQty   float64 `json:"suggestQty"`
	// TriggerBasis 是触发依据：fixed（SKU 固定阈值）/ dynamic（动态补货点）/ fallback（无历史兜底）。
	TriggerBasis string `json:"triggerBasis"`
}
