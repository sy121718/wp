package maildto

import (
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
)

// AccountsPageResp 是发信账号页的渲染数据。
type AccountsPageResp struct {
	Title    string
	Accounts []any
	Err      facing.Msg

	Pagination pagination.Page
}

// OptionResp 是页面下拉项：只交值与选中事实，标签由模板取词。
type OptionResp struct {
	Value    string
	Label    string
	Selected bool
}

// AutomationRowResp 是自动化流程列表行。
type AutomationRowResp struct {
	ID          uint64
	Name        string
	Description string
	Status      string
	Version     int
	TriggerType string
}

// AutomationListPageResp 是自动化流程列表页的渲染数据。
type AutomationListPageResp struct {
	Title     string
	Page      int
	ListQuery string

	Err facing.Msg

	Automations []AutomationRowResp
	AutoTotal   int64

	BackPath string

	Pagination pagination.Page
}

// AutomationRunsPageResp 是自动化运行列表页的渲染数据。
type AutomationRunsPageResp struct {
	Title     string
	Page      int
	FilterID  string
	FilterRun string

	RunsQuery string
	Err       facing.Msg

	Runs           []any
	RunTotal       int64
	CountRunning   int64
	CountWaiting   int64
	CountCompleted int64
	CountFailed    int64
	CountStopped   int64

	Pagination pagination.Page
}

// AutomationRunPageResp 是自动化运行详情页的渲染数据。
type AutomationRunPageResp struct {
	Title string
	D     any
}

// AutomationCanvasPageResp 是流程画布页的渲染数据。
type AutomationCanvasPageResp struct {
	Title        string `view:"title"`
	TitleDisplay string `view:"Title"`

	A         any
	NodesJSON string
	MetaJSON  string
	Templates []any

	Triggers  []OptionResp
	NodeTypes []map[string]any

	IsNew bool

	FrequencyEveryTime bool
	FrequencyOnce      bool

	NodeDisabled       bool
	NodeDisabledReason string
	JSVer              string `view:"jsVer"`

	KeyframesCSS string
}

// CampaignsPageResp 是群发活动列表页的渲染数据。
type CampaignsPageResp struct {
	Title         string
	Campaigns     []any
	CampaignTotal int64
	Accounts      []any
	Templates     []any
	Page          int

	ListQuery string

	Err facing.Msg

	Pagination pagination.Page

	// MineOnly 为真时按「分配给我」取词；BasePath 是筛选/重置的规范路径。
	MineOnly bool
	BasePath string
}

// MailCampaignFormPageResp 是邮件活动新建页的数据：账号与模板候选随页交付。
type MailCampaignFormPageResp struct {
	Accounts   []*AccountItem
	Templates  []*TemplateItem
	Segments   []*SegmentItem
	CancelHref string
}

// CampaignReportPageResp 是活动报表页的渲染数据。
type CampaignReportPageResp struct {
	Title string

	R    any
	Page int

	Pagination pagination.Page
}

// ContactsPageResp 是联系人列表页的渲染数据。
type ContactsPageResp struct {
	Title        string
	Contacts     []any
	ContactTotal int64
	Page         int

	Keyword    string
	Status     string
	Tags       string
	TagOptions []any

	ListQuery string
	Err       facing.Msg

	Pagination pagination.Page
}

// ContactFormPageResp 是联系人新建 / 编辑整页的渲染数据：编辑页带联系人事实与标签候选。
type ContactFormPageResp struct {
	Contact    *ContactItem
	TagOptions []string

	ListQuery  string
	CancelHref string
}

// TemplatesPageResp 是邮件模板列表页的渲染数据。
type TemplatesPageResp struct {
	Title         string
	Templates     []any
	TemplateTotal int64
	Err           facing.Msg

	Pagination pagination.Page
}

// TemplateEditorPageResp 是模板编辑器页的渲染数据。
type TemplateEditorPageResp struct {
	Title    string `view:"title"`
	T        any
	MetaJSON string
	JSVer    string `view:"jsVer"`
}

// DashboardBucket 是按日一桶的投递与互动事实。
type DashboardBucket struct {
	Day       string `json:"day"`
	Sent      int64  `json:"sent"`
	Delivered int64  `json:"delivered"`
	Opened    int64  `json:"opened"`
	Clicked   int64  `json:"clicked"`
	Bounced   int64  `json:"bounced"`
	Complaint int64  `json:"complaint"`
	Unsub     int64  `json:"unsub"`
}

// DashboardResp 是仪表盘数据：按日桶 + 是否含机器人。
type DashboardResp struct {
	Days       int               `json:"days"`
	IncludeBot bool              `json:"includeBot"`
	Buckets    []DashboardBucket `json:"buckets"`
}

// AccountHealthItem 是单个账号的健康事实。
type AccountHealthItem struct {
	ID          uint64  `json:"id"`
	Name        string  `json:"name"`
	Purpose     string  `json:"purpose"`
	Status      int     `json:"status"`
	Sent7       int64   `json:"sent7"`
	Bounced7    int64   `json:"bounced7"`
	BounceRate  float64 `json:"bounceRate"`
	UsedToday   int64   `json:"usedToday"`
	DailyLimit  int     `json:"dailyLimit"`
	RatePerHour int     `json:"ratePerHour"`
	PauseReason string  `json:"pauseReason"`
	LastCheckAt string  `json:"lastCheckAt"`
}

// DomainAuthResult 是逐项 DNS 认证事实（通过/缺失/不合规），不拼成品句。
type DomainAuthResult struct {
	Domain      string `json:"domain"`
	SPFStatus   string `json:"spfStatus"`
	DKIMStatus  string `json:"dkimStatus"`
	DMARCStatus string `json:"dmarcStatus"`
}
