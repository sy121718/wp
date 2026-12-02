package inventorydto

// InventorySettingsForm 是仓库设置页的表单。
type InventorySettingsForm struct {
	ProjectID              string `form:"projectId"`
	AlertEnabled           string `form:"alertEnabled"`
	DefaultLeadDays        string `form:"defaultLeadDays"`
	DefaultSafetyDays      string `form:"defaultSafetyDays"`
	ReplenishCycleDays     string `form:"replenishCycleDays"`
	OverstockDays          string `form:"overstockDays"`
	RequireShipVoucher     string `form:"requireShipVoucher"`
	RequireTransferVoucher string `form:"requireTransferVoucher"`
	RequireReturnVoucher   string `form:"requireReturnVoucher"`
	RequireRevalVoucher    string `form:"requireRevalVoucher"`
}

// InventorySettingsReq 是解析后的仓库设置事实（由表单转换，避免 dto→service 依赖）。
type InventorySettingsReq struct {
	AlertEnabled           bool
	DefaultLeadDays        int
	DefaultSafetyDays      int
	ReplenishCycleDays     int
	OverstockDays          int
	RequireShipVoucher     bool
	RequireTransferVoucher bool
	RequireReturnVoucher   bool
	RequireRevalVoucher    bool
}

// ToReq 把表单转成设置事实。
func (f *InventorySettingsForm) ToReq() *InventorySettingsReq {
	return &InventorySettingsReq{
		AlertEnabled:           f.AlertEnabled == "1",
		DefaultLeadDays:        atoiOr(f.DefaultLeadDays, 7),
		DefaultSafetyDays:      atoiOr(f.DefaultSafetyDays, 7),
		ReplenishCycleDays:     atoiOr(f.ReplenishCycleDays, 30),
		OverstockDays:          atoiOr(f.OverstockDays, 60),
		RequireShipVoucher:     f.RequireShipVoucher == "1",
		RequireTransferVoucher: f.RequireTransferVoucher == "1",
		RequireReturnVoucher:   f.RequireReturnVoucher == "1",
		RequireRevalVoucher:    f.RequireRevalVoucher == "1",
	}
}

func atoiOr(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	n := 0
	for _, r := range raw {
		if r < '0' || r > '9' {
			return fallback
		}
		n = n*10 + int(r-'0')
	}
	return n
}
