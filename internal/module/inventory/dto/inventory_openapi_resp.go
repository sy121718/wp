package inventorydto

type StockSummary struct {
	ID            string `json:"id"`
	WarehouseID   string `json:"warehouseId"`
	WarehouseCode string `json:"warehouseCode"`
	SKUCode       string `json:"skuCode"`
	Name          string `json:"name"`
	Status        string `json:"status"`
	TrackQuantity bool   `json:"trackQuantity"`
	Quantity      int    `json:"quantity"`
	Reserved      int    `json:"reserved"`
	Available     int    `json:"available"`
}
