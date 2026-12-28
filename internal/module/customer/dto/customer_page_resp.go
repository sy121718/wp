package customerdto

import (
	ordercontract "go_wp/internal/module/order/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// CustomerOverviewRangeResp 是概览 / 群组 / RFM 页的统计区间。
type CustomerOverviewRangeResp struct {
	Key  string
	From string
	To   string
}

// CustomerMembershipViewResp 是客户详情页会员区块的视图事实。
type CustomerMembershipViewResp struct {
	HasMembership bool

	TierName   string
	TierID     int64
	Source     string
	AssignedAt *utils.JSONTime
	ExpiresAt  *utils.JSONTime

	IsDefaultTier bool

	FreeShipping bool

	DiscountPercent int64

	Notice       facing.Msg
	NoticeDetail string
}

type CustomerCohort struct {
	Range              CustomerOverviewRangeResp
	CohortReady        bool
	Cohorts, Customers int64
	MonthIndices       []int
	Rows               []ordercontract.CustomerCohortRow
}

type CustomerGrowth struct {
	Range                             CustomerOverviewRangeResp
	SelectedProject                   string
	Growth                            *ordercontract.CustomerGrowthResp
	OrderingChg, NewChg, ReturningChg CustomerChange
	TrendGrain                        string
	TrendPoints                       []*ordercontract.CustomerGrowthTrendPoint
}

// CounterTabResp 是客户列表页的状态 / 验证计数徽章。
type CounterTabResp struct {
	Key string

	LabelKey string
	Label    string
	Count    int64
	Active   bool
	URL      string
}

type CustomerRfmAnalysis struct {
	Range           CustomerOverviewRangeResp
	SelectedProject string
	Segment         string
	Report          *ordercontract.CustomerRfmResp
	Pagination      pagination.Page
}

// MembershipTierOptionResp 是会员等级筛选项。
type MembershipTierOptionResp struct {
	ID   string
	Name string
}

// CustomerListRowResp 是客户列表的一行事实。
type CustomerListRowResp struct {
	ID       uint64
	Username string
	Email    string

	DisplayName string
	Nickname    string

	Status                int
	StatusLabelKey        string
	StatusLabelFallback   string
	EmailVerified         bool
	EmailVerifiedKey      string
	EmailVerifiedFallback string

	RegisteredAt      any
	RegisterIP        string
	RegisterLocation  string
	LastLoginTime     any
	LastLoginIP       string
	LastLoginLocation string
	Locked            bool
	LockedUntil       any
	LoginFailureCount int

	CanUnlock  bool
	Actionable bool
	NextStatus int

	PendingHintKey      string
	PendingHintFallback string
	LockHintKey         string
	LockHintFallback    string
}

// CustomersListPageResp 是客户列表页的渲染数据。
type CustomersListPageResp struct {
	Rows     []CustomerListRowResp
	Total    int64
	Page     int
	Limit    int
	Counters usercontract.CustomerCounters

	CounterTabs []CounterTabResp

	TierOptions []MembershipTierOptionResp

	FilterActive      bool
	FilterProject     string
	FilterStatus      int
	FilterVerified    int
	FilterLocked      bool
	FilterTier        string
	FilterTiers       []string
	FilterMinOrders   string
	FilterSegment     string
	FilterRfm         string
	FilterActivity    string
	FilterChurn       string
	FilterSegmentFrom string
	FilterSegmentTo   string
	FilterFrom        string
	FilterTo          string
	FilterKeyword     string
	BackPath          string

	Pagination pagination.Page
}

// CustomerDetailPageResp 是客户详情页的渲染数据。
type CustomerDetailPageResp struct {
	ErrKey      string
	ErrFallback string
	HasErr      bool

	HasDetail bool

	Customer any

	Projects        []any
	SelectedProject string
	HasProjects     bool
	ProjectsFailed  bool
	SummaryFailed   bool
	HasSummary      bool

	ListURL string

	ID                    uint64
	Username              string
	Email                 string
	DisplayName           string
	Nickname              string
	Status                int
	StatusLabelKey        string
	StatusLabelFallback   string
	EmailVerified         bool
	EmailVerifiedKey      string
	EmailVerifiedFallback string
	RegisteredAt          any
	RegisterIP            string
	RegisterLocation      string
	LastLoginTime         any
	LastLoginIP           string
	LastLoginLocation     string
	Locked                bool
	LockedUntil           any
	LoginFailureCount     int
	CanClearFailures      bool
	Actionable            bool
	NextStatus            int
	PendingHintKey        string
	PendingHintFallback   string
	LockHintKey           string
	LockHintFallback      string

	OrderCount              int64
	PaidOrderCount          int64
	TotalAmount             int64
	BaseCurrency            string
	LastOrderNo             string
	LastOrderTime           any
	LastOrderID             uint64
	HasOrders               bool
	LastOrderStatusKey      string
	LastOrderStatusFallback string

	HasMembership             bool
	MembershipTierName        string
	MembershipTierID          int64
	MembershipSource          string
	MembershipAssignedAt      *utils.JSONTime
	MembershipExpiresAt       *utils.JSONTime
	MembershipIsDefault       bool
	MembershipFreeShipping    bool
	MembershipDiscountPercent any
	HasMembershipNotice       bool
	MembershipNoticeKey       string
	MembershipNoticeDetail    string
	MembershipNoticeFallback  string

	FailedOrdersAvailable   bool
	FailedOrders            []CustomerFailedOrderRow
	AbandonedCartsAvailable bool
	AbandonedCarts          []CustomerAbandonedCartRow
}

// CustomerChange 是客户概览 KPI 的环比（与等长紧邻的上一周期比较）。
type CustomerChange struct {
	// HasPrev 为 false 表示上一周期没有可比基数（值为 0），模板不画环比。
	HasPrev bool
	Pct     float64
}
