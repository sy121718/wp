package contenttemplatehttp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/builder/core"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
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
	projects projectcontract.ProjectService, products productcontract.ProductService,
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

	adminPages.GET("/content-templates/edit", mw.PageAuthz("/api/contenttemplate/list"), pageHandle.ContentTemplateEditPage)

	// 文章详情模板的后台创建入口：页面写端点复用 API 创建权限点。
	adminPages.POST("/content-templates/create-article",
		builtin.CasbinMiddlewareForPath("/api/contenttemplate/create"),
		writeHandle.CreateArticleTemplate)
}

// ContentTemplateConfig 是 contenttemplate 模块构造自身所需的依赖。
type ContentTemplateConfig struct {
	DB *gorm.DB

	Projects projectcontract.ProjectService
	Entities core.EntitySourceRegistry
}

// ContentTemplateModule 是 contenttemplate 模块的装配结果。
type ContentTemplateModule struct {
	Service *contenttemplateservice.Service
}

// NewContentTemplateModule 构造 contenttemplate 服务。
func NewContentTemplateModule(c ContentTemplateConfig) *ContentTemplateModule {
	return &ContentTemplateModule{
		Service: contenttemplateservice.NewService(c.DB, c.Projects, c.Entities),
	}
}

// Link 接齐 contenttemplate 的晚接端口。
func (m *ContentTemplateModule) Link(d contenttemplateservice.ContentTemplateLinkDeps) {
	m.Service.Link(d)
}

// ContentTemplateSetupDeps 是挂载 contenttemplate 入口时需要的平台句柄。
type ContentTemplateSetupDeps struct {
	*platform.Platform

	Projects    projectcontract.ProjectService
	Products    productcontract.ProductService
	Contents    contentcontract.ContentService
	Assignables assignment.Directory
}

// Setup 挂载 contenttemplate 的 API 与后台页面。
func (m *ContentTemplateModule) Setup(d ContentTemplateSetupDeps) {
	setupContentTemplateRoutes(d.API, m.Service)
	setupContentTemplatePages(d.AdminPages, m.Service, d.Projects, d.Products, d.Contents, d.Assignables, d.DB)
}
