package inventorydto

import "go_wp/pkg/pagination"

type StockVariantUsage struct {
	VariantID string
	SKUCode   string
}

type StockSKURowResp struct {
	BatchSummary  *StockBatchSummary `json:"-"`
	ID            string
	WarehouseID   string
	WarehouseName string
	WarehouseCode string
	IsDefault     bool

	SKUCode     string
	ExternalSKU string
	Barcode     string
	Name        string
	ImageURL    string

	QuantityText      string
	ReservedQuantity  int
	AvailableQuantity int
	TrackQuantity     bool

	CostText    string
	FreightText string

	CurrencyText string

	FXText string

	FXMissing bool

	Status     string
	NextStatus string

	// AlertThreshold 是低库存预警阈值：可售 <= 本值（且本值 > 0）时计入低库存预警。
	AlertThreshold int

	VariantCount int

	Variants []StockVariantUsage

	Remark    string
	UpdatedAt string
}

type StockSKUPageReq struct {
	ListQuery    string   `form:"-" json:"-" listquery:"project,warehouseId[],keyword,status,productId,page,limit"`
	ProjectID    string   `form:"project"`
	ID           string   `form:"id"`
	WarehouseID  string   `form:"-"`
	WarehouseIDs []string `form:"warehouseId"`
	SKU          string   `form:"sku"`
	Keyword      string   `form:"keyword"`

	Status string `form:"status"`
	// ProductID 按商品筛库存 SKU（来自商品概览页的带参跳转）。
	ProductID string `form:"productId"`
	Page      int    `form:"page"`
	Limit     int    `form:"limit"`
}

type StockSKUPageResult struct {
	Pagination pagination.Page `json:"-"`
	Rows       []StockSKURowResp
	Total      int64
	Page       int
	Limit      int
}
