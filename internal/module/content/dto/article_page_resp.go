package contentdto

import (
	l10ncontract "go_wp/internal/module/l10n/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

// OptionResp 是页面下拉项：只交标识与名称。
type OptionResp struct {
	ID   string
	Name string
}

// TemplateOptionResp 是内容模板下拉项。
type TemplateOptionResp struct {
	ID      string
	Name    string
	Version int64
}

// StalePageRowResp 是待重建页面行的渲染数据。
type StalePageRowResp struct {
	ID          string
	Path        string
	ProjectID   string
	ProjectName string

	Published bool

	RebuildFailure any
}

// StaleImpactResp 是待重建影响面的渲染数据。
type StaleImpactResp struct {
	Available bool
	Pages     []StalePageRowResp
	Total     int
	Truncated bool
	Limit     int
	Hint      any
}

// StalePagesDrawerResp 是待重建抽屉片段的渲染数据。
type StalePagesDrawerResp struct {
	Rows  []StalePageRowResp
	Total int

	Truncated bool

	Limit int

	MultiProject bool
}

// RebuildFailureView 是页面重建失败的事实（阶段 key + 兜底 + 时间）。
type RebuildFailureView struct {
	StageKey      string
	StageFallback string

	At string

	Has bool
}

// ArticleCategoryOptionResp 是文章表单下拉列表的分类可选项。
type ArticleCategoryOptionResp struct {
	ID    string
	Title string
	Slug  string
}

// ArticleFormResp 是文章新建页的表单初值。
type ArticleFormResp struct {
	ProjectID        string
	ID               string
	Slug             string
	Title            string
	Category         string
	CategoryID       string
	CategoryIDs      []string
	CategorySlug     string
	Body             string
	Excerpt          string
	FeaturedImage    string
	FeaturedImageAlt string
	SEOTitle         string
	SEODescription   string
	FocusKeyword     string
	Revision         int64
	UpdatedAt        string
}

// ArticleNewPageResp 是文章新建页的渲染数据。
type ArticleNewPageResp struct {
	Form                *ArticleFormResp
	Categories          []string
	CategoryOptions     []ArticleCategoryOptionResp
	VisualBodyAvailable bool
}

// ArticleListRowResp 是文章列表行的渲染数据。
type ArticleListRowResp struct {
	ID        string
	ProjectID string
	Title     string
	Slug      string
	Excerpt   string
	Revision  int64
	UpdatedAt any
	Published bool
	URLPath   string
	PublicURL string
	EditURL   string

	// CategoryName 是本文所属分类的显示名（多分类用顿号连接）；空表示未分类。
	CategoryName string

	StateKey      string
	StateFallback string
}

// ArticleListPageResp 是文章列表页的渲染数据。
type ArticleListPageResp struct {
	Rows  []ArticleListRowResp
	Total int
	Empty bool
	Err   any

	Keyword string

	// CategoryID / CategoryIDs / DateFrom / DateTo / Status 是筛选卡的当前取值：回填控件并随分页链接带走。
	CategoryID  string
	CategoryIDs []string
	DateFrom    string
	DateTo      string
	Status      string

	// CategoryOptions 是分类筛选下拉的候选。
	CategoryOptions []ArticleCategoryOptionResp

	ClearFilterURL string
	Limit          int

	FilterQuery string

	StaleImpact *StaleImpactResp

	// ProjectID / Projects 是工程上下文：文章按工程隔离，
	// 筛选卡与所有行内链接、删除表单都带这个值。
	ProjectID string
	Projects  []OptionResp

	Pagination pagination.Page
}

// ArticleEditFormResp 是文章编辑表单的初值。
type ArticleEditFormResp struct {
	ProjectID        string
	ID               string
	Slug             string
	Title            string
	Category         string
	CategoryID       string
	CategoryIDs      []string
	CategorySlug     string
	Body             string
	BodyMode         string
	BodyBlockID      string
	Excerpt          string
	FeaturedImage    string
	FeaturedImageAlt string
	SEOTitle         string
	SEODescription   string
	FocusKeyword     string
	Revision         int64
	UpdatedAt        string
}

// ArticleVisualBodyView 是创建/打开文章可视化正文成功后的跳转视图。
type ArticleVisualBodyView struct {
	WorkbenchURL string
}

// ArticleDetailPageResp 是文章详情（只读 + 发布状态 / 预览）整页的渲染数据。
type ArticleDetailPageResp struct {
	IsNew bool

	Form            ArticleEditFormResp
	Categories      []string
	CategoryOptions []ArticleCategoryOptionResp
	Err             any

	EditUnavailable bool
	ListURL         string

	TemplateEditURL string

	// SelectedSiteID / SiteID 供文章详情页发布、重建、切换模板与改 URL 表单透传当前站点。
	SelectedSiteID string
	SiteID         string

	ArticlePublishBlockResp
}

// ArticleEditPageResp 是文章编辑页的渲染数据。
type ArticleEditPageResp struct {
	IsNew bool

	Form            ArticleEditFormResp
	Categories      []string
	CategoryOptions []ArticleCategoryOptionResp
	Err             any

	InvalidField    string
	EditUnavailable bool
	ListURL         string

	TemplateEditURL string

	VisualBodyAvailable bool
	VisualBodyURL       string

	Score any

	// L10n 是编辑页的语种与槽位事实：非主语言时模板锁定非本地化字段，只渲染可翻译槽位。
	L10n l10ncontract.EditFacts

	// Sites / TargetSiteIDs / TargetSites 供编辑页多站点投放部件（publish_targets.html）渲染可投放站点列表与当前勾选状态。
	Sites         []projectcontract.SiteResp
	TargetSiteIDs []string
	TargetSites   map[string]bool

	ArticlePublishBlockResp
	ArticleImportBlockResp
	ArticleCopyListBlockResp
}

// ArticleCopyListBlockResp 是「由本文创建的独立页面」区块的渲染数据。
//
// 每行只交业务事实（页面 id、草稿路径、是否已发布、各语言已激活公开路径），
// 工作台链接、文案与未发布说明由模板生成；多语言逐条列出。
type ArticleCopyListBlockResp struct {
	// Visible 只在已保存、且页面能力已装配时为真；新建中不渲染该区块。
	Visible bool

	// QueryFailed 表示副本查询失败：区块给出可重试说明，而不是假装「一个都没有」。
	QueryFailed bool

	Rows []ArticleCopyRowResp
}

// ArticleCopyRowResp 是一条独立页面副本的展示事实。
type ArticleCopyRowResp struct {
	PageID    string
	ProjectID string
	// ProjectName 是所属工程名；多工程站点逐行显示，模板据此区分。
	ProjectName string
	DraftPath   string

	// WorkbenchURL 是打开该副本的可视化编辑入口。
	WorkbenchURL string

	Published bool

	// Publications 是各语言已激活的公开路径，多语言逐条列出。
	Publications []ArticleCopyPublicPath
}

// ArticleCopyPublicPath 是一种语言已激活的公开地址。
type ArticleCopyPublicPath struct {
	Lang string
	Path string
}

// ArticlePublishBlockResp 是文章详情页发布区块的渲染数据。
type ArticlePublishBlockResp struct {
	PublishConfigured bool
	ProjectID         string
	InstanceExists    bool
	Publications      []ArticlePublicPath
	PublishHint       any
	Published         bool
	URLPath           string
	PublicURL         string
	Stale             bool
	Status            string
	DefaultURLPath    string

	Projects []OptionResp
	// RenderMode / CurrentTemplateID 只对已建实例有意义：
	// 已发布态要能显示「跟随模板 / 独立文档」，并让切换下拉选中当前模板。
	RenderMode        string
	CurrentTemplateID string

	Templates    []TemplateOptionResp
	HasTemplates bool
}

// ArticlePublicPath 表示已激活且可从访问面定位的一种语言产物。
type ArticlePublicPath struct {
	Lang string
	Path string
}

// ArticleImportBlockResp 是正文导入画布区块的渲染数据。
type ArticleImportBlockResp struct {
	ImportAvailable     bool
	ImportHint          any
	ImportProjects      []OptionResp
	ImportDefaultPath   string
	ImportHasPublished  bool
	ImportPreviewTarget string
}

// ArticleImportPreviewView 是正文导入预览的渲染数据。
type ArticleImportPreviewView struct {
	OK        bool
	NodeCount int

	CountText string
	Types     []ArticleImportTypeView
	Warnings  []ArticleImportWarningView
	Lossless  bool
}

// ArticleImportTypeView 是导入预览里的组件类型计数。
type ArticleImportTypeView struct {
	Type string

	LabelKey      string
	LabelFallback string
	Count         int
}

// ArticleImportWarningView 是导入预览里的降级动作说明。
type ArticleImportWarningView struct {
	Tag string

	ActionKey      string
	ActionFallback string

	Detail string
}

// ArticleImportFragmentView 是正文导入预览片段的渲染数据。
type ArticleImportFragmentView struct {
	Preview any

	Err any
}

// SeoScoreFragmentView 是 SEO 评分片段的渲染数据。
type SeoScoreFragmentView struct {
	Score any
}

// ArticleSeoDrawerResp 是 SEO 评测抽屉片段的渲染数据。
type ArticleSeoDrawerResp struct {
	Score any
	IsNew bool
}

// PreviewNoticeResp 是文章预览提示的渲染数据：只交词条事实。
type PreviewNoticeResp struct {
	Key      string
	Fallback string
	Lang     string
}

// ArticleCreatedView 是新建成功的业务视图：只带实体事实与可选跳转地址。
type ArticleCreatedView struct {
	ID          string
	ProjectID   string
	RedirectURL string
}

// ArticleImportedView 是导入成功的结论事实：只带新页面 id。
type ArticleImportedView struct {
	PageID string
}
