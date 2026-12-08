package productdto

type WarehouseOptionResp struct {
	ID        string
	Code      string
	Name      string
	IsDefault bool
}

type WarehouseSKUItemResp struct {
	SKUCode string

	ExternalSKU string

	StockID string

	Name     string
	ImageURL string

	Quantity      int
	TrackQuantity bool
}

type WarehouseSKUGroupResp struct {
	WarehouseID string

	WarehouseCode string
	WarehouseName string
	IsDefault     bool
	Items         []WarehouseSKUItemResp
}

type EntityTemplateOptionResp struct {
	ID   string
	Name string
}

// EditPageFacts 是商品编辑页所需的全部业务事实（聚合取数在 service 完成，控制器只出口）。
type EditPageResp struct {
	Product             *ProductResp
	Categories          []*CategoryResp
	Brands              []*BrandResp
	Tags                []*TagResp
	Attributes          []*AttributeResp
	WarehouseOptions    []WarehouseOptionResp
	WarehouseSKUOptions []WarehouseSKUGroupResp
	TplPanel            any
	BundleItems         []*BundleItemResp
	BundleCandidates    []*BundleCandidateResp
	SKUCatalog          []*SKUCatalogEntryResp
	BundleRows          []*BundleRowResp
}

// BundleRowResp 是套装编辑表的一行：候选商品 + 当前是否已选及其数量。
type BundleRowResp struct {
	ProductID  string
	Name       string
	Selected   bool
	MinQty     int
	DefaultQty int
	MaxQty     int
	HasMaxQty  bool
}

// SKUCatalogEntryResp 是合成变量可选的 SKU 目录项。
type SKUCatalogEntryResp struct {
	SKUCode   string
	Name      string
	SpecValue string
	Available int
}

// ProductStatusTabResp 是商品列表状态 Tab 的事实：状态值、计数与切换链接都来自服务端同一份筛选。
// 标签文案归模板（按 Value 取词），dto 不带 LabelKey/LabelFallback 这类展示形状。
type ProductStatusTabResp struct {
	Value  string `json:"value"`
	Count  int64  `json:"count"`
	Query  string `json:"query"`
	Active bool   `json:"active"`
}
