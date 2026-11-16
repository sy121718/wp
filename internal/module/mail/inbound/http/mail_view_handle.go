package mailhttp

import (
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
)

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

type AutomationRowResp struct {
	ID          uint64
	Name        string
	Description string
	Status      string
	Version     int
	TriggerType string
}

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

type AutomationRunPageResp struct {
	Title string
	D     any
}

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

type AccountsPageResp struct {
	Title    string
	Accounts []any
	Err      facing.Msg

	Pagination pagination.Page
}

type TemplatesPageResp struct {
	Title         string
	Templates     []any
	TemplateTotal int64
	Err           facing.Msg

	Pagination pagination.Page
}

type CampaignReportPageResp struct {
	Title string

	R    any
	Page int

	Pagination pagination.Page
}

type TemplateEditorPageResp struct {
	Title    string `view:"title"`
	T        any
	MetaJSON string
	JSVer    string `view:"jsVer"`
}
