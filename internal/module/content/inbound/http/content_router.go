package contenthttp

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	contentmcp "go_wp/internal/module/content/inbound/mcp"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

const contentSearchRateLimit = 90

// ContentConfig 是 content 模块构造自身所需的依赖。
type ContentConfig struct {
	DB *gorm.DB

	Invalidator contentcontract.DependencyInvalidator
	Store       i18n.ContentStore
}

// ContentModule 是 content 模块的装配结果；集合源与实体源注册表由模块持有。
type ContentModule struct {
	Service *contentservice.Service

	Collections core.CollectionRegistry
	Entities    core.EntitySourceRegistry

	db *gorm.DB
}

// NewContentModule 构造 content 服务与两份构建期注册表。
func NewContentModule(c ContentConfig) (*ContentModule, error) {
	if c.Store == nil {
		c.Store = i18n.NewDBContentStore(c.DB)
	}
	svc := contentservice.NewService(c.DB, c.Invalidator, c.Store)
	collections, err := contentservice.NewCollectionRegistry(svc)
	if err != nil {
		return nil, err
	}
	entities, err := contentservice.NewEntitySourceRegistry(svc)
	if err != nil {
		return nil, err
	}
	return &ContentModule{
		Service: svc, Collections: collections, Entities: entities, db: c.DB,
	}, nil
}

// ContentSetupDeps 是挂载 content 入口时需要的平台句柄与页面读口。
type ContentSetupDeps struct {
	*platform.Platform

	Projects          projectcontract.ProjectService
	Templates         contenttemplatecontract.ContentTemplateService
	Pages             pagecontract.PageService
	Instances         presentationcontract.PresentationService
	SearchProducts    productcontract.SearchPort
	PublishedEntities presentationcontract.PublishedEntityIndex
}

// Setup 是 content 模块唯一公开路由入口：API、后台页面与访客检索都在这里一次挂完。
func (m *ContentModule) Setup(d ContentSetupDeps) {
	registerContentAPI(d.API, m.Service, m.Collections)
	registerContentPages(d.AdminPages, m.Service, d.Projects, d.Templates, d.Pages, d.Instances,
		i18n.NewContentWriter(m.db))
	setupContentPublicRoutes(d.Router,
		contentservice.NewPublicSearchService(m.Service, d.SearchProducts, d.PublishedEntities))
	if d.Tools != nil {
		if err := m.RegisterTools(d.Tools, d.Idem); err != nil {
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

// registerContentPages 挂后台页面组；跨模块端口与译文写入器都是入参，只由 Setup 调用。
//
// translations 可为 nil —— 译文页此时不写译文（读取与管理照常）。
func registerContentPages(pages *gin.RouterGroup, contents contentcontract.ContentService,
	projects projectcontract.ProjectService, templates contenttemplatecontract.ContentTemplateService,
	pageSvc pagecontract.PageService, instances presentationcontract.PresentationService,
	translations *i18n.ContentWriter) {
	if pages == nil {
		return
	}

	articlePages := NewArticlePageHandle(contents, projects, templates, instances, pageSvc)

	pages.GET("/articles",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticlesPage)

	pages.GET("/articles/stale/drawer", builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleStaleDrawer)

	pages.GET("/articles/new",
		builtin.CasbinMiddlewareForPathAs("/api/content/create", http.MethodPost),
		articlePages.ArticleNewPage)

	pages.GET("/articles/edit",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticleEditPage)

	pages.GET("/articles/detail",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticleDetailPage)

	pages.POST("/articles/create", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/content/create"), articlePages.ArticleCreate)

	pages.POST("/articles/update", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/content/update"), articlePages.ArticleUpdate)

	pages.POST("/articles/delete", builtin.CasbinMiddlewareForPath("/api/content/delete"), articlePages.ArticleDelete)

	pages.POST("/articles/bulk-delete", builtin.CasbinMiddlewareForPath("/api/content/delete"), articlePages.ArticlesBulkDelete)

	articleTranslations := NewArticleTranslationHandle(contents, translations)
	pages.GET("/articles/translations",
		mw.PageAuthz("/api/content/list"),
		articleTranslations.ArticleTranslations)

	pages.POST("/articles/translations/save",
		builtin.CasbinMiddlewareForPath("/api/content/update"),
		articleTranslations.SaveArticleTranslations)

	pages.POST("/articles/score",
		builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleScorePanel)

	pages.GET("/articles/seo/drawer", builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleSeoDrawer)

	pages.GET("/articles/preview-frame", builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticlePreviewFrame)

	pages.POST("/articles/link-suggestions",
		builtin.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleLinkSuggestions)

	// 转换预览只读取保存的文章；使用已登记的 GET 读策略，创建页面仍单独检查写权限。
	pages.POST("/articles/import-preview", pageview.HTMLFragment,
		builtin.CasbinMiddlewareForPathAs("/api/content/list", http.MethodGet),
		articlePages.ArticleImportPreview)

	pages.POST("/articles/import-page", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/page/create"), articlePages.ArticleImportCreate)

	pages.POST("/articles/publish", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/presentation/create"), articlePages.ArticlePublish)

	pages.POST("/articles/rebuild", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/presentation/rebuild"), articlePages.ArticleRebuild)

	pages.POST("/articles/url", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/presentation/update-url"), articlePages.ArticleUpdateURL)
}

// setupContentPublicRoutes 挂访客检索入口；只由 Setup 调用。
func setupContentPublicRoutes(engine *gin.Engine, reader contentcontract.PublicSearchReader) {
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
