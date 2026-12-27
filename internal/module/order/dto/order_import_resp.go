package orderdto

import projectcontract "go_wp/internal/module/project/contract"

const (
	// OrderImportMatchExact 表示按 SKU 精确命中（100%）。
	OrderImportMatchExact = "exact"
	// OrderImportMatchFuzzy 表示按商品名+规格相似度 ≥80% 且唯一最高分自动命中。
	OrderImportMatchFuzzy = "fuzzy"
	// OrderImportMatchManual 表示低于 80% 或多个候选同分，需人工确认。
	OrderImportMatchManual = "manual"
)

// OrderImportFormResp 是第一步上传抽屉的渲染数据。
type OrderImportFormResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	OrderMode       string
	MaxFileSizeMB   int
}

// OrderImportVariantOption 是当前工程可匹配的启用商品变体摘要。
type OrderImportVariantOption struct {
	VariantID    string
	ProductID    string
	SKU          string
	ProductName  string
	VariantLabel string
	PriceCents   int64
	PriceText    string
}

// OrderImportCandidate 是某明细行的候选变体及匹配分（0-100）。
type OrderImportCandidate struct {
	VariantID    string
	SKU          string
	ProductName  string
	VariantLabel string
	PriceCents   int64
	PriceText    string
	Score        int
}

// OrderImportPreviewItem 是解析并智能匹配后的单行商品明细。
type OrderImportPreviewItem struct {
	RowIndex            int
	RawSKU              string
	RawProductName      string
	RawVariantLabel     string
	Quantity            int
	RawUnitPrice        string
	UnitPriceCents      int64
	UnitPriceText       string
	PriceSource         string // "sheet" / "variant" / ""
	PriceInvalid        bool
	MatchStatus         string // exact / fuzzy / manual
	MatchReason         string // "" / "tied" / "low_confidence" / "unmatched"
	Confidence          int
	MatchedVariantID    string
	MatchedSKU          string
	MatchedName         string
	MatchedVariantLabel string
	Candidates          []OrderImportCandidate
}

// OrderImportPreviewOrder 是按工作表（或分组）解析出的一张待确认订单。
type OrderImportPreviewOrder struct {
	SheetName     string
	CustomerName  string
	CustomerEmail string
	CustomerPhone string
	ShipCountry   string
	ShipProvince  string
	ShipCity      string
	ShipDistrict  string
	ShipAddress   string
	ShipZip       string
	Currency      string
	ShippingFee   string
	Remark        string
	NeedsContact  bool
	Items         []OrderImportPreviewItem
}

// OrderImportCreatedItem 是整批建单成功后单张订单的结果摘要。
type OrderImportCreatedItem struct {
	ID           uint64 `json:"id"`
	OrderNo      string `json:"orderNo"`
	SheetName    string `json:"sheetName"`
	CustomerName string `json:"customerName"`
	Total        int64  `json:"total"`
	Currency     string `json:"currency"`
	ItemCount    int    `json:"itemCount"`
}

// OrderImportPreviewResp 是导入预览与提交结果片段共用的视图数据。
type OrderImportPreviewResp struct {
	ProjectID         string
	OrderMode         string
	FileName          string
	Committed         bool
	Orders            []OrderImportPreviewOrder
	AllVariants       []OrderImportVariantOption
	TotalOrders       int
	TotalItems        int
	AutoMatchedCount  int
	NeedsConfirmCount int
	CreatedCount      int
	CreatedOrders     []OrderImportCreatedItem
}
