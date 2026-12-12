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
	Over30Width        float64
	Over60Width        float64
	Over90Width        float64
	Over60X            float64
	Over90X            float64
	DueSoon            float64
	Overdue            float64
	FXDiffTotal        float64
	SupplierShares     []SupplierShare
	SKUPriceSpread     []SKUPriceSpread
	// UnpaidBills 是未结（含部分已付）的供应商账单明细，供概览页「未结账单」页签与直达付款。
	UnpaidBills []UnpaidBill
}

// UnpaidBill 是一条未结账单的展示事实：金额、已付、未结、到期与逾期天数。
type UnpaidBill struct {
	ID           string
	BillNo       string
	SourceID     string
	SourceName   string
	OrderID      string
	Currency     string
	Amount       float64
	PaidAmount   float64
	UnpaidAmount float64
	BookedAt     string
	DueAt        string
	OverdueDays  int
	Status       string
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
