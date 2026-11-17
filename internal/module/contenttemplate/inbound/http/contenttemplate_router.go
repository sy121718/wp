package contenttemplatehttp

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// SetupContentTemplateRoutes 挂内容模板 API：服务由应用启动层构造后传入。
// 失效注入、主题设置候选与影响面注入也在启动层显式完成，模块内不再取容器。
func SetupContentTemplateRoutes(api *mw.RouteGroup, svc contenttemplatecontract.ContentTemplateService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/contenttemplate")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)

	g.POST("/activate", pageview.HTMLFragment, handle.Activate)
	g.POST("/delete", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderPage), handle.Delete)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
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

// ContentTemplateLinkDeps 是 contenttemplate 模块的晚接依赖。
type ContentTemplateLinkDeps struct {
	Invalidator contenttemplateservice.DependencyInvalidator
	Pages       pagecontract.PageService
	Instances   presentationcontract.TemplateImpactReader
}

// Link 接齐 contenttemplate 的晚接端口。
func (m *ContentTemplateModule) Link(d ContentTemplateLinkDeps) {
	if d.Invalidator != nil {
		m.Service.SetInvalidator(d.Invalidator)
	}
	if d.Pages != nil && d.Instances != nil {
		m.Service.SetImpactSources(d.Pages, d.Instances)
	}
}

// ContentTemplateSetupDeps 是挂载 contenttemplate 入口时需要的平台句柄。
type ContentTemplateSetupDeps struct {
	API        *mw.RouteGroup
	Registry   *mw.Registry
	AdminPages *gin.RouterGroup
	Projects   projectcontract.ProjectService
	Products   productcontract.ProductService
	Contents   contentcontract.ContentService
}

// Setup 挂载 contenttemplate 的 API 与后台页面。
func (m *ContentTemplateModule) Setup(d ContentTemplateSetupDeps) {
	SetupContentTemplateRoutes(d.API, m.Service)
	SetupContentTemplatePages(d.Registry, d.AdminPages, m.Service, d.Projects, d.Products, d.Contents)
}
