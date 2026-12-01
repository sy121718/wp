package inventorydto

type StockVariantUsage struct {
	VariantID string
	SKUCode   string
}

type StockSKURowResp struct {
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

	Status string

	// AlertThreshold 是低库存预警阈值：可售 <= 本值（且本值 > 0）时计入低库存预警。
	AlertThreshold int

	VariantCount int

	Variants []StockVariantUsage

	Remark    string
	UpdatedAt string
}

type StockSKUPageReq struct {
	ProjectID   string `form:"project"`
	ID          string `form:"id"`
	WarehouseID string `form:"warehouseId"`
	SKU         string `form:"sku"`
	Keyword     string `form:"keyword"`

	Status string `form:"status"`
	Page   int    `form:"page"`
	Limit  int    `form:"limit"`
}

type StockSKUPageResult struct {
	Rows  []StockSKURowResp
	Total int64
	Page  int
	Limit int
}
