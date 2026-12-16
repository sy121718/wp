package maildto

import (
	json "go_wp/pkg/jsonx"

	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
)

// AccountsPageResp 是发信账号页的渲染数据。
type AccountsPageResp struct {
	Title    string
	Accounts []any
	Err      facing.Msg

	// HasCipherSecret 是 app.secret 的配置事实（false 时页面顶部引导先配置密钥）。
	HasCipherSecret bool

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
	Title      string
	Page       int
	FilterID   string
	FilterRun  string
	FilterRuns []string
	HasFilter  bool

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

// ComputeHasFilter 判断自动化运行列表当前是否启用了筛选条件。
func (r *AutomationRunsPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return r.FilterID != "" || len(r.FilterRuns) > 0 || r.FilterRun != ""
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

	// 筛选回填事实：Keyword 模糊词、Status/Statuses 选中的状态。
	Keyword   string
	Status    string
	Statuses  []string
	HasFilter bool

	// MineOnly 为真时按「分配给我」取词；BasePath 是筛选/重置的规范路径。
	MineOnly bool
	BasePath string
}

// ComputeHasFilter 判断群发活动列表当前是否启用了筛选条件。
func (r *CampaignsPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return r.Keyword != "" || len(r.Statuses) > 0 || r.Status != ""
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
	Statuses   []string
	Tags       string
	TagOptions []any
	HasFilter  bool

	ListQuery string
	Err       facing.Msg

	Pagination pagination.Page
}

// ComputeHasFilter 判断联系人列表当前是否启用了筛选条件。
func (r *ContactsPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return r.Keyword != "" || len(r.Statuses) > 0 || r.Status != "" || r.Tags != ""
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

	// 筛选回填事实：Keyword 模糊词、Locale 选中的语言、LocaleOptions 下拉清单。
	Keyword       string
	Locale        string
	LocaleOptions []string
	HasFilter     bool

	Pagination pagination.Page
}

// ComputeHasFilter 判断邮件模板列表当前是否启用了筛选条件。
func (r *TemplatesPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return r.Keyword != "" || r.Locale != ""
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

// DashboardQuery 是仪表盘查询参数。
type DashboardQuery struct {
	Days       int  `form:"days" listquery:"days"`
	IncludeBot bool `form:"includeBot" listquery:"includeBot"`
}

// SegmentItem 是分群条目：条件树以 JSON 返回给编辑器。
type SegmentItem struct {
	ID            uint64          `json:"id"`
	Name          string          `json:"name"`
	ConditionJSON json.RawMessage `json:"conditionJson,omitempty"`
	Status        string          `json:"status"`
	MemberCount   int             `json:"memberCount"`
	CountedAt     string          `json:"countedAt"`
}

// SegmentListResp 是分群列表。
type SegmentListResp struct {
	Items    []SegmentItem `json:"items"`
	Total    int64         `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
}

// SegmentPreviewResp 是分群预览结果：人数 + 编译后的条件（不泄漏给前端）。
type SegmentPreviewResp struct {
	Total int64 `json:"total"`
}

// ListItem 是订阅列表条目。
type ListItem struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	DoubleOptIn bool   `json:"doubleOptIn"`
	IsPublic    bool   `json:"isPublic"`
}

// ListMemberItem 是联系人所属列表及订阅状态。
type ListMemberItem struct {
	ListID      uint64 `json:"listId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

// PreferenceCenterView 是访客偏好中心的渲染事实。
type PreferenceCenterView struct {
	Email string
	Lists []ListMemberItem
	Token string
}

// SubscribeResp 是订阅结果：pending 表示需邮件确认（double opt-in）。
type SubscribeResp struct {
	Status string `json:"status"`
}

// SegmentsPageResp 是分群管理页的渲染数据。
// CampaignPlanDrawerResp 是启动 / 定时抽屉的数据：只要活动 id 与现有排期回填。
type CampaignPlanDrawerResp struct {
	CampaignID   uint64
	CampaignName string
	ScheduleAt   string
}

// SegmentFormDrawerResp 是分群新建 / 编辑抽屉的数据：Segment 为 nil 表示新建。
type SegmentFormDrawerResp struct {
	Segment *SegmentItem
	// ConditionText 是条件 JSON 的原文（模板不解析 JSON，只回填文本域）。
	ConditionText string
}

type SegmentsPageResp struct {
	Segments   []any
	Page       int
	Pagination any
	Err        any
}
