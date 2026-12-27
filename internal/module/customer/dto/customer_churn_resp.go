package customerdto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// CustomerChurnRow 是「流失客户明细」视角的一行数据。
type CustomerChurnRow struct {
	UserID            uint64
	DisplayName       string
	Email             string
	Phone             string
	LastOrderID       uint64
	LastOrderNo       string
	LastOrderAt       utils.JSONTime
	DaysSinceLast     int64
	ChurnTier         string
	HistoryOrderCount int64
	HistoryAmount     int64
	Currency          string
}

// CustomerFailedOrderRow 是「下单失败 / 取消监控」及客户详情页共用的一条异常订单事实。
type CustomerFailedOrderRow struct {
	OrderID       uint64
	OrderNo       string
	UserID        uint64
	HasCustomer   bool
	CustomerName  string
	CustomerEmail string
	CustomerPhone string
	Status        string
	CancelReason  string
	Total         int64
	Currency      string
	CreatedAt     utils.JSONTime
}

// CustomerAbandonedCartRow 是「弃购与挽回追踪」及客户详情页共用的一条弃购快照事实。
type CustomerAbandonedCartRow struct {
	SnapshotID           string
	VisitorKey           string
	Email                string
	UserID               uint64
	CustomerName         string
	IsRegistered         bool
	LastOrderID          uint64
	HasOrder             bool
	LineCount            int
	ItemCount            int
	Total                int64
	Currency             string
	Status               string
	LastActiveAt         utils.JSONTime
	RecoveryCouponCode   string
	RecoveryEmailSentAt  *utils.JSONTime
	RecoveredAt          *utils.JSONTime
	RecoveryAttempts     int
	RecoveryLogCount     int64
	CanCreateCoupon      bool
	EmailRecoveryEnabled bool
	CanSendEmail         bool
}

// CustomerChurnMonitorView 是「流失与弃购监控」工作台页面的渲染数据。
type CustomerChurnMonitorView struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	HasProjects     bool

	Tab             string
	From            string
	To              string
	ObservationDate string
	Tier            string
	Status          string
	Keyword         string

	ChurnAvailable bool
	CartAvailable  bool

	ChurnTotal      int64
	ChurnTierCounts map[string]int64
	ChurnCurrency   string
	ChurnRows       []CustomerChurnRow

	FailedCount    int64
	CancelledCount int64
	FailedAllCount int64
	FailedRows     []CustomerFailedOrderRow

	AbandonedStats map[string]int64
	AbandonedRows  []CustomerAbandonedCartRow

	Pagination pagination.Page
}

// CustomerRiskSectionsView 是客户详情页补充的「最近失败/取消订单」与「关联弃购记录」只读区块数据。
type CustomerRiskSectionsView struct {
	FailedOrdersAvailable   bool
	FailedOrders            []CustomerFailedOrderRow
	AbandonedCartsAvailable bool
	AbandonedCarts          []CustomerAbandonedCartRow
}
