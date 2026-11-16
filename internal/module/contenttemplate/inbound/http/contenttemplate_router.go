package contenttemplatehttp

import (
	"errors"

	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	ctports "go_wp/internal/module/contenttemplate/outbound/ports"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"
)

// init 登记本模块的构造配方：容器第一次取用模板能力时才真正构造。
func init() {
	wiring.Register[contenttemplatecontract.ContentTemplateService](
		contenttemplatecontract.CapContentTemplateService, SetupContentTemplateRoutes)
}

// SetupContentTemplateRoutes 是内容模板模块唯一入口：构造服务、交出结构模板文档端口、
// 挂路由与后台页面，再把失效注入、影响面注入与主题设置候选接到别的模块上。
func SetupContentTemplateRoutes(caps *wiring.Caps) contenttemplatecontract.ContentTemplateService {
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)
	entities := wiring.Must[core.EntitySourceRegistry](caps, contentcontract.CapEntitySourceRegistry)

	var svc contenttemplatecontract.ContentTemplateService = contenttemplateservice.NewService(contenttemplatemodel.NewModel(wiring.DB(caps)), projects, entities)
	handle := NewHandle(svc)

	g := wiring.AuthorizedAPI(caps).Group("/contenttemplate")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)

	g.POST("/activate", pageview.HTMLFragment, handle.Activate)
	g.POST("/delete", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderPage), handle.Delete)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)

	// 模板变更的依赖失效走平台扇出：标记引用该模板的页面与实例待重建。
	if setter, ok := svc.(interface {
		SetInvalidator(contenttemplateservice.DependencyInvalidator)
	}); ok {
		setter.SetInvalidator(ctports.NewDependencyInvalidator(wiring.Must[*publish.Fanout](caps, wiring.KeyPublishFanout)))
	} else {
		logger.Scene("init").Warn("contenttemplate 未提供失效注入点（SetInvalidator）：模板变更不会触发产物重建")
	}

	// 主题设置页的「选结构模板」下拉：工程模块提供注入点，缺了只是少一组候选。
	if setter, ok := projects.(interface {
		SetStructureTemplateOptionsPort(projectcontract.StructureTemplateOptionsPort)
	}); ok {
		setter.SetStructureTemplateOptionsPort(ctports.NewStructureTemplateOptions(svc))
	} else {
		logger.Scene("init").Warn("project 模块未提供结构模板候选注入点（SetStructureTemplateOptionsPort）：主题设置页的「选结构模板」下拉将只有「不绑定」")
	}

	// 影响面与删除保护：页面侧必需，实例侧可选 —— 缺失时退化为只查本模块表与外键。
	wiring.Opt[pagecontract.PageService](caps, pagecontract.CapPageService,
		"模板影响面与删除保护（page / presentation）", func(pages pagecontract.PageService) error {
			setter, ok := svc.(interface {
				SetImpactSources(pagecontract.PageService, presentationcontract.TemplateImpactReader)
			})
			if !ok {
				return errors.New("contenttemplate 未提供影响面注入点（SetImpactSources）：模板影响面与删除保护退化为仅查本模块表与实例外键")
			}
			var impact presentationcontract.TemplateImpactReader
			if instances, ok := wiring.Try[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService); ok {
				if reader, rok := instances.(presentationcontract.TemplateImpactReader); rok {
					impact = reader
				} else {
					logger.Scene("init").Warn("presentation 未实现模板影响面读口（TemplateImpactReader）：实例侧引用不参与影响面")
				}
			}
			setter.SetImpactSources(pages, impact)
			return nil
		})

	// 后台页面组：商品与内容由别的模块提供，延迟到 Resolve 再挂。
	wiring.Require[productcontract.ProductService](caps, productcontract.CapProductService,
		"内容模板后台页面组需要商品与内容服务", func(products productcontract.ProductService) error {
			contents, ok := wiring.Try[contentcontract.ContentService](caps, contentcontract.CapContentService)
			if !ok {
				return errors.New("缺少 content.ContentService：内容模板后台页面组无法挂载")
			}
			SetupContentTemplatePages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc, projects, products, contents)
			return nil
		})

	caps.Provide(contenttemplatecontract.CapContentTemplateService, svc)
	// 页面构建按这个端口把 header / footer 模板解析成文档。
	caps.Provide(contenttemplatecontract.CapStructureTemplatePort, ctports.NewStructureTemplate(svc))
	return svc
}
