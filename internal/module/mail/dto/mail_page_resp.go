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
	ExitOnReply        bool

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
