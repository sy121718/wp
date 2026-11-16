package blockhttp

import (
	"context"
	"errors"

	"go_wp/internal/builder/extensions/presets"
	"go_wp/internal/middleware/builtin"
	aicontract "go_wp/internal/module/ai/contract"
	blockcontract "go_wp/internal/module/block/contract"
	blockmcp "go_wp/internal/module/block/inbound/mcp"
	blockmodel "go_wp/internal/module/block/model"
	blockservice "go_wp/internal/module/block/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/mcp"
	"go_wp/pkg/wiring"
)

// init 登记本模块的构造配方：容器第一次取用区块能力时才真正构造。
func init() {
	wiring.Register[blockcontract.BlockService](blockcontract.CapBlockService, SetupBlockRoutes)
}

// SetupBlockRoutes 是区块模块唯一入口：构造服务、挂 API 与后台页面、注册工具，
// 再把受控预设、失效传播与引用检查三个注入点接上别的模块提供的执行体。
func SetupBlockRoutes(caps *wiring.Caps) blockcontract.BlockService {
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	var svc blockcontract.BlockService = blockservice.NewService(blockmodel.NewBlockModel(wiring.DB(caps)), projects)
	h := &Handle{svc: svc}

	g := wiring.AuthorizedAPI(caps).Group("/block", builtin.SessionAuthMiddleware())
	g.GET("/list", h.List)
	g.GET("/detail", h.Detail)
	g.POST("/create", h.Create)
	g.POST("/update", h.Update)
	g.POST("/delete", h.Delete)

	g.POST("/bulk-delete", h.BulkDelete)
	g.POST("/clone", h.CloneAST)

	// 受控预设由构建期扩展提供：区块服务只认解析器接口。
	presetSetter, ok := svc.(interface {
		SetPresetResolver(blockcontract.PresetResolver)
	})
	if !ok {
		panic("区块模块未实现受控预设解析器注入")
	}
	presetSetter.SetPresetResolver(presets.BusinessPresetRegistry{})

	if tools, err := blockmcp.QueryTools(svc); err != nil {
		panic("全局块工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(tools...); err != nil {
		panic("全局块工具注册失败：" + err.Error())
	}
	if tools, err := blockmcp.WriteTools(svc, svc, wiring.Must[mcp.IdempotencyStore](caps, aicontract.CapIdempotencyStore)); err != nil {
		panic("全局块写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(tools...); err != nil {
		panic("全局块写工具注册失败：" + err.Error())
	}

	// 后台页面组：页面服务由别的模块提供，延迟到 Resolve 再挂。
	wiring.Require[pagecontract.PageService](caps, pagecontract.CapPageService,
		"区块后台页面组需要页面服务", func(pages pagecontract.PageService) error {
			SetupBlockPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc, projects, pages)
			return nil
		})

	// 块的失效传播只在页面侧实现（双向环的一半），这里把自己的注入点接过去。
	staleWired := false
	wiring.Require[pagecontract.PageService](caps, pagecontract.CapPageService,
		"区块失效传播需要页面的块失效入口", func(pages pagecontract.PageService) error {
			port, ok := pages.(interface {
				PropagateBlockStale(ctx context.Context, blockID string) error
			})
			if !ok {
				return errors.New("页面模块未提供块失效传播入口（PropagateBlockStale）")
			}
			setter, ok := svc.(interface {
				SetStalePropagator(func(ctx context.Context, blockID string) error)
			})
			if !ok {
				return errors.New("block 模块未提供 stale 传播注入点（SetStalePropagator）")
			}
			setter.SetStalePropagator(port.PropagateBlockStale)
			staleWired = true
			return nil
		})

	// 引用检查需要页面 / 模板 / 实例 / 工程四份契约；齐了才做装配自检。
	wiring.Require[contenttemplatecontract.ContentTemplateService](caps, contenttemplatecontract.CapContentTemplateService,
		"区块引用检查需要页面 / 内容模板 / 自动发布实例 / 工程", func(templates contenttemplatecontract.ContentTemplateService) error {
			pages, ok := wiring.Try[pagecontract.PageService](caps, pagecontract.CapPageService)
			if !ok {
				return errors.New("缺少 page.PageService：区块引用检查无法装配")
			}
			instances, ok := wiring.Try[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService)
			if !ok {
				return errors.New("缺少 presentation.PresentationService：区块引用检查无法装配")
			}
			setter, ok := svc.(interface {
				SetReferenceSources(pagecontract.PageService, contenttemplatecontract.ContentTemplateService,
					presentationcontract.PresentationService, projectcontract.ProjectService)
			})
			if !ok {
				return errors.New("block 模块未提供引用源注入点（SetReferenceSources）")
			}
			setter.SetReferenceSources(pages, templates, instances, projects)
			if !staleWired {
				return errors.New("区块失效传播未接入：stale 传播器为空")
			}
			wired, ok := svc.(interface{ RequireWiring() })
			if !ok {
				return errors.New("block 模块未提供装配自检入口（RequireWiring）")
			}
			wired.RequireWiring()
			return nil
		})

	caps.Provide(blockcontract.CapBlockService, svc)
	return svc
}
