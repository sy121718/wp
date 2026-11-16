package contenthttp

import (
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"go_wp/internal/middleware/builtin"

	aicontract "go_wp/internal/module/ai/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentmcp "go_wp/internal/module/content/inbound/mcp"
	contentmodel "go_wp/internal/module/content/model"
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
	"go_wp/pkg/publish"
	"go_wp/pkg/wiring"
)

// 集合源与实体源注册表由内容模块创建并交出：内容、商品各自往里登记，
// 页面与自动发布按同一份注册表解析。它们是这份配置的另外两个出口，
// 因此取用时先确保内容服务已构造。
func init() {
	wiring.Register[contentcontract.ContentService](contentcontract.CapContentService, SetupContentRoutes)
	wiring.Register[core.CollectionRegistry](contentcontract.CapCollectionRegistry, func(c *wiring.Caps) core.CollectionRegistry {
		wiring.Must[contentcontract.ContentService](c, contentcontract.CapContentService)
		v, ok := c.Get(contentcontract.CapCollectionRegistry)
		if !ok {
			panic("内容模块未交出集合源注册表（装配缺陷）")
		}
		return v.(core.CollectionRegistry)
	})
	wiring.Register[core.EntitySourceRegistry](contentcontract.CapEntitySourceRegistry, func(c *wiring.Caps) core.EntitySourceRegistry {
		wiring.Must[contentcontract.ContentService](c, contentcontract.CapContentService)
		v, ok := c.Get(contentcontract.CapEntitySourceRegistry)
		if !ok {
			panic("内容模块未交出实体源注册表（装配缺陷）")
		}
		return v.(core.EntitySourceRegistry)
	})
}

// SetupContentRoutes 构造内容服务、交出两个构建期注册表、挂 API / 后台页面 /
// 访客检索三类路由，并注册内容工具。
func SetupContentRoutes(caps *wiring.Caps) contentcontract.ContentService {
	db := wiring.DB(caps)
	collections := core.NewCollectionRegistry()
	entities := core.NewEntitySourceRegistry()

	concrete := contentservice.NewService(contentmodel.NewModel(db))
	concrete.SetContentStore(i18n.NewDBContentStore(db))
	var svc contentcontract.ContentService = concrete
	handle := NewHandle(svc)
	handle.SetCollectionSchemas(collections)

	g := wiring.AuthorizedAPI(caps).Group("/content")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.GET("/collections", handle.Collections)
	g.POST("/delete", handle.Delete)

	provider, ok := svc.(core.CollectionSourceProvider)
	if !ok {
		panic("内容模块未实现集合源契约（CollectionResolver + CollectionSchemaProvider）")
	}
	if err := collections.Register(provider); err != nil {
		panic("内容集合源注册失败: " + err.Error())
	}
	if err := svc.RegisterEntityTypes(entities); err != nil {
		panic("实体类型注册失败: " + err.Error())
	}
	caps.Provide(contentcontract.CapCollectionRegistry, collections)
	caps.Provide(contentcontract.CapEntitySourceRegistry, entities)

	// 内容变更的依赖失效走平台扇出：标记引用它的页面与实例待重建。
	svc.SetDependencyInvalidator(wiring.Must[*publish.Fanout](caps, wiring.KeyPublishFanout))

	writer, ok := svc.(contentmcp.ContentWriter)
	if !ok {
		panic("内容模块未实现写工具所需的三个方法（Create / Update / Delete），装配缺陷")
	}
	reader, ok := svc.(contentmcp.ContentReader)
	if !ok {
		panic("内容模块未实现 content_get 所需的 Get，装配缺陷")
	}
	if tools, err := contentmcp.Tools(writer, reader, wiring.Must[mcp.IdempotencyStore](caps, aicontract.CapIdempotencyStore)); err != nil {
		panic("内容模块工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(tools...); err != nil {
		panic("内容工具注册失败：" + err.Error())
	}

	// 访客检索：文章 + 商品 + 已发布实体索引合并成一份结果，缺一个就不挂这条入口。
	wiring.Require[productcontract.ProductService](caps, productcontract.CapProductService,
		"站内检索需要商品检索端口与已发布实体索引", func(products productcontract.ProductService) error {
			productSearch, ok := products.(productcontract.SearchPort)
			if !ok {
				return errors.New("商品模块未实现检索端口（SearchPort）")
			}
			index, ok := wiring.Try[presentationcontract.PublishedEntityIndex](caps, presentationcontract.CapPresentationService)
			if !ok {
				return errors.New("自动发布模块未实现公开实体索引（PublishedEntityIndex）")
			}
			search, ok := svc.(contentcontract.SearchPort)
			if !ok {
				return errors.New("内容模块未实现检索端口（SearchPort）")
			}
			SetupContentPublicRoutes(wiring.RouteRegistry(caps), wiring.Router(caps),
				contentservice.NewPublicSearchService(search, productSearch, index))
			return nil
		})

	// 后台页面组：工程 / 模板 / 页面 / 实例四份契约齐了才挂。
	wiring.Require[projectcontract.ProjectService](caps, projectcontract.CapProjectService,
		"内容后台页面组需要工程 / 内容模板 / 页面 / 自动发布实例", func(projects projectcontract.ProjectService) error {
			templates, ok := wiring.Try[contenttemplatecontract.ContentTemplateService](caps, contenttemplatecontract.CapContentTemplateService)
			if !ok {
				return errors.New("缺少 contenttemplate.ContentTemplateService：内容后台页面组无法挂载")
			}
			pages, ok := wiring.Try[pagecontract.PageService](caps, pagecontract.CapPageService)
			if !ok {
				return errors.New("缺少 page.PageService：内容后台页面组无法挂载")
			}
			instances, ok := wiring.Try[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService)
			if !ok {
				return errors.New("缺少 presentation.PresentationService：内容后台页面组无法挂载")
			}
			SetupContentPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc, projects, templates, pages, instances)
			return nil
		})

	caps.Provide(contentcontract.CapContentService, svc)
	return svc
}

func SetupContentPublicRoutes(reg *mw.Registry, router *gin.Engine, reader contentcontract.PublicSearchReader) {
	mw.NewRouteGroupIn(reg, router.Group("")).GET("/api/site/search", builtin.RequestRateLimitMiddleware(90, time.Minute), NewContentPublicHandle(reader).Search)
}
