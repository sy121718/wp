package contenttemplatehttp

import (
	"context"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	"net/http"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/builder/core"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

// setupContentTemplateRoutes 挂内容模板 API：服务由应用启动层构造后传入。
// 失效注入、主题设置候选与影响面注入也在启动层显式完成，模块内不再取容器。
// 它只由 ContentTemplateModule.Setup 调用。
func setupContentTemplateRoutes(api *web.Router, svc *contenttemplateservice.Service) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/contenttemplate").Scene(contentTemplateErrScene)
	g.JSON().POST("/create", handle.Create).OnSuccess(contenttemplateenums.MsgCreateSuccess)
	g.JSON().POST("/update", handle.Update).OnSuccess(contenttemplateenums.MsgUpdateSuccess)

	g.POST("/activate", handle.Activate)
	g.POST("/delete", handle.Delete)
	g.JSON().GET("/get", handle.Get).OnSuccess(contenttemplateenums.MsgDetailSuccess)
}

// setupSiteTemplateBindingRoutes 挂站点级默认内容模板绑定 API。
func setupSiteTemplateBindingRoutes(api *web.Router, svc *contenttemplateservice.SiteTemplateBindingService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewSiteTemplateBindingHandle(svc)
	g := api.Group("/content-template/site-bindings", mw.SessionAuthMiddleware()).Scene(contentTemplateErrScene)
	g.JSON().GET("/list", handle.List).OnSuccess(contenttemplateenums.MsgListSuccess)
	g.JSON().POST("/set", handle.Set)
}

// setupContentTemplatePages 挂内容模板后台页面；它只由 ContentTemplateModule.Setup 调用。
func setupContentTemplatePages(adminPages *web.Router,
	templates *contenttemplateservice.Service,
	projects projectcontract.ProjectLister,
	sampleProductID func(ctx context.Context, projectID string) (string, error),
	sampleArticleID func(ctx context.Context, projectID string) (string, error),
	assignables assignment.Directory, store *assignment.Store) {
	if adminPages == nil {
		return
	}
	adminPages = adminPages.Scene(contentTemplateErrScene)
	pageHandle := NewHandle(templates, ContentTemplatePagePorts{Projects: projects,
		SampleProductID: sampleProductID, SampleArticleID: sampleArticleID, Assignments: store, Assignables: assignables})
	writeHandle := NewHandle(templates)

	adminPages.GET("/content-templates",
		mw.RouteAuthz(),
		pageHandle.ContentTemplatesPage).Name("admin.contenttemplate.contentTemplates")

	adminPages.GET("/my/content-templates",
		mw.PageAuthz("/admin/my/content-templates"),
		pageHandle.MyContentTemplatesPage).Name("admin.contenttemplate.myContentTemplates")

	adminPages.JSON().GET("/content-templates/theme-drafts", web.NoStore, mw.PageAuthz("/api/contenttemplate/get"), pageHandle.ThemeDrafts).Name("admin.contenttemplate.themeDrafts")
	adminPages.GET("/content-templates/new",
		mw.PageAuthzAs("/api/contenttemplate/create", http.MethodPost),
		pageHandle.ContentTemplateNewPage).Name("admin.contenttemplate.contentTemplatesNew")

	adminPages.GET("/content-templates/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/content-templates/assign", http.MethodPost),
		pageHandle.ContentTemplateAssignForm).Fragment().Name("admin.contenttemplate.contentTemplatesAssignForm")

	adminPages.GET("/content-templates/conditions-form",
		mw.CasbinMiddlewareForPathAs("/api/contenttemplate/update", http.MethodPost),
		pageHandle.ContentTemplateConditionsForm).Fragment().Name("admin.contenttemplate.contentTemplatesConditionsForm")

	adminPages.POST("/content-templates/assign",
		mw.CasbinMiddlewareForPath("/admin/content-templates/assign"),
		pageHandle.ContentTemplateAssignSave).Name("admin.contenttemplate.contentTemplatesAssign")

	adminPages.POST("/content-templates/conditions",
		mw.CasbinMiddlewareForPath("/api/contenttemplate/update"),
		writeHandle.UpdateConditionsForm).Name("admin.contenttemplate.contentTemplatesConditions")

	adminPages.Page().GET("/content-templates/edit", mw.PageAuthz("/admin/content-templates"), pageHandle.ContentTemplateEditPage).Name("admin.contenttemplate.contentTemplatesEdit")

	// 统一模板中心的后台创建入口与既有文章详情模板创建入口，均复用 API 创建权限点。
	adminPages.POST("/content-templates/create",
		mw.CasbinMiddlewareForPath("/api/contenttemplate/create"),
		writeHandle.CreateTemplate).Name("admin.contenttemplate.contentTemplatesCreate")
	adminPages.POST("/content-templates/create-article",
		mw.CasbinMiddlewareForPath("/api/contenttemplate/create"),
		writeHandle.CreateArticleTemplate).Name("admin.contenttemplate.contentTemplatesCreateArticle")
}

// ContentTemplateDeps 是 contenttemplate 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type ContentTemplateDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Entities        core.EntitySourceRegistry
	Invalidator     *publish.Fanout
	ImpactProviders []contenttemplatecontract.ImpactProvider
	ReferencePort   contenttemplatecontract.TemplateReferenceTxReader
	SampleProductID func(ctx context.Context, projectID string) (string, error)
	SampleArticleID func(ctx context.Context, projectID string) (string, error)
	Assignables     assignment.Directory
}

// ContentTemplateModule 是 contenttemplate 模块的装配结果。
type ContentTemplateModule struct {
	Service      *contenttemplateservice.Service
	SiteBindings *contenttemplateservice.SiteTemplateBindingService

	platform        *platform.Platform
	projects        projectcontract.ProjectReader
	sampleProductID func(ctx context.Context, projectID string) (string, error)
	sampleArticleID func(ctx context.Context, projectID string) (string, error)
	assignables     assignment.Directory
}

// NewContentTemplateModule 构造 contenttemplate 服务。
func NewContentTemplateModule(d ContentTemplateDeps) *ContentTemplateModule {
	return &ContentTemplateModule{
		Service:         contenttemplateservice.NewService(d.Platform.DB, d.Projects, d.Entities),
		SiteBindings:    contenttemplateservice.NewSiteTemplateBindingService(d.Platform.DB),
		platform:        d.Platform,
		projects:        d.Projects,
		sampleProductID: d.SampleProductID,
		sampleArticleID: d.SampleArticleID,
		assignables:     d.Assignables,
	}
}

// Link 接齐 contenttemplate 的晚接端口与页面读口。
func (m *ContentTemplateModule) Link(d ContentTemplateDeps) {
	if d.SampleProductID != nil {
		m.sampleProductID = d.SampleProductID
	}
	if d.SampleArticleID != nil {
		m.sampleArticleID = d.SampleArticleID
	}
	if d.Assignables != nil {
		m.assignables = d.Assignables
	}
	m.Service.Link(contenttemplateservice.ContentTemplateLinkDeps{
		Invalidator:     d.Invalidator,
		ImpactProviders: d.ImpactProviders,
		ReferencePort:   d.ReferencePort,
	})
}

// Setup 挂载 contenttemplate 的 API 与后台页面。
func (m *ContentTemplateModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupContentTemplateRoutes(p.API, m.Service)
	setupSiteTemplateBindingRoutes(p.API, m.SiteBindings)
	setupContentTemplatePages(p.AdminPages, m.Service, m.projects, m.sampleProductID, m.sampleArticleID, m.assignables, assignment.NewStore(p.DB))
}
