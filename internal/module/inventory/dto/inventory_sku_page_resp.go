package inventorydto

import projectcontract "go_wp/internal/module/project/contract"

// ProjectScopedPageResp 是仅需工程选择器的抽屉渲染数据。
type ProjectScopedPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
}

// CostRevalFormResp 是成本重估抽屉的渲染数据。
type CostRevalFormResp struct {
	SelectedProject string
	WarehouseID     string
	SKUCode         string
}

// InventoryAlertsPageResp 是三类库存预警分组的渲染数据。
type InventoryAlertsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	OutOfStock      []*StockAlertRow
	Low             []*StockAlertRow
	Over            []*StockAlertRow

	// 三档预警的数量、是否有预警与占比条几何（宽度 / 起点），供页首汇总卡与堆叠条使用。
	OutCount, LowCount, OverCount int
	HasAlerts                     bool
	OutWidth, LowWidth, OverWidth float64
	LowX, OverX                   float64
}

// InventorySettingsPageResp 是仓库设置页的渲染数据。
type InventorySettingsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Settings        *InventorySettingsReq
	Preview         *SettingsPreview
}
