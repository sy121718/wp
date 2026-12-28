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

// EditPageResp 包含商品编辑页首屏事实。
type EditPageResp struct {
	// ActiveSKUCodes 为本商品启用变体引用的 SKU 核对结果，nil 表示未查证。
	ActiveSKUCodes map[string]bool
	Product        *ProductResp
	Categories     []*CategoryResp
	Brands         []*BrandResp
	Tags           []*TagResp
	Attributes     []*AttributeResp
	BundleItems    []*BundleItemResp
	BundleRows     []*BundleRowResp

	// BundleLayout 是套装配置表单的展示样式初值：商品自身已存的 layout 优先，
	// 否则取工程设置里的「套装默认样式」，两者都没有时由界面回退 list。
	BundlePricing      string
	BundleDiscount     int
	BundleMinimum      int
	BundleMaximum      int
	BundleShowThumb    bool
	BundleShowQuantity bool
	BundleLayout       string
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

type VariantFormResult struct {
	ProjectID, ProductID string
	Variant              *VariantResp
	SKUCatalog           []*SKUCatalogEntryResp
	// 当前绑定可能不在前 500 个活跃 SKU 中，保留原始编码，不虚构可售数。
	BoundOutsideCatalog string
}
