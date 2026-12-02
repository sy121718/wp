package purchasecontract

import "context"

// PurchaseOverviewStats 是采购概览的只读统计事实（供 overview 模块消费）。
type PurchaseOverviewStats struct {
	PeriodPurchaseBase float64
	PayableTotal       float64
	PayableNotDue      float64
	PayableOver30      float64
	PayableOver60      float64
	PayableOver90      float64
	DueSoon            float64
	Overdue            float64
	FXDiffTotal        float64
	SupplierShares     []SupplierShare
	SKUPriceSpread     []SKUPriceSpread
}

// SupplierShare 是供应商采购占比。
type SupplierShare struct {
	SupplierName string
	Amount       float64
	SharePct     float64
}

// SKUPriceSpread 是同 SKU 近期采购价波动。
type SKUPriceSpread struct {
	SKUCode   string
	MinPrice  float64
	MaxPrice  float64
	LastPrice float64
}

// OverviewStatsReader 是采购域对外提供的只读统计口。
type OverviewStatsReader interface {
	PurchaseOverview(ctx context.Context, projectID, from, to string) (*PurchaseOverviewStats, error)
}
