package inventorydto

// InventorySettingsForm 将工程范围与设置字段一起提交。
type InventorySettingsForm struct {
	ProjectID string `form:"projectId,trim"`
	InventorySettingsReq
}

type InventorySettingsReq struct {
	AlertEnabled           bool `json:"alert_enabled" form:"alertEnabled,checkbox=1"`
	DefaultLeadDays        int  `json:"default_lead_days" form:"defaultLeadDays,digits=7"`
	DefaultSafetyDays      int  `json:"default_safety_days" form:"defaultSafetyDays,digits=7"`
	ReplenishCycleDays     int  `json:"replenish_cycle_days" form:"replenishCycleDays,digits=30"`
	OverstockDays          int  `json:"overstock_days" form:"overstockDays,digits=60"`
	StatWindowDays         int  `json:"stat_window_days" form:"statWindowDays,digits=30"`
	MinHistoryDays         int  `json:"min_history_days" form:"minHistoryDays,digits=7"`
	InTransitIncluded      bool `json:"in_transit_included" form:"inTransitIncluded,checkbox=1"`
	FallbackThreshold      int  `json:"fallback_threshold" form:"fallbackThreshold,digits=0"`
	RequireShipVoucher     bool `json:"require_ship_voucher" form:"requireShipVoucher,checkbox=1"`
	RequireTransferVoucher bool `json:"require_transfer_voucher" form:"requireTransferVoucher,checkbox=1"`
	RequireReturnVoucher   bool `json:"require_return_voucher" form:"requireReturnVoucher,checkbox=1"`
	RequireRevalVoucher    bool `json:"require_reval_voucher" form:"requireRevalVoucher,checkbox=1"`
}
