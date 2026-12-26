package purchasedto

type PurchaseSourceSummary struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

type PurchaseOrderSummary struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	SourceName  string `json:"sourceName"`
	WarehouseID string `json:"warehouseId"`
	Quantity    int    `json:"quantity"`
	Received    int    `json:"received"`
	Outstanding int    `json:"outstanding"`
	DraftRemark string `json:"draftRemark"`
	Status      string `json:"status"`
}
