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
	Title string
	Path  string
	Range any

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
	Title   string
	Path    string
	Range   any
	Segment string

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

	Pagination pagination.Page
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
	FilterStatus      int
	FilterVerified    int
	FilterLocked      bool
	FilterTier        string
	FilterMinOrders   string
	FilterSegment     string
	FilterRfm         string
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
