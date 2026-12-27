package ordercontract

import (
	"context"

	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// CustomerChurnDetailsReq 描述流失客户分页明细查询条件。
type CustomerChurnDetailsReq struct {
	ProjectID       string
	From            string
	To              string
	ChurnTier       string
	MinInactiveDays int
	Page            int
	Limit           int
}

// CustomerChurnDetailItem 描述单条流失客户的交易事实（不含界面文案）。
type CustomerChurnDetailItem struct {
	UserID            uint64
	LastOrderID       uint64
	LastOrderNo       string
	LastOrderAt       utils.JSONTime
	DaysSinceLast     int64
	ChurnTier         string
	HistoryOrderCount int64
	HistoryAmount     int64
	Currency          string
	CustomerName      string
	CustomerEmail     string
	CustomerPhone     string
}

// CustomerChurnDetailsResp 是流失客户分页明细与各流失档位计数的结果。
type CustomerChurnDetailsResp struct {
	ProjectID       string
	From            string
	To              string
	ObservationDate string
	ChurnTier       string
	Currency        string
	Total           int64
	Page            int
	Limit           int
	Pagination      pagination.Page
	TierCounts      map[string]int64
	Rows            []*CustomerChurnDetailItem
}

// FailedOrCancelledOrdersReq 描述下单失败/取消订单分页与汇总查询条件。
type FailedOrCancelledOrdersReq struct {
	ProjectID string
	Status    string // "" / "all" / "failed" / "cancelled"
	From      string
	To        string
	Keyword   string
	Page      int
	Limit     int
}

// FailedOrCancelledOrderItem 描述单条下单失败或已取消订单的事实。
type FailedOrCancelledOrderItem struct {
	OrderID       uint64
	OrderNo       string
	UserID        *uint64
	CustomerName  string
	CustomerEmail string
	CustomerPhone string
	Status        string
	CancelReason  string
	Total         int64
	Currency      string
	CreatedAt     utils.JSONTime
}

// FailedOrCancelledOrdersResp 是下单失败/取消订单分页结果与状态汇总计数。
type FailedOrCancelledOrdersResp struct {
	ProjectID      string
	From           string
	To             string
	Status         string
	FailedCount    int64
	CancelledCount int64
	AllCount       int64
	Total          int64
	Page           int
	Limit          int
	Pagination     pagination.Page
	Rows           []*FailedOrCancelledOrderItem
}

// CustomerFailedOrdersReq 描述单个客户的最近失败/取消订单查询条件。
type CustomerFailedOrdersReq struct {
	ProjectID string
	UserID    uint64
	Limit     int
}

// CustomerFailedOrdersResp 是单个客户的最近失败/取消订单结果。
type CustomerFailedOrdersResp struct {
	Total int64
	Rows  []*FailedOrCancelledOrderItem
}

// CustomerChurnMonitorReader 暴露流失客户明细与下单失败/取消监控的只读读口。
type CustomerChurnMonitorReader interface {
	CustomerChurnDetails(ctx context.Context, req *CustomerChurnDetailsReq) (*CustomerChurnDetailsResp, error)
	ListFailedOrCancelledOrders(ctx context.Context, req *FailedOrCancelledOrdersReq) (*FailedOrCancelledOrdersResp, error)
	ListCustomerFailedOrCancelledOrders(ctx context.Context, req *CustomerFailedOrdersReq) (*CustomerFailedOrdersResp, error)
}
