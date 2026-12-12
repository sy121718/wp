package orderdto

import (
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"time"

	projectcontract "go_wp/internal/module/project/contract"
)

// SettlementPeriod 是一个已完结统计周期及独立记账金额。
type SettlementPeriod struct {
	Bucket       time.Time
	Orders       int64
	Revenue      int64
	OutboundCost int64
	ShippingCost int64
	Fees         int64
	TotalCost    int64
	Profit       int64
	Adjustments  int64
	NetProfit    int64
	AOV          int64
	Margin       float64
	CostReturn   float64
}

// SettlementSummary 是概览和已完结工作台的共享财务事实。
type SettlementSummary struct {
	From, To, Grain, Currency string
	Total                     SettlementPeriod
	Periods                   []SettlementPeriod
	PeriodBars                []utils.BarChartPoint
}

// SettlementOrder 是已完结列表的一行。
type SettlementOrder struct {
	WorkbenchOrder
	CompletedAt  time.Time
	Revenue      int64
	OutboundCost int64
	ShippingCost int64
	Profit       int64
	Margin       float64
}

// CompletedWorkbenchView 是已完结工作台的结算、商品与订单事实。
type CompletedWorkbenchView struct {
	Pagination      pagination.Page
	CanAftersale    bool
	CanCorrect      bool
	SelectedProject string
	Projects        []projectcontract.ProjectResp
	Settlement      *SettlementSummary
	Orders          []SettlementOrder
	Products        []*OverviewProductStats
	Total           int64
	Page, Limit     int
}
