package contenttemplatehttp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/builder/core"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// setupContentTemplateRoutes 挂内容模板 API：服务由应用启动层构造后传入。
// 失效注入、主题设置候选与影响面注入也在启动层显式完成，模块内不再取容器。
// 它只由 ContentTemplateModule.Setup 调用。
func setupContentTemplateRoutes(api *mw.RouteGroup, svc contenttemplatecontract.ContentTemplateService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/contenttemplate")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)

	g.POST("/activate", pageview.HTMLFragment, handle.Activate)
	g.POST("/delete", pageview.HTMLFragment, handle.Delete)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
}

// setupContentTemplatePages 挂内容模板后台页面；它只由 ContentTemplateModule.Setup 调用。
func setupContentTemplatePages(adminPages *gin.RouterGroup,
	templates contenttemplatecontract.ContentTemplateService,
	projects projectcontract.ProjectLister, products productcontract.ProductService,
	contents contentcontract.ContentService, assignables assignment.Directory, db *gorm.DB) {
	if adminPages == nil {
		return
	}
	pageHandle := NewContentTemplatePageHandle(templates, projects, products, contents)
	pageHandle.assignments = assignment.NewStore(db)
	pageHandle.assignables = assignables
	writeHandle := NewHandle(templates)

	adminPages.GET("/content-templates",
		mw.PageAuthz("/api/contenttemplate/list"),
		pageHandle.ContentTemplatesPage)

	adminPages.GET("/my/content-templates",
		mw.PageAuthz("/admin/my/content-templates"),
		pageHandle.MyContentTemplatesPage)

	adminPages.GET("/content-templates/new",
		mw.PageAuthzAs("/api/contenttemplate/create", http.MethodPost),
		pageHandle.ContentTemplateNewPage)

	adminPages.GET("/content-templates/assign-form",
		builtin.CasbinMiddlewareForPathAs("/admin/content-templates/assign", http.MethodPost),
		pageHandle.ContentTemplateAssignForm)

	adminPages.POST("/content-templates/assign",
		builtin.CasbinMiddlewareForPath("/admin/content-templates/assign"),
		pageview.HTMLFragment, pageHandle.ContentTemplateAssignSave)

	adminPages.POST("/content-templates/conditions",
		builtin.CasbinMiddlewareForPath("/api/contenttemplate/update"),
		pageview.HTMLFragment, writeHandle.UpdateConditionsForm)

	adminPages.GET("/content-templates/edit", mw.PageAuthz("/api/contenttemplate/list"), pageHandle.ContentTemplateEditPage)

	// 统一模板中心的后台创建入口与既有文章详情模板创建入口，均复用 API 创建权限点。
	adminPages.POST("/content-templates/create",
		builtin.CasbinMiddlewareForPath("/api/contenttemplate/create"),
		writeHandle.CreateTemplate)
	adminPages.POST("/content-templates/create-article",
		builtin.CasbinMiddlewareForPath("/api/contenttemplate/create"),
		writeHandle.CreateArticleTemplate)
}

// ContentTemplateDeps 是 contenttemplate 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type ContentTemplateDeps struct {
	Core *appcore.Core

	Entities    core.EntitySourceRegistry
	Invalidator contenttemplateservice.DependencyInvalidator
	Pages       contenttemplateservice.ImpactPageReader
	Instances   presentationcontract.TemplateImpactReader
	Products    productcontract.ProductService
	Contents    contentcontract.ContentService
	Assignables assignment.Directory
}

// ContentTemplateModule 是 contenttemplate 模块的装配结果。
type ContentTemplateModule struct {
	Service *contenttemplateservice.Service

	core        *appcore.Core
	products    productcontract.ProductService
	contents    contentcontract.ContentService
	assignables assignment.Directory
}

// NewContentTemplateModule 构造 contenttemplate 服务。
func NewContentTemplateModule(d ContentTemplateDeps) *ContentTemplateModule {
	return &ContentTemplateModule{
		Service:     contenttemplateservice.NewService(d.Core.DB, d.Core.Projects, d.Entities),
		core:        d.Core,
		products:    d.Products,
		contents:    d.Contents,
		assignables: d.Assignables,
	}
}

// Link 接齐 contenttemplate 的晚接端口与页面读口。
func (m *ContentTemplateModule) Link(d ContentTemplateDeps) {
	if d.Products != nil {
		m.products = d.Products
	}
	if d.Contents != nil {
		m.contents = d.Contents
	}
	if d.Assignables != nil {
		m.assignables = d.Assignables
	}
	m.Service.Link(contenttemplateservice.ContentTemplateLinkDeps{
		Invalidator: d.Invalidator,
		Pages:       d.Pages,
		Instances:   d.Instances,
	})
}

// Setup 挂载 contenttemplate 的 API 与后台页面。
func (m *ContentTemplateModule) Setup() {
	if m == nil || m.core == nil || m.core.Platform == nil {
		return
	}
	p := m.core.Platform
	setupContentTemplateRoutes(p.API, m.Service)
	setupContentTemplatePages(p.AdminPages, m.Service, m.core.Projects, m.products, m.contents, m.assignables, p.DB)
}
