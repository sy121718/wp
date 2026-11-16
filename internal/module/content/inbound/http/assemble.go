package contenthttp

import (
	"errors"

	aicontract "go_wp/internal/module/ai/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentmcp "go_wp/internal/module/content/inbound/mcp"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/mcp"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/wiring"
)

// Assemble 是 content 模块的装配入口：构造服务、交出两个构建期注册表、挂 API /
// 后台页面 / 访客检索三类路由，并注册内容工具。
func Assemble(caps *wiring.Caps) {
	db := wiring.DB(caps)

	// 两个注册表是构建期的平台共享对象：内容模块造它们并交出，
	// 页面、自动发布、商品各自往里登记自己的集合源与实体类型。
	collections := core.NewCollectionRegistry()
	entities := core.NewEntitySourceRegistry()

	svc := SetupContentRoutes(wiring.AuthorizedAPI(caps), db, collections)
	caps.Provide(contentcontract.CapContentService, svc)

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
}
