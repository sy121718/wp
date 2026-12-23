package pagedto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// ProjectCreatedResp 是新建工程的 HTML 回执：只交工程实体事实，下一步链接由模板生成。
type ProjectCreatedResp struct {
	Project projectcontract.ProjectResp
}

// PageCreatedResp 是新建页面的 HTML 回执：只交页面实体事实，工作台链接由模板生成。
type PageCreatedResp struct {
	Page *PageResp
}

// PagesPageResp 是页面管理列表整页的渲染数据。
type PagesPageResp struct {
	Title    string `view:"title"`
	Projects []projectcontract.ProjectResp
	Sites    []projectcontract.SiteResp
	Pages    []PageRowResp

	Blueprints []BlueprintOption

	Err facing.Msg

	ReceiptPending int64
	ReceiptOldest  string

	ReceiptLastConverge *utils.JSONTime
	ReceiptAlert        bool

	ReceiptKnown bool

	SelectedProject string
	SelectedSiteID  string

	FilteredProject bool

	LangOptions []PageListLangOptionResp

	LangStateOptions []PageListStateOptionResp

	SelectedLang string

	FilteredLang bool

	FilterKeyword  string
	FilterStatus   string
	FilterStatuses []string
	HasFilter      bool
	Pagination     pagination.Page

	StaleOverview *StaleOverviewResp
}

// ComputeHasFilter 判断页面列表当前是否启用了除工程切换外的筛选条件。
func (r *PagesPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return r.FilterKeyword != "" || len(r.FilterStatuses) > 0 || r.FilterStatus != "" || r.SelectedLang != ""
}

// BlueprintOption 是新建页面表单里的蓝图选项。
type BlueprintOption struct {
	ID   string
	Name string
}

// PageNewPageResp 是新建页面整页的渲染数据。
type PageNewPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Sites          []projectcontract.SiteResp
	SelectedSiteID string

	Blueprints []BlueprintOption
}

// ProjectNewPageResp 是新建站点工程整页的渲染数据。
type ProjectNewPageResp struct {
	Title string `view:"title"`
}

// PageDetailPageResp 是页面详情（只读）整页的渲染事实；文案由模板取词。
type PageDetailPageResp struct {
	Title string `view:"title"`

	ID          string
	ProjectID   string
	ProjectName string
	Kind        string
	DraftPath   string
	ActivePath  string

	Active bool
	Staged bool
	Stale  bool

	Version   int64
	UpdatedAt utils.JSONTime

	Publications []PagePublicationResp
	LangStates   []PageLangResp

	Err facing.Msg
}

// PagesStalePageResp 是全站待重建清单整页的渲染事实。
type PagesStalePageResp struct {
	Title string `view:"title"`

	Available       bool
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	FilterKeyword   string
	Rows            []StaleItemResp
	Total           int
	Limit           int
	Truncated       bool
	Pagination      pagination.Page
}

// StaleItemResp 是全站待重建清单的一行事实；文案由模板取词。
type StaleItemResp struct {
	ID          string
	ProjectID   string
	Path        string
	ProjectName string

	Published bool

	FailedStageKey      string
	FailedStageFallback string

	FailedAt *utils.JSONTime
}

// StaleOverviewResp 是全站待重建区块的渲染事实。
type StaleOverviewResp struct {
	Available bool
	Total     int
	Pages     []StaleItemResp
	Limit     int
	Truncated bool
}

// PageRowResp 是页面列表的一行事实；文案由模板取词。
type PageRowResp struct {
	ID           string
	ProjectID    string
	Kind         string
	DraftPath    string
	ActivePath   string
	Publications []PagePublicationResp
	Active       bool
	Staged       bool
	Stale        bool
	Version      int64
	UpdatedAt    utils.JSONTime

	LangScope     string
	LangStatusKey string
	LangStatusFb  string
}

// PageListLangOptionResp 是页面列表的语言筛选项。
type PageListLangOptionResp struct {
	Value   string
	Label   string
	Default bool
	Active  bool
}

// PageListStateOptionResp 是页面列表的语言状态筛选项。
type PageListStateOptionResp struct {
	Value    string
	Key      string
	Fallback string
	Active   bool
}

// PageHistoryListResp 是工作台修订历史片段的数据。
type PageHistoryListResp struct {
	Revisions []HistoryRowResp

	Error facing.Msg
}

// HistoryRowResp 是修订历史的一行事实。
type HistoryRowResp struct {
	Version   int64
	Path      string
	CreatedAt utils.JSONTime
}

// PageLangResp 是页面语言产出状态的一行事实；文案由模板取词。
type PageLangResp struct {
	Lang string

	IsDefault bool

	Excluded bool

	Published bool

	StatusKey      string
	StatusFallback string

	CanRepublish bool

	NoteKey      string
	NoteFallback string
}

// RedirectPageResp 是重定向管理页的渲染事实；文案由模板取词。
type RedirectPageResp struct {
	ErrKey string

	CreateSource string
	CreateTarget string
	CreateFailed bool

	Projects        []RedirectProjectOptionResp
	Sites           []projectcontract.SiteResp
	SelectedProject string
	SelectedSiteID  string
	FilterKeyword   string
	FilterStatus    string
	FilterEnabled   string
	HasFilter       bool
	Items           []RedirectItemResp
	Total           int
	EffectiveCount  int

	MultiHopCount int
	LoopCount     int
}

// ComputeHasFilter 判断重定向列表当前是否启用了筛选条件。
func (r *RedirectPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return r.FilterKeyword != "" || r.FilterStatus != "" || r.FilterEnabled != ""
}

// RedirectFormDrawerResp 是重定向新建/编辑抽屉的渲染数据。
type RedirectFormDrawerResp struct {
	Projects        []RedirectProjectOptionResp
	Sites           []projectcontract.SiteResp
	SelectedProject string
	SelectedSiteID  string
	IsNew           bool
	SourcePath      string
	TargetPath      string
	StatusCode      int
	Enabled         bool
}

// RedirectNewPageResp 是重定向新建页的渲染数据。
type RedirectNewPageResp struct {
	Projects        []RedirectProjectOptionResp
	Sites           []projectcontract.SiteResp
	SelectedProject string
	SelectedSiteID  string
	CancelHref      string
}

// PageTranslationsPageResp 是翻译工作台整页的渲染数据。
type PageTranslationsPageResp struct {
	Title     string `view:"title"`
	PageID    string
	PagePath  string
	ProjectID string
	Lang      string
	Langs     []TranslationLangOptionResp
	Filter    string
	Groups    []TranslationGroupResp
	RowCount  int
	PageDone  int
	PageTotal int
	SiteDone  int
	SiteTotal int

	SiteNote facing.Msg

	IsDefaultLang bool

	Errors []TranslationRowErrorResp

	LoadFailed bool
	LoadError  facing.Msg

	ParamInvalid bool
	ParamError   facing.Msg

	LangStates []PageLangResp

	LangStatesErr facing.Msg
}

// TranslationLangOptionResp 是翻译工作台的语言切换项。
type TranslationLangOptionResp struct {
	Code   string
	Label  string
	Active bool
}

// TranslationRowResp 是翻译工作台的一行内容事实。
type TranslationRowResp struct {
	Context    string
	Component  string
	Field      string
	Source     string
	SourceHash string
	Target     string
	Engine     string
	Translated bool
	Rich       bool
	Limit      int

	ReusePages int

	ReuseTotal int

	ReusePaths []string

	Origin string
}

// TranslationGroupResp 是按组件分组的翻译行。
type TranslationGroupResp struct {
	Component string
	Rows      []TranslationRowResp
}

// TranslationMissPageResp 是内容缺译报告页的渲染事实。
type TranslationMissPageResp struct {
	CSRFToken       string
	Projects        any
	SelectedProject string
	Rows            any

	Err facing.Msg
}

// TranslationErrorsResp 是译文保存的逐行失败片段数据。
//
// Title 是归口标题的消息事实，Errors 是每行的标识与原因；两者都由模板取词。
type TranslationErrorsResp struct {
	Title  facing.Msg
	Errors []TranslationRowErrorResp
}

// TranslationRowErrorResp 是译文保存失败的逐行原因。
type TranslationRowErrorResp struct {
	Label string
	Msg   facing.Msg
}
