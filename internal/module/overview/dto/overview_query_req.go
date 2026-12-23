package overviewdto

import (
	inventorycontract "go_wp/internal/module/inventory/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
)

// OverviewQuery 是概览页的查询参数。
type OverviewQuery struct {
	Project string `form:"project"`
	From    string `form:"from"`
	To      string `form:"to"`
}

// WarehouseOverviewPageResp 是仓库概览页的渲染数据。
type WarehouseOverviewPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	From            string
	To              string
	Stats           *inventorycontract.WarehouseOverviewStats
}

// PurchaseOverviewPageResp 是采购概览页的渲染数据。
type PurchaseOverviewPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	From            string
	To              string
	Stats           *purchasecontract.PurchaseOverviewStats
}

// PurchaseOverviewBillsResp 是采购概览「未结与逾期账单」懒加载片段的数据。
type PurchaseOverviewBillsResp struct {
	SelectedProject string
	UnpaidBills     []purchasecontract.UnpaidBill
}
