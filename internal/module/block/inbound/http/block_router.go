package blockhttp

import (
	"context"
	"net/http"

	"go_wp/internal/builder/extensions/presets"
	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	blockmcp "go_wp/internal/module/block/inbound/mcp"
	blockservice "go_wp/internal/module/block/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// setupBlockRoutes 挂区块端点：服务由应用启动层构造（库表、工程与受控预设都在
// 构造函数里给齐）。失效传播、引用检查与装配自检仍由启动层按页面模块就位后回填。
// 它只由 BlockModule.Setup 调用。
func setupBlockRoutes(api *mw.RouteGroup, svc blockcontract.BlockService) {
	if api == nil || svc == nil {
		return
	}
	h := &Handle{svc: svc}
	g := api.Group("/block", builtin.SessionAuthMiddleware())
	g.GET("/list", h.List)
	g.GET("/detail", h.Detail)
	g.POST("/create", h.Create)
	g.POST("/update", h.Update)
	g.POST("/delete", h.Delete)

	g.POST("/bulk-delete", h.BulkDelete)
	g.POST("/clone", h.CloneAST)
}

// setupBlockPages 挂区块后台页面；它只由 BlockModule.Setup 调用。
func setupBlockPages(adminPages *web.Router, blocks blockcontract.BlockService,
	projects projectcontract.ProjectReader, pages ...BlockPagePort) {
	if adminPages == nil {
		return
	}
	h := NewBlockPageHandle(blocks, projects, pages...)

	adminPages.GET("/blocks",
		mw.PageAuthz("/api/block/list"),
		h.BlocksList).Name("admin.block.blocks")

	adminPages.GET("/blocks/new",
		builtin.CasbinMiddlewareForPathAs("/api/block/create", http.MethodPost),
		h.BlocksNewPage).Name("admin.block.blocksNew")

	adminPages.GET("/blocks/edit", mw.PageAuthz("/api/block/list"), h.BlocksEditPage).Name("admin.block.blocksEdit")

	adminPages.POST("/blocks/edit", builtin.CasbinMiddlewareForPath("/api/block/update"),
		pageview.HTMLFragment, h.BlockEditSave).Name("admin.block.blocksEditSave")

	adminPages.GET("/blocks/stale/drawer",
		builtin.CasbinMiddlewareForPath("/api/block/list"),
		h.BlocksStaleDrawer).Name("admin.block.blocksStaleDrawer")

	adminPages.POST("/blocks/save-content", builtin.CasbinMiddlewareForPath("/api/block/update"), h.SaveBlockContent).Name("admin.block.blocksSaveContent")
}

// RegisterBlockTools 注册全局块工具（读 + 写）。
func RegisterBlockTools(tools *mcp.Registry, idem mcp.IdempotencyStore, svc blockcontract.BlockService) {
	if tools == nil || idem == nil || svc == nil {
		return
	}
	queryTools, err := blockmcp.QueryTools(svc)
	if err != nil {
		panic("全局块工具装配失败：" + err.Error())
	}
	if err := tools.RegisterAll(queryTools...); err != nil {
		panic("全局块工具注册失败：" + err.Error())
	}
	writeTools, err := blockmcp.WriteTools(svc, svc, idem)
	if err != nil {
		panic("全局块写工具装配失败：" + err.Error())
	}
	if err := tools.RegisterAll(writeTools...); err != nil {
		panic("全局块写工具注册失败：" + err.Error())
	}
}

// BusinessPresetResolver 交出构建期受控预设解析器：区块服务只认 blockcontract.PresetResolver。
func BusinessPresetResolver() blockcontract.PresetResolver {
	return presets.BusinessPresetRegistry{}
}

// BlockDeps 是 block 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type BlockDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Pages            BlockPagePort
	StalePropagator  func(ctx context.Context, blockID string) error
	ReferenceSources *blockservice.BlockReferenceSources
}

// BlockModule 是 block 模块的装配结果：Service 供其他模块共享。
type BlockModule struct {
	projects projectcontract.ProjectReader
	Service  *blockservice.Service

	platform *platform.Platform
	pages    BlockPagePort
}

// NewBlockModule 构造 block 服务；本模块 Model 全部由 blockservice.NewService 组合。
func NewBlockModule(d BlockDeps) *BlockModule {
	return &BlockModule{
		Service:  blockservice.NewService(d.Platform.DB, d.Projects, BusinessPresetResolver()),
		platform: d.Platform, projects: d.Projects,
		pages: d.Pages,
	}
}

// Link 接齐块的失效传播与引用反查；由组合根在 page/presentation 就位后调用。
func (m *BlockModule) Link(d BlockDeps) {
	if d.Pages != nil {
		m.pages = d.Pages
	}
	if d.ReferenceSources != nil && d.ReferenceSources.Projects == nil && m.platform != nil {
		d.ReferenceSources.Projects = m.projects
	}
	m.Service.Link(blockservice.BlockLinkDeps{
		StalePropagator:  d.StalePropagator,
		ReferenceSources: d.ReferenceSources,
	})
	m.Service.RequireWiring()
}

// Setup 挂载 block 的 API 端点与后台页面。
func (m *BlockModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupBlockRoutes(p.API, m.Service)
	setupBlockPages(p.AdminPages, m.Service, m.projects, m.pages)
	if p.Tools != nil {
		m.RegisterTools(p.Tools, p.Idem)
	}
}

// RegisterTools 把 block 的 MCP 工具注册到应用工具表。
func (m *BlockModule) RegisterTools(tools *mcp.Registry, idem mcp.IdempotencyStore) {
	RegisterBlockTools(tools, idem, m.Service)
}
