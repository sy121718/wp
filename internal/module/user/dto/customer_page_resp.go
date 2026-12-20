package userdto

import (
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
)

// CustomerOverviewRangeResp 是概览 / 群组 / RFM 页的统计区间。
type CustomerOverviewRangeResp struct {
	Key  string
	From string
	To   string
}

// CustomerRfmRowResp 是 RFM 分析表的一行。
type CustomerRfmRowResp struct {
	UserID        int64
	Name          string
	Email         string
	LastOrderAt   string
	RecencyDays   int
	Frequency     int64
	MonetaryLabel string
	RScore        int
	FScore        int
	MScore        int
	TotalScore    int
	ScorePct      float64
	Segment       string
}

// CustomerMembershipViewResp 是客户详情页会员区块的视图事实。
type CustomerMembershipViewResp struct {
	HasMembership bool

	TierName string

	IsDefaultTier bool

	FreeShipping bool

	DiscountPercent int64

	Notice facing.Msg
}

// CohortColumnResp 是群组留存表的月份列。
type CohortColumnResp struct {
	Index int
	Text  string
}

// CustomerCohortPageResp 是客户概览 / 群组留存页的渲染数据。
type CustomerCohortPageResp struct {
	Title           string
	Path            string
	Range           any
	SelectedProject string
	ShowSeeAll      bool

	ErrKey      string
	ErrFallback string
	HasErr      bool

	CohortReady bool

	Columns []CohortColumnResp
	Colspan int

	Cohorts   int64
	Customers int64
	Months    int
	Rows      []any

	GrowthReady         bool
	OrderingCustomers   int64
	NewCustomers        int64
	ReturningCustomers  int64
	Repurchasers        int64
	NewRepurchasers     int64
	RepurchaseRateLabel string
	NewPct              float64
	ReturningPct        float64
	ReturningX          float64
	RepurchasePct       float64
	NewRepurchasePct    float64

	// —— 客户概览（重构）：环比 / 客户趋势 / RFM 分层 ——
	OrderingChg  CustomerChange
	NewChg       CustomerChange
	ReturningChg CustomerChange
	// NewSharePct / ReturningSharePct 是新客 / 回头客占区间下单客户的百分比。
	NewSharePct       float64
	ReturningSharePct float64
	// TrendGrain / TrendPoints 是客户增长趋势折线（新客 / 回头客 / 下单客户，按日周月）。
	TrendGrain  string
	TrendPoints []*CustomerTrendPoint
	// RfmReady 为 false 表示 RFM 端口未接或数据没拿到；RfmRows 是 VIP / 潜力 / 低价值 三行。
	RfmReady     bool
	RfmCustomers int64
	RfmRows      []*CustomerRfmSegRow
	// RfmVipW / RfmPotW / RfmLowW（及起点 RfmPotX / RfmLowX）是分段堆叠条的宽度与偏移。
	RfmVipW float64
	RfmPotW float64
	RfmLowW float64
	RfmPotX float64
	RfmLowX float64
	// RfmScoreSeries 是 R / F / M 三维度按分值 1→5 的点（折线图用）。
	RfmScoreSeries []*RfmScoreRowResp

	Pagination pagination.Page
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

// RfmSegmentTabResp 是 RFM 页的分段切换项。
type RfmSegmentTabResp struct {
	Key string

	LabelKey string
	Label    string
	Count    int64
	Active   bool
	URL      string
}

// CustomerRfmPageResp 是 RFM 分析页的渲染数据。
type CustomerRfmPageResp struct {
	Title           string
	Path            string
	Range           any
	SelectedProject string
	Segment         string

	ErrKey      string
	ErrFallback string
	HasErr      bool

	Rows  []any
	Page  int
	Limit int
	Total int64

	RfmReady bool

	SegmentTabs []RfmSegmentTabResp

	Customers      int64
	Vip            int64
	Potential      int64
	LowValue       int64
	VipWidth       float64
	PotentialWidth float64
	LowValueWidth  float64
	PotentialX     float64
	LowValueX      float64
	RfmRows        []*CustomerRfmSegRow

	Pagination pagination.Page

	// ScoreRows 是 R / F / M 分值分布（5 → 1），三个维度的客户数 + M 档门槛文本。
	ScoreRows []*RfmScoreRowResp
}

// RfmScoreRowResp 是 R / F / M 分段分布的一行。
type RfmScoreRowResp struct {
	Score          int
	Recency        int64
	Frequency      int64
	Monetary       int64
	MonetaryMinLab string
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

	Actionable        bool
	NextStatus        int
	StatusActionKey   string
	StatusActionLabel string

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
	Counters CustomerCounters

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

	ErrKey      string
	ErrFallback string
	HasErr      bool

	CapabilityMissing bool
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
	Actionable            bool
	NextStatus            int
	PendingHintKey        string
	PendingHintFallback   string
	LockHintKey           string
	LockHintFallback      string
	StatusActionKey       string
	StatusActionLabel     string

	OrderCount              int64
	PaidOrderCount          int64
	TotalAmountLabel        string
	LastOrderNo             string
	LastOrderTime           any
	LastOrderID             uint64
	HasOrders               bool
	LastOrderStatusKey      string
	LastOrderStatusFallback string

	HasMembership             bool
	MembershipTierName        string
	MembershipIsDefault       bool
	MembershipFreeShipping    bool
	MembershipDiscountPercent any
	HasMembershipNotice       bool
	MembershipNoticeKey       string
	MembershipNoticeFallback  string
}

// CustomerChange 是客户概览 KPI 的环比（与等长紧邻的上一周期比较）。
type CustomerChange struct {
	// HasPrev 为 false 表示上一周期没有可比基数（值为 0），模板不画环比。
	HasPrev bool
	Pct     float64
}

// CustomerTrendPoint 是客户增长趋势的一个时间桶（下单客户 / 新客 / 回头客）。
type CustomerTrendPoint struct {
	Label string

	OrderingCustomers  int64
	NewCustomers       int64
	ReturningCustomers int64

	// Prev* 是上一周期同一桶的值，供趋势图叠加上一期虚线。
	PrevOrderingCustomers  int64
	PrevNewCustomers       int64
	PrevReturningCustomers int64
}

// CustomerRfmSegRow 是客户概览「RFM 分层」的一行（vip / potential / low_value）。
type CustomerRfmSegRow struct {
	Key      string
	Label    string
	Count    int64
	SharePct float64
}

// CustomerActivitySliceResp 是活跃度分层的一行（生命周期 tier / 流失档）。
type CustomerActivitySliceResp struct {
	Key       string
	LabelKey  string
	Customers int64
	SharePct  float64
}

// CustomerActivityGroupResp 是活跃 / 非活跃一组的汇总与生命周期分层。
type CustomerActivityGroupResp struct {
	Customers  int64
	Monthly    int64
	NonMonthly int64

	Lifecycle           []*CustomerActivitySliceResp
	MonthlyLifecycle    []*CustomerActivitySliceResp
	NonMonthlyLifecycle []*CustomerActivitySliceResp
}

// CustomerActivityLifeRow 是生命周期分层的一行（活跃 / 月度活跃 / 非月度活跃 三个数）。
type CustomerActivityLifeRow struct {
	Key       string
	LabelKey  string
	Active    int64
	Monthly   int64
	NonMonthly int64
}

// CustomerActivityDistResp 是非活跃客户的订单数分布一行。
type CustomerActivityDistResp struct {
	OrderCount int64
	Customers  int64
	SharePct   float64
}

// CustomerActivityPageResp 是「活跃流失」分析页的渲染数据。
// 口径：观察点 = 区间末日；距末单 ≤60 天为活跃；月度活跃 = 观察当月与上一自然月都下过单。
type CustomerActivityPageResp struct {
	Title string
	Path  string
	Range CustomerOverviewRangeResp

	ErrKey      string
	ErrFallback string
	HasErr      bool

	Ready           bool
	ObservationDate string
	TotalBuyers     int64
	ActivePct       float64

	Active   CustomerActivityGroupResp
	Inactive CustomerActivityGroupResp
	// LifeRows 是生命周期四档 × (活跃 / 月度活跃 / 非月度活跃) 的并排一行。
	LifeRows []*CustomerActivityLifeRow

	Churn     []*CustomerActivitySliceResp
	OrderDist []*CustomerActivityDistResp
}
