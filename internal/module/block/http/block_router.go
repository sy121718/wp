package blockhttp

import (
	"context"
	"errors"
	"net/http"

	"go_wp/internal/builder/extensions/presets"
	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	blockservice "go_wp/internal/module/block/service"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// setupBlockRoutes 挂区块端点：服务由应用启动层构造（库表、工程与受控预设都在
// 构造函数里给齐）。失效传播、引用检查与装配自检仍由启动层按页面模块就位后回填。
// 它只由 BlockModule.Setup 调用。
func setupBlockRoutes(api *web.Router, svc *blockservice.Service) {
	if api == nil || svc == nil {
		return
	}
	h := NewHandle(svc, nil)
	g := api.Group("/block", mw.SessionAuthMiddleware()).Scene(blockErrScene)
	g.JSON().GET("/list", h.List)
	g.JSON().GET("/detail", h.Detail)
	g.Fragment().POST("/create", h.Create)
	g.POST("/update", h.Update)
	g.POST("/delete", h.Delete)

	g.POST("/bulk-delete", h.BulkDelete)
	g.JSON().POST("/clone", h.CloneAST)
}

// setupBlockPages 挂区块后台页面；它只由 BlockModule.Setup 调用。
func setupBlockPages(adminPages *web.Router, blocks *blockservice.Service,
	projects projectcontract.ProjectReader,
	countBlockRefs func(ctx context.Context, projectID string, blockIDs []string) (map[string]int64, error),
	listStalePages func(ctx context.Context, limit int) (*StalePageSummary, error)) {
	if adminPages == nil {
		return
	}
	adminPages = adminPages.Scene(blockErrScene)
	h := NewHandle(blocks, projects, BlockPageCallbacks{
		CountBlockReferences: countBlockRefs,
		ListStalePages:       listStalePages,
	})

	adminPages.GET("/blocks",
		mw.PageAuthz("/api/block/list"),
		h.BlocksList).Name("admin.block.blocks")

	adminPages.GET("/blocks/new",
		mw.CasbinMiddlewareForPathAs("/api/block/create", http.MethodPost),
		h.BlocksNewPage).Name("admin.block.blocksNew")

	adminPages.GET("/blocks/edit", mw.PageAuthz("/api/block/list"), h.BlocksEditPage).Name("admin.block.blocksEdit")

	adminPages.POST("/blocks/edit", mw.CasbinMiddlewareForPath("/api/block/update"),
		h.BlockEditSave).Name("admin.block.blocksEditSave")

	adminPages.GET("/blocks/stale/drawer", web.NoStore,
		mw.CasbinMiddlewareForPath("/api/block/list"),
		h.BlocksStaleDrawer).Fragment(StalePagesDrawerTemplate).Name("admin.block.blocksStaleDrawer")

	adminPages.Fragment().POST("/blocks/save-content", mw.CasbinMiddlewareForPath("/api/block/update"), h.SaveBlockContent).Name("admin.block.blocksSaveContent")
}

// BusinessPresetResolver 交出构建期受控预设解析器：区块服务只认 blockcontract.PresetResolver，
// 并在此边界把底层 presets.ErrPresetUnavailable 映射为模块业务错误（400）。
func BusinessPresetResolver() blockcontract.PresetResolver {
	return businessPresetResolver{inner: presets.BusinessPresetRegistry{}}
}

type businessPresetResolver struct {
	inner presets.BusinessPresetRegistry
}

func (r businessPresetResolver) ResolvePreset(ctx context.Context, key string, version int) (json.RawMessage, error) {
	doc, err := r.inner.ResolvePreset(ctx, key, version)
	if err != nil {
		if errors.Is(err, presets.ErrPresetUnavailable) {
			return nil, blockcontract.ErrPresetUnavailable
		}
		return nil, err
	}
	return doc, nil
}

// BlockDeps 是 block 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type BlockDeps struct {
	DocumentRecorders []blockcontract.DocumentRecorder
	Platform          *platform.Platform
	Projects          projectcontract.ProjectReader

	CountBlockReferences func(ctx context.Context, projectID string, blockIDs []string) (map[string]int64, error) `wire:",optional"`
	ListStalePages       func(ctx context.Context, limit int) (*StalePageSummary, error)
	StalePropagator      func(ctx context.Context, blockID string) error
	ReferenceSources     *blockservice.BlockReferenceSources
}

// BlockModule 是 block 模块的装配结果：Service 供其他模块共享。
type BlockModule struct {
	projects projectcontract.ProjectReader
	Service  *blockservice.Service

	platform       *platform.Platform
	countBlockRefs func(ctx context.Context, projectID string, blockIDs []string) (map[string]int64, error)
	listStalePages func(ctx context.Context, limit int) (*StalePageSummary, error)
}

// NewBlockModule 构造 block 服务；本模块 Model 全部由 blockservice.NewService 组合。
func NewBlockModule(d BlockDeps) *BlockModule {
	return &BlockModule{
		Service:        blockservice.NewService(d.Platform.DB, d.Projects, BusinessPresetResolver()),
		platform:       d.Platform,
		projects:       d.Projects,
		countBlockRefs: d.CountBlockReferences,
		listStalePages: d.ListStalePages,
	}
}

// Link 接齐块的失效传播与引用反查；由组合根在 page/presentation 就位后调用。
func (m *BlockModule) Link(d BlockDeps) {
	if d.CountBlockReferences != nil {
		m.countBlockRefs = d.CountBlockReferences
	}
	if d.ListStalePages != nil {
		m.listStalePages = d.ListStalePages
	}
	if d.ReferenceSources != nil && d.ReferenceSources.Projects == nil && m.platform != nil {
		d.ReferenceSources.Projects = m.projects
	}
	m.Service.Link(blockservice.BlockLinkDeps{
		DocumentRecorders: d.DocumentRecorders,
		StalePropagator:   d.StalePropagator,
		ReferenceSources:  d.ReferenceSources,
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
	setupBlockOpenAPI(p.OpenAPI, m.Service)
	setupBlockPages(p.AdminPages, m.Service, m.projects, m.countBlockRefs, m.listStalePages)
}

func setupBlockOpenAPI(api *web.Router, svc blockOpenAPIStore) {
	if api == nil || svc == nil {
		return
	}
	h := &blockOpenAPIHandle{svc: svc}
	g := api.Group("/blocks")
	g.GET("", h.ListBlocks).OpenAPI(web.APIMeta{Domain: "blocks", ActingAs: []web.APITarget{{Path: "/api/block/list", Method: "GET"}}, Summary: "列出工程可复用区块", Query: blockdto.ListReq{}, Resp: []blockdto.BlockResp{}})
	g.GET("/{id}", h.GetBlock).OpenAPI(web.APIMeta{Domain: "blocks", ActingAs: []web.APITarget{{Path: "/api/block/detail", Method: "GET"}}, Summary: "读取区块详情与最新版本号", Query: blockdto.OpenAPIBlockProjectQuery{}, Resp: blockdto.BlockResp{}})
	g.PATCH("/{id}", h.UpdateBlock).OpenAPI(web.APIMeta{Domain: "blocks", ActingAs: []web.APITarget{{Path: "/api/block/update", Method: "POST"}}, Summary: "更新区块元信息与文档（支持 ?dryRun=true）", Req: blockdto.OpenAPIBlockUpdateReq{}, Resp: blockdto.BlockResp{}, SupportsDryRun: true, RequiresIdem: true})
}
