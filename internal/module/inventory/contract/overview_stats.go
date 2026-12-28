package inventorycontract

import "context"

// WarehouseOverviewStats 是仓库概览的只读统计事实（供 overview 模块消费）。
type WarehouseOverviewStats struct {
	EnabledWarehouses int
	TotalOnHand       int
	TotalAvailable    int
	TotalReserved     int
	InTransit         int
	StockValue        float64
	StockCurrency     string
	PeriodOutQty      int
	OutAlertCount     int
	LowAlertCount     int
	OverAlertCount    int
	OutAlertWidth     float64
	LowAlertWidth     float64
	OverAlertWidth    float64
	LowAlertX         float64
	OverAlertX        float64
	Warehouses        []WarehouseOutStats
	TopSkus           []SKUOutStats

	// TrendGrain / Trend 是出入库趋势（按日 / 周 / 月，桶内取入库与出库件数）。
	TrendGrain string
	Trend      []StockMovePoint
}

// StockMovePoint 是出入库趋势的一个时间桶：入库件数与出库件数。
type StockMovePoint struct {
	Label string
	In    int
	Out   int
}

// WarehouseOutStats 是单仓的出库与库存对比。
type WarehouseOutStats struct {
	WarehouseID    string
	WarehouseName  string
	WarehouseCode  string
	DeductPriority int
	SKUCount       int
	OnHand         int
	Available      int
	Reserved       int
	StockValue     float64
	PeriodOut      int
	OutSharePct    float64
}

// SKUOutStats 是某 SKU 的周期出库统计。
type SKUOutStats struct {
	SKUCode   string
	Name      string
	Warehouse string
	PeriodOut int
	DailyAvg  float64
	Available int
	DOS       float64
	SharePct  float64
}

// OverviewStatsReader 是仓库域对外提供的只读统计口（overview 模块经它取数）。
type OverviewStatsReader interface {
	WarehouseOverview(ctx context.Context, projectID string, from, to string) (*WarehouseOverviewStats, error)
}
