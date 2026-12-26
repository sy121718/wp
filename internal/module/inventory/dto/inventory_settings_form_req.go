package inventorydto

// InventorySettingsForm 将工程范围与设置字段一起提交。
type InventorySettingsForm struct {
	ProjectID string `form:"projectId,trim"`
	InventorySettingsReq
}

type InventorySettingsReq struct {
	AlertEnabled           bool `form:"alertEnabled,checkbox=1"`
	DefaultLeadDays        int  `form:"defaultLeadDays,digits=7"`
	DefaultSafetyDays      int  `form:"defaultSafetyDays,digits=7"`
	ReplenishCycleDays     int  `form:"replenishCycleDays,digits=30"`
	OverstockDays          int  `form:"overstockDays,digits=60"`
	StatWindowDays         int  `form:"statWindowDays,digits=30"`
	MinHistoryDays         int  `form:"minHistoryDays,digits=7"`
	InTransitIncluded      bool `form:"inTransitIncluded,checkbox=1"`
	FallbackThreshold      int  `form:"fallbackThreshold,digits=0"`
	RequireShipVoucher     bool `form:"requireShipVoucher,checkbox=1"`
	RequireTransferVoucher bool `form:"requireTransferVoucher,checkbox=1"`
	RequireReturnVoucher   bool `form:"requireReturnVoucher,checkbox=1"`
	RequireRevalVoucher    bool `form:"requireRevalVoucher,checkbox=1"`
}
