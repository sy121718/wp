package inventorydto

import projectcontract "go_wp/internal/module/project/contract"

// SKUCatalogPageResp 是 SKU 目录页的渲染数据。
type SKUCatalogPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Result          *SKUPageResp
	Keyword         string
}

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

// SKUCatalogEditPageResp 是 SKU 主档编辑抽屉的渲染数据。
type SKUCatalogEditPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Row             *SKUResp
}

// InventoryAlertsPageResp 是三类库存预警分组的渲染数据。
type InventoryAlertsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	OutOfStock      []*StockAlertRow
	Low             []*StockAlertRow
	Over            []*StockAlertRow
}

// InventorySettingsPageResp 是仓库设置页的渲染数据。
type InventorySettingsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Settings        *InventorySettingsReq
	Preview         *SettingsPreview
}
