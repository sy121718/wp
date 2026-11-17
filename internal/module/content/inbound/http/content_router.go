package contenthttp

import (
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
)

const contentSearchRateLimit = 90

// SetupContentRoutes 只建 Handle 并注册内容 API：服务与注册表都由启动层构造后传入。
//
// 构建期两份注册表（集合源 / 实体源）由 contentservice.NewCollectionRegistry /
// NewEntitySourceRegistry 构造，商品模块随后往同一份里登记；访客检索、后台页面组、
// 内容工具与发布扇出都在启动层完成（见 .superpowers/explicit-construction-domain.md）。
func SetupContentRoutes(api *mw.RouteGroup, svc contentcontract.ContentService,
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

// SetupContentPublicRoutes 挂访客检索入口：reader 由启动层合并文章 / 商品 / 已发布索引后构造。
func SetupContentPublicRoutes(engine *gin.Engine, reader contentcontract.PublicSearchReader) {
	if engine == nil || reader == nil {
		return
	}
	mw.NewRouteGroup(engine.Group("")).GET("/api/site/search",
		builtin.RequestRateLimitMiddleware(contentSearchRateLimit, time.Minute),
		NewContentPublicHandle(reader).Search)
}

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

// Setup 挂载 content 的 API、后台页面与访客检索。
func (m *ContentModule) Setup(d ContentSetupDeps) {
	SetupContentRoutes(d.API, m.Service, m.Collections)
	SetupContentPages(d.AdminPages, m.Service, d.Projects, d.Templates, d.Pages, d.Instances,
		i18n.NewContentWriter(m.db))
	SetupContentPublicRoutes(d.Router,
		contentservice.NewPublicSearchService(m.Service, d.SearchProducts, d.PublishedEntities))
	if d.Tools != nil {
		if err := m.RegisterTools(d.Tools, d.Idem); err != nil {
			panic("content 工具注册失败: " + err.Error())
		}
	}
}

// RegisterTools 把 content 的 MCP 工具注册到应用工具表。
func (m *ContentModule) RegisterTools(reg *mcp.Registry, idem mcp.IdempotencyStore) error {
	return contentmcp.RegisterContentTools(reg, m.Service, idem)
}
