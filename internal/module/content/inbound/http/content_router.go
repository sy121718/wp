package contenthttp

import (
	"net/http"
	"time"

	"go_wp/internal/middleware/builtin"
	commentcontract "go_wp/internal/module/comment/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentenums "go_wp/internal/module/content/enums"
	contentmcp "go_wp/internal/module/content/inbound/mcp"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const contentSearchRateLimit = 90

// ContentDeps 是 content 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type ContentDeps struct {
	Projects projectcontract.ProjectReader
	Platform *platform.Platform

	Invalidator       contentcontract.DependencyInvalidator
	Translator        l10n.SourceTranslator
	Templates         contenttemplatecontract.ContentTemplateService
	Pages             ArticlePagePort
	Instances         presentationcontract.PresentationService
	SearchEntities    contentcontract.EntitySearchSource
	PublishedEntities presentationcontract.PublishedEntityIndex

	// PublishedLocator 取实体真实发布路径，集合与相邻文章链接据此生成。
	PublishedLocator presentationcontract.PublishedEntityLocator
}

// ContentModule 是 content 模块的装配结果；集合源与实体源注册表由模块持有。
type ContentModule struct {
	Service *contentservice.Service

	Collections core.CollectionRegistry
	Entities    core.EntitySourceRegistry

	platform          *platform.Platform
	projects          projectcontract.ProjectReader
	templates         contenttemplatecontract.ContentTemplateService
	pages             ArticlePagePort
	instances         presentationcontract.PresentationService
	searchEntities    contentcontract.EntitySearchSource
	publishedEntities presentationcontract.PublishedEntityIndex

	// l10n 是编辑页的本地化读口（组合根注入，nil 时编辑页只显示主语言）。
	l10n l10ncontract.EditReader
}

// SetSourceTranslator 晚接构建期内容译文读口；本地化服务构造后由组合根注入。
func (m *ContentModule) SetSourceTranslator(t l10n.SourceTranslator) {
	if m == nil {
		return
	}
	m.Service.SetSourceTranslator(t)
}

// SetEditReader 接编辑页的本地化读口；由组合根在依赖就位后注入。
func (m *ContentModule) SetEditReader(r l10ncontract.EditReader) {
	if m == nil {
		return
	}
	m.l10n = r
}

// NewContentModule 构造 content 服务与两份构建期注册表。
func NewContentModule(d ContentDeps) (*ContentModule, error) {
	svc := contentservice.NewService(d.Platform.DB, d.Invalidator, d.Translator)
	svc.SetPublishedLocator(d.PublishedLocator)
	svc.SetProjects(d.Projects)
	collections, err := contentservice.NewCollectionRegistry(svc)
	if err != nil {
		return nil, err
	}
	entities, err := contentservice.NewEntitySourceRegistry(svc)
	if err != nil {
		return nil, err
	}
	return &ContentModule{
		Service:     svc,
		Collections: collections,
		Entities:    entities,
		platform:    d.Platform, projects: d.Projects,
		templates:         d.Templates,
		pages:             d.Pages,
		instances:         d.Instances,
		searchEntities:    d.SearchEntities,
		publishedEntities: d.PublishedEntities,
	}, nil
}

// Link 接齐页面与搜索所需的晚接端口。
func (m *ContentModule) Link(d ContentDeps) {
	if d.Platform != nil {
		m.platform = d.Platform
	}
	if d.Templates != nil {
		m.templates = d.Templates
	}
	if d.Pages != nil {
		m.pages = d.Pages
	}
	if d.Instances != nil {
		m.instances = d.Instances
	}
	if d.SearchEntities != nil {
		m.searchEntities = d.SearchEntities
	}
	if d.PublishedLocator != nil {
		m.Service.SetPublishedLocator(d.PublishedLocator)
	}
	if d.PublishedEntities != nil {
		m.publishedEntities = d.PublishedEntities
	}
}

// Setup 是 content 模块唯一公开路由入口：API、后台页面与访客检索都在这里一次挂完。
func (m *ContentModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	registerContentAPI(p.API, m.Service, m.Collections)
	registerContentPages(p.AdminPages, m.Service, m.projects, m.templates, m.pages, m.instances, m.l10n)
	setupContentPublicRoutes(p.Router,
		contentservice.NewPublicSearchService(m.Service, m.searchEntities, m.publishedEntities))
	if p.Tools != nil {
		if err := m.RegisterTools(p.Tools, p.Idem); err != nil {
			panic("content 工具注册失败: " + err.Error())
		}
	}
}

// registerContentAPI 挂内容 API；它只由 Setup 调用。
func registerContentAPI(api *mw.RouteGroup, svc contentcontract.ContentService,
	collections core.CollectionSchemaProvider) {
	if api == nil {
		return
	}
	handle := NewHandle(svc, collections)

	g := api.Group("/content")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.GET("/collections", handle.Collections)
	g.POST("/delete", handle.Delete)
}

// registerContentPages 挂后台页面组；跨模块端口与本地化读口都是入参，只由 Setup 调用。
func registerContentPages(pages *web.Router, contents contentcontract.ContentService,
	projects ArticleProjectPort, templates contenttemplatecontract.ContentTemplateService,
	pageSvc ArticlePagePort, instances presentationcontract.PresentationService,
	l10nEditor l10ncontract.EditReader) {
	if pages == nil {
		return
	}

	articlePages := NewArticlePageHandle(contents, projects, templates, instances, pageSvc)
	articlePages.l10n = l10nEditor

	pages.GET("/articles",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticlesPage).Name("admin.content.index")

	pages.GET("/articles/stale/drawer", builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleStaleDrawer).Name("admin.content.staleDrawer")

	pages.GET("/articles/new",
		builtin.CasbinMiddlewareForPathAs("/api/content/create", http.MethodPost),
		articlePages.ArticleNewPage).Name("admin.content.new")

	pages.GET("/articles/edit",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticleEditPage).Name("admin.content.edit")

	pages.GET("/articles/detail",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticleDetailPage).Name("admin.content.detail")

	pages.POST("/articles/create", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/content/create"), articlePages.ArticleCreate).Name("admin.content.create")

	pages.POST("/articles/update", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/content/update"), articlePages.ArticleUpdate).Name("admin.content.update")

	pages.POST("/articles/delete", builtin.CasbinMiddlewareForPath("/api/content/delete"), articlePages.ArticleDelete).Name("admin.content.delete")

	pages.POST("/articles/bulk-delete", builtin.CasbinMiddlewareForPath("/api/content/delete"), articlePages.ArticlesBulkDelete).Name("admin.content.bulkDelete")

	// 文章设置：文章类云模板的前端绑定入口（详情/列表各一个角色）。
	pages.GET("/articles/settings",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticleSettingsPage).Name("admin.content.settings")

	pages.POST("/articles/settings/bind", pageview.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/content/update"),
		articlePages.ArticleSettingsTemplateBind).Name("admin.content.settingsSave")

	pages.POST("/articles/score",
		builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleScorePanel).Name("admin.content.score")

	pages.GET("/articles/seo/drawer", builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleSeoDrawer).Name("admin.content.seoDrawer")

	pages.GET("/articles/preview-frame", builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticlePreviewFrame).Name("admin.content.previewFrame")

	pages.POST("/articles/link-suggestions",
		builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleLinkSuggestions).Name("admin.content.linkSuggestions")

	// 转换预览只读取保存的文章；使用已登记的 GET 读策略，创建页面仍单独检查写权限。
	pages.POST("/articles/import-preview", pageview.HTMLFragment,
		builtin.CasbinMiddlewareForPathAs("/api/content/list", http.MethodGet),
		articlePages.ArticleImportPreview).Name("admin.content.importPreview")

	pages.POST("/articles/import-page", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/page/create"), articlePages.ArticleImportCreate).Name("admin.content.importPage")

	pages.POST("/articles/publish", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/presentation/create"), articlePages.ArticlePublish).Name("admin.content.publish")

	pages.POST("/articles/rebuild", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/presentation/rebuild"), articlePages.ArticleRebuild).Name("admin.content.rebuild")

	pages.POST("/articles/url", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/presentation/update-url"), articlePages.ArticleUpdateURL).Name("admin.content.url")

	// 切换详情模板与切回跟随默认模板共用：templateId 空 = 跟随绑定默认。
	pages.POST("/articles/switch-template", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/presentation/rebuild"), articlePages.ArticleSwitchTemplate).Name("admin.content.switchTemplate")
}

// setupContentPublicRoutes 挂访客检索入口；只由 Setup 调用。
func setupContentPublicRoutes(engine *web.Router, reader contentcontract.PublicSearchReader) {
	if engine == nil || reader == nil {
		return
	}
	mw.NewRouteGroup(engine.Group("")).GET("/api/site/search",
		builtin.RequestRateLimitMiddleware(contentSearchRateLimit, time.Minute),
		NewContentPublicHandle(reader).Search)
}

// RegisterTools 把 content 的 MCP 工具注册到应用工具表。
func (m *ContentModule) RegisterTools(reg *mcp.Registry, idem mcp.IdempotencyStore) error {
	return contentmcp.RegisterContentTools(reg, m.Service, idem)
}

// CommentEntityType 声明内容模块可挂载评论的实体类型，由组合根登记给 comment 模块（AGENTS.md 不变量 9）。
func CommentEntityType() commentcontract.EntityType {
	return commentcontract.EntityType{
		Type:  contentcontract.EntityTypeArticle,
		Label: commentcontract.LabelPair{Key: contentenums.ListHeading, Fallback: "文章"},
	}
}
