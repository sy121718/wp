package navigationhttp

import (
	"context"
	"errors"

	blockcontract "go_wp/internal/module/block/contract"
	buildcontract "go_wp/internal/module/build/contract"
	contentcontract "go_wp/internal/module/content/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationmcp "go_wp/internal/module/navigation/inbound/mcp"
	navigationmodel "go_wp/internal/module/navigation/model"
	navsource "go_wp/internal/module/navigation/outbound/source"
	navigationservice "go_wp/internal/module/navigation/service"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/pipeline"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	publish "go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"

	"gorm.io/gorm"
)

// init 登记本模块的构造配方：容器第一次取用导航能力时才真正构造。
func init() {
	wiring.Register[navigationcontract.NavigationService](navigationcontract.CapNavigationService, SetupNavigationRoutes)
}

// SetupNavigationRoutes 是导航模块唯一入口：构造服务与入口句柄、挂路由、注册工具，
// 再把写侧与译文写服务的端口接到别的模块提供的执行体上。
func SetupNavigationRoutes(caps *wiring.Caps) navigationcontract.NavigationService {
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	var svc navigationcontract.NavigationService = navigationservice.NewService(navigationmodel.NewModel(wiring.DB(caps)), projects)
	handle := NewHandle(svc)

	RegisterNavigationRoutes(wiring.AuthorizedAPI(caps).Group("/navigation"), handle)

	if tools, err := navigationmcp.Tools(svc, svc); err != nil {
		panic("导航工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(tools...); err != nil {
		panic("导航工具注册失败：" + err.Error())
	}

	// 菜单失效扇出是平台能力：平台提供，本模块只挂适配器。
	dispatcherSetter, ok := svc.(interface {
		SetMenuStaleDispatcher(navigationcontract.MenuStaleDispatcher)
	})
	if !ok {
		panic("导航模块未提供失效派发注入点（SetMenuStaleDispatcher）")
	}
	dispatcherSetter.SetMenuStaleDispatcher(pipeline.NewMenuStaleAdapter(
		wiring.Must[*publish.Fanout](caps, wiring.KeyPublishFanout)))

	// 后台页面组：页面与区块由别的模块提供，延迟到 Resolve 再挂。
	wiring.Require[pagecontract.PageService](caps, pagecontract.CapPageService,
		"导航后台页面组需要页面与区块服务", func(pages pagecontract.PageService) error {
			blocks, ok := wiring.Try[blockcontract.BlockService](caps, blockcontract.CapBlockService)
			if !ok {
				return errors.New("缺少 block.BlockService：导航后台页面组无法挂载")
			}
			SetupNavigationPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc, projects, pages, blocks)
			return nil
		})

	// 来源解析器：候选来自页面 / 内容 / 自动发布实例 / 区块，缺一个就退化为无来源候选。
	wiring.Opt[contentcontract.ContentService](caps, contentcontract.CapContentService,
		"导航来源候选（page/content/presentation/block）", func(contents contentcontract.ContentService) error {
			pages, ok := wiring.Try[pagecontract.PageService](caps, pagecontract.CapPageService)
			if !ok {
				return errors.New("缺少 page.PageService：导航来源解析器无法装配")
			}
			instances, ok := wiring.Try[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService)
			if !ok {
				return errors.New("缺少 presentation.PresentationService：导航来源解析器无法装配")
			}
			blocks, ok := wiring.Try[blockcontract.BlockService](caps, blockcontract.CapBlockService)
			if !ok {
				return errors.New("缺少 block.BlockService：导航来源解析器无法装配")
			}
			svc.SetSourceResolver(navsource.New(pages, contents, instances, blocks))
			return nil
		})

	// 写事务与译文写服务：页面 / 实例 / 构建各自是否实现同事务标记只有写事务语义能判断，
	// 适配放在导航模块内，装配层只把三份契约凑齐。
	wiring.Require[pagecontract.PageService](caps, pagecontract.CapPageService,
		"导航写事务与译文写服务需要 page / presentation / build", func(pages pagecontract.PageService) error {
			instances, ok := wiring.Try[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService)
			if !ok {
				return errors.New("缺少 presentation.PresentationService：导航写事务无法装配")
			}
			queue, ok := wiring.Try[buildcontract.BuildService](caps, buildcontract.CapBuildService)
			if !ok {
				return errors.New("缺少 build.BuildService：导航写事务无法装配")
			}
			if _, ok := pages.(pagecontract.PageMenuStalePort); !ok {
				return errors.New("页面模块未实现同事务菜单标记端口（PageMenuStalePort）")
			}
			if _, ok := pages.(navigationcontract.MenuItemStalePort); !ok {
				return errors.New("页面模块未实现同事务按菜单项标记（navigation 契约 MenuItemStalePort）")
			}
			if _, ok := instances.(presentationcontract.PresentationStalePort); !ok {
				return errors.New("自动发布实例模块未实现同事务菜单标记端口（PresentationStalePort）")
			}
			if _, ok := queue.(interface {
				EnqueueMenuStaleTx(ctx context.Context, tx *gorm.DB, projectID, kind string) (int64, error)
			}); !ok {
				return errors.New("构建模块未实现 menu_stale 同事务入队（MenuStaleEnqueuePort）")
			}

			setter, ok := svc.(interface {
				SetWritePorts(navigationservice.NavigationWriteDeps)
			})
			if !ok {
				return errors.New("导航模块未提供写端口注入点（SetWritePorts）")
			}
			setter.SetWritePorts(navigationservice.NewWriteDepsFromServices(pages, instances, queue))

			factory, ok := svc.(interface {
				NewTranslationWriterFor(navigationservice.TranslationWriterWiring) (*navigationservice.TranslationWriter, error)
			})
			if !ok {
				return errors.New("导航模块未提供译文写服务装配入口（NewTranslationWriterFor）")
			}
			contentWriter, werr := i18n.NewContentWriterDefault()
			if werr != nil {
				return errors.New("译文存储（i18n.ContentWriter）不可用：" + werr.Error())
			}
			writer, werr := factory.NewTranslationWriterFor(navigationservice.TranslationWriterWiring{
				Pages: pages, Instances: instances, Queue: queue, Content: contentWriter,
			})
			if werr != nil {
				return errors.New("构造导航译文写服务失败：" + werr.Error())
			}
			handle.SetTranslationWriteService(writer)
			return nil
		})

	caps.Provide(navigationcontract.CapNavigationService, svc)
	return svc
}

// RegisterNavigationRoutes 把导航端点挂到给定的路由组上：一个端点一种确定协议，
// 普通界面是标准表单，译文行是明确的 JSON 对象。装配入口与集成测试共用这一段。
func RegisterNavigationRoutes(g *mw.RouteGroup, handle *Handle) {
	if g == nil || handle == nil {
		panic("导航路由注册缺少路由组或入口句柄（装配缺陷）")
	}
	g.POST("/create", pageview.HTMLFragment, handle.Create)
	g.POST("/update", pageview.HTMLFragment, handle.Update)
	g.POST("/move", pageview.HTMLFragment, handle.Move)
	g.POST("/sources", pageview.HTMLFragment, handle.CreateFromSource)
	g.POST("/translations", pageview.HTMLFragment, handle.UpdateTranslations)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.POST("/delete", pageview.HTMLFragment, handle.Delete)
	g.POST("/delete-bulk", pageview.HTMLFragment, handle.DeleteBulk)
}
