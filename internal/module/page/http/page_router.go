package pagehttp

import (
	pageenums "go_wp/internal/module/page/enums"
	"net/http"

	"go_wp/internal/builder/publish"
	artifactcontract "go_wp/internal/module/artifact/contract"
	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	mediacontract "go_wp/internal/module/media/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	pagetasks "go_wp/internal/module/page/tasks"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
	"go_wp/pkg/web/readyz"
)

// setupPageRoutes 是 page 模块唯一的公开路由装配入口，只由 Setup 调用：
// 页面服务与两个后台页组都由启动层交出，模板选择与渲染交给各领域处理器。
func setupPageRoutes(api *web.Router, adminPages, workbenchPages *web.Router,
	svc *pageservice.Service, projects projectcontract.ProjectReader, creator projectcontract.ProjectCreator,
	sites projectcontract.SiteReader, blocks blockcontract.BlockService, blueprints blueprintcontract.BlueprintService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)
	adminHandle := NewPagesAdminHandle(svc, projects, blocks, blueprints)
	if creator != nil {
		adminHandle.projectCreator = creator
	}
	if sites != nil {
		adminHandle.sites = sites
	}

	g := api.Group("/page", mw.SessionAuthMiddleware()).Scene(pageErrScene)

	g.JSON().POST("/create", handle.Create).OnSuccess(pageenums.MsgPageCreated)
	g.JSON().GET("/list", handle.List)
	g.JSON().GET("/detail", handle.Detail).OnSuccess(pageenums.MsgPageDetail)
	g.JSON().POST("/draft/save", handle.SaveDraft).OnSuccess(pageenums.MsgDraftSaved)
	// 译文保存是 JSON 写出口：写基座只对接 /api/ 端点（data-write-url 的契约）。
	g.JSON().GET("/revision/list", handle.ListRevisions).OnSuccess(pageenums.MsgRevisionsListed)
	g.JSON().POST("/build", mw.NoWriteTimeout, handle.Build).OnSuccess(pageenums.MsgBuildReady)
	g.JSON().POST("/publish", mw.NoWriteTimeout, handle.Publish).OnSuccess(pageenums.MsgPublished)
	g.JSON().POST("/rollback", handle.Rollback).OnSuccess(pageenums.MsgRollbackDone)
	g.JSON().POST("/url/update", handle.UpdateURL).OnSuccess(pageenums.MsgURLUpdated)
	g.JSON().POST("/delete", handle.Delete).OnSuccess(pageenums.MsgPageDeleted)

	g.JSON().POST("/artifact/rebuild", handle.RebuildArtifact)
	g.JSON().GET("/publication/audit", handle.AuditPublication)

	g.JSON().GET("/seo/patrol", handle.SEOPatrol)

	g.JSON().POST("/artifact/gc", handle.GarbageCollectArtifacts)

	if adminPages != nil {
		adminPages = adminPages.Scene(pageErrScene)
		adminHandle.sites = sites
		adminPages.JSON().POST("/themes/design-reset", web.NoStore, mw.CasbinMiddlewareForPath("/api/theme/update"), mw.CasbinMiddlewareForPathAs("/api/theme/list", "GET"), mw.CasbinMiddlewareForPathAs("/api/page/list", "GET"), mw.CasbinMiddlewareForPath("/api/page/draft/save"), mw.CasbinMiddlewareForPathAs("/api/contenttemplate/get", "GET"), mw.CasbinMiddlewareForPath("/api/contenttemplate/update"), handle.DesignReset).Name("admin.page.designReset")
		adminPages.JSON().GET("/pages/theme-drafts", web.NoStore, mw.PageAuthz("/api/page/list"), mw.PageAuthz("/api/page/detail"), handle.SiteDrafts).Name("admin.page.themeDrafts")
		adminPages.GET("/pages", mw.PageAuthz("/api/page/list"), adminHandle.PagesList).Name("admin.page.index")

		adminPages.GET("/pages/new",
			mw.CasbinMiddlewareForPathAs("/api/page/create", http.MethodPost),
			adminHandle.PageNew).Page().Name("admin.page.new")

		adminPages.GET("/pages/new-drawer",
			mw.CasbinMiddlewareForPathAs("/api/page/create", http.MethodPost),
			adminHandle.PageNew).Fragment().Name("admin.page.newDrawer")

		adminPages.GET("/pages/detail", mw.PageAuthz("/api/page/detail"), adminHandle.PageDetailPage).Name("admin.page.detail")

		adminPages.GET("/pages/stale", mw.PageAuthz("/api/page/list"), adminHandle.PagesStalePage).Name("admin.page.stale")

		adminPages.GET("/projects/new",
			mw.CasbinMiddlewareForPathAs("/api/project/create", http.MethodPost),
			adminHandle.ProjectNewPage).Name("admin.page.projectNew")

		adminPages.Fragment().POST("/pages/create", mw.CasbinMiddlewareForPath("/api/page/create"), adminHandle.CreatePage).Name("admin.page.create")

		adminPages.SuccessFragment().POST("/pages/delete", mw.CasbinMiddlewareForPath("/api/page/delete"), adminHandle.DeletePage).OnSuccess(pageenums.BulkPageAllDeleted, "已删除 %s 个页面。", "1").Name("admin.page.delete")

		adminPages.SuccessFragment().POST("/pages/bulk-delete", mw.CasbinMiddlewareForPath("/api/page/delete"), adminHandle.PagesBulkDelete).OnSuccess(pageenums.MsgPageDeleted, "页面删除成功").Name("admin.page.bulkDelete")

		adminPages.Fragment().POST("/pages/bulk-publish", mw.CasbinMiddlewareForPath("/api/page/publish"), mw.NoWriteTimeout, adminHandle.PagesBulkPublish).Name("admin.page.bulkPublish")

		adminPages.Fragment().POST("/pages/stale/rebuild", mw.CasbinMiddlewareForPath("/api/page/publish"), adminHandle.PagesStaleRebuild).Name("admin.page.staleRebuild")

		adminPages.Fragment().POST("/projects/create", mw.CasbinMiddlewareForPath("/api/project/create"), adminHandle.CreateProject).Name("admin.page.projectCreate")

		if workbenchPages != nil {
			workbenchPages = workbenchPages.Scene(pageErrScene)
			workbenchPages.Fragment().POST("/workbench/history", mw.CasbinMiddlewareForPath("/api/page/draft/save"),
				adminHandle.HistoryPanel)

			workbenchPages.JSON().POST("/workbench/history/restore", mw.CasbinMiddlewareForPath("/api/page/draft/save"), adminHandle.HistoryRestore)
		}

		adminPages.SuccessFragment().POST("/page-langs/exclude", mw.CasbinMiddlewareForPath("/api/page/publish"), adminHandle.PageLangExclude).OnSuccess(pageenums.LangExcluded, "已排除该语言并下线其产物").Name("admin.page.langExclude")

		adminPages.SuccessFragment().POST("/page-langs/restore", mw.CasbinMiddlewareForPath("/api/page/publish"), adminHandle.PageLangRestore).OnSuccess(pageenums.LangRestored, "已解除排除：该语言重新参与本页的产出（重新发布走常规发布入口）").Name("admin.page.langRestore")

		adminPages.SuccessFragment().POST("/page-langs/republish", mw.CasbinMiddlewareForPath("/api/page/publish"), mw.NoWriteTimeout, adminHandle.PageLangRepublish).OnSuccess(pageenums.LangRepublished, "已重新发布该语言：产物已上线，切换器 / hreflang / sitemap 同步恢复").Name("admin.page.langRepublish")

		adminPages.GET("/page-translation-misses", mw.CasbinMiddlewareForPath("/api/page/list"),
			adminHandle.TranslationMissesPage).Name("admin.page.translationMisses")

		adminPages.SuccessFragment().POST("/page-translation-misses/cancel", mw.CasbinMiddlewareForPath("/api/page/publish"), adminHandle.TranslationMissCancel).OnSuccess(pageenums.TranslationMissCanceled, "已取消该语言：产物已下线，它也不再出现在切换器 / hreflang / sitemap 里").Name("admin.page.translationMissCancel")

		adminPages.GET("/page-redirects", mw.PageAuthz("/api/page/redirect"), handle.RedirectPage).Name("admin.page.redirects")

		adminPages.GET("/page-redirects/new",
			mw.PageAuthzAs("/api/page/redirect/create", "POST"),
			handle.RedirectNewPage).Name("admin.page.redirectsNew")

		adminPages.GET("/page-redirects/form",
			mw.CasbinMiddlewareForPathAs("/api/page/redirect/create", "POST"),
			handle.RedirectFormDrawer).Fragment().Name("admin.page.redirectsForm")

		adminPages.POST("/page-redirects/create",
			mw.CasbinMiddlewareForPath("/api/page/redirect/create"),
			handle.RedirectCreatePage).Name("admin.page.redirectsCreate")

		adminPages.SuccessFragment().POST("/page-redirects/update",
			mw.CasbinMiddlewareForPath("/api/page/redirect/create"),
			handle.RedirectUpdate).OnSuccess(pageenums.RedirectResultLabel(pageenums.RedirectResultCreated)).Name("admin.page.redirectsUpdate")

		adminPages.POST("/page-redirects/toggle",
			mw.CasbinMiddlewareForPath("/api/page/redirect/create"),
			handle.RedirectToggle).Name("admin.page.redirectsToggle")

		g.SuccessFragment().POST("/redirect/create", handle.RedirectCreate).OnSuccess(pageenums.RedirectResultLabel(pageenums.RedirectResultCreated))
		g.SuccessFragment().POST("/redirect/delete", handle.RedirectDelete).OnSuccess(pageenums.RedirectResultLabel(pageenums.RedirectResultDeleted))
		g.SuccessFragment().POST("/redirect/merge", handle.RedirectMerge).OnSuccess(pageenums.RedirectResultLabel(pageenums.RedirectResultMerged))

		adminPages.Fragment().POST("/page-redirects/bulk-delete", mw.CasbinMiddlewareForPath("/api/page/redirect/delete"), handle.RedirectBulkDelete).Name("admin.page.redirectsBulkDelete")
	}
}

// RegisterPageBacklog 把页面的待收敛回执观测交给 /readyz；没有实现就只留一条告警。
func RegisterPageBacklog(svc *pageservice.Service, backlog *readyz.Registry) {
	if svc == nil || backlog == nil {
		return
	}
	if observed, ok := any(svc).(readyz.Backlog); ok {
		backlog.Register("page", observed)
		return
	}
	logger.Scene("readyz").Warn("页面模块未实现待收敛回执观测（PendingReceiptBacklog）：/readyz 不列出页面待收敛回执")
}

// RegisterPageFanout 把页面登记为发布依赖来源与重建执行体。
func RegisterPageFanout(svc *pageservice.Service, fanout *publish.Fanout) {
	if svc == nil || fanout == nil {
		return
	}
	fanout.Register(publish.SourceTypePage, svc)
	rebuilder, ok := any(svc).(publish.StaleRebuilder)
	if !ok {
		logger.Scene("init").Warn("页面模块未实现依赖失效重建接口（publish.StaleRebuilder）")
		return
	}
	fanout.SetRebuilder(publish.SourceTypePage, rebuilder)
}

// PageDeps 是 page 模块构造与晚接所需的全部依赖。
type PageDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	ProjectCreator projectcontract.ProjectCreator
	Artifacts      artifactcontract.ArtifactService
	Publications   pubcontract.PublicationService
	Blocks         blockcontract.BlockService
	Collections    core.CollectionResolver
	Navigation     pipeline.NavigationTreeReader
	Media          mediacontract.MediaService

	pageservice.PageLinkDeps
}

// PageModule 是 page 模块的装配结果：Service 供其他模块共享，Tasks 交启动层。
type PageModule struct {
	projects projectcontract.ProjectReader
	sites    projectcontract.SiteReader
	Service  *pageservice.Service

	platform       *platform.Platform
	projectCreator projectcontract.ProjectCreator
	tasks          []lifecycle.BackgroundTask
	blocks         blockcontract.BlockService
	blueprints     blueprintcontract.BlueprintService
}

// NewPageModule 构造 page 服务；前向依赖在这里一次接齐。
func NewPageModule(d PageDeps) *PageModule {
	svc := pageservice.NewService(d.Platform.DB, d.Artifacts, d.Publications, d.Projects, d.Blocks,
		d.Collections, d.Navigation, d.Media)
	svc.Link(d.PageLinkDeps)
	return &PageModule{
		Service:  svc,
		platform: d.Platform, projects: d.Projects, sites: d.Sites,
		projectCreator: d.ProjectCreator,
		tasks:          pagetasks.Tasks(svc),
		blocks:         d.Blocks,
		blueprints:     d.Blueprints,
	}
}

// LinkPage 由 page 定义、由 presentation 在构造完成后调用，
// 把实例侧端口回接到 page；这是 page ↔ presentation 真环的晚接边。
func (m *PageModule) LinkPage() presentationcontract.PageLink {
	return func(presentation presentationcontract.PageLinkPeer) {
		m.Service.Link(pageservice.PageLinkDeps{Presentation: presentation})
	}
}

func setupPageOpenAPI(api *web.Router, svc *pageservice.Service) {
	if api == nil || svc == nil {
		return
	}
	h := &pageOpenAPIHandle{svc: svc}
	pg := api.Group("/pages")
	pg.GET("", h.ListPages).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/list", Method: "GET"}}, Summary: "列出工程页面列表与草稿版本号", Query: pagedto.ListReq{}})
	pg.GET("/{id}", h.GetPage).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/detail", Method: "GET"}}, Summary: "读取页面详情与完整草稿节点树", Query: pagedto.OpenAPIPageProjectQuery{}, Resp: pagedto.PageResp{}})
	pg.POST("", h.CreatePage).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/create", Method: "POST"}}, Summary: "创建页面（支持蓝图或草稿，支持 ?dryRun=true）", Req: pagedto.CreateReq{}, Resp: pagedto.PageResp{}, SupportsDryRun: true, RequiresIdem: true})
	pg.POST("/validate-candidate", h.ValidateCandidate).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/draft/save", Method: "POST"}}, Summary: "校验候选页面文档与路径冲突（零写入）", Req: pagedto.ValidateCandidateReq{}, Resp: pagedto.ValidateCandidateResp{}, SupportsDryRun: true})
	pg.POST("/selection-candidate", h.ApplySelectionCandidate).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/draft/save", Method: "POST"}}, Summary: "基于未保存快照应用选区变更（冲突返回409，不写库）", Req: pagedto.SelectionPatchReq{}, Resp: pagedto.SelectionPatchResp{}, SupportsDryRun: true})
	pg.PATCH("/{id}", h.UpdatePage).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/draft/save", Method: "POST"}}, Summary: "全量保存页面路径与草稿（支持 ?dryRun=true）", Req: pagedto.OpenAPIPagePatchReq{}, Resp: pagedto.PageResp{}, SupportsDryRun: true, RequiresIdem: true})
	pg.DELETE("/{id}", h.DeletePage).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/delete", Method: "POST"}}, Summary: "删除页面（支持 ?dryRun=true）", Query: pagedto.OpenAPIPageProjectQuery{}, SupportsDryRun: true, RequiresIdem: true})
	pg.POST("/{id}/build", h.BuildPage).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/build", Method: "POST"}}, Summary: "编译生成页面静态产物（支持 ?dryRun=true）", Req: pagedto.OpenAPIPageBuildReq{}, SupportsDryRun: true, RequiresIdem: true})
	pg.POST("/{id}/publish", mw.NoWriteTimeout, h.PublishPage).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/publish", Method: "POST"}}, Summary: "发布页面上线（支持 ?dryRun=true）", Req: pagedto.OpenAPIPagePublishReq{}, SupportsDryRun: true, RequiresIdem: true})
	pg.POST("/{id}/rollback", h.RollbackPage).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/rollback", Method: "POST"}}, Summary: "回滚页面到指定修订哈希（支持 ?dryRun=true）", Req: pagedto.OpenAPIPageRollbackReq{}, SupportsDryRun: true, RequiresIdem: true})
	pg.GET("/{id}/seo-patrol", h.SEOPatrol).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/seo/patrol", Method: "GET"}}, Summary: "页面发布面 SEO 巡检", Query: pagedto.SEOPatrolReq{}})

	ng := pg.Group("/{id}/nodes")
	ng.POST("/insert", h.InsertNode).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/draft/save", Method: "POST"}}, Summary: "在指定父节点与位置插入画布组件节点（支持 ?dryRun=true）", Req: pagedto.NodeInsertReq{}, Resp: pagedto.NodeOpPreviewResp{}, SupportsDryRun: true, RequiresIdem: true})
	ng.POST("/patch", h.PatchNode).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/draft/save", Method: "POST"}}, Summary: "局部更新画布节点 Props 或元信息（支持 ?dryRun=true）", Req: pagedto.NodePatchReq{}, Resp: pagedto.NodeOpPreviewResp{}, SupportsDryRun: true, RequiresIdem: true})
	ng.POST("/move", h.MoveNode).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/draft/save", Method: "POST"}}, Summary: "移动画布节点（拒绝环路，支持 ?dryRun=true）", Req: pagedto.NodeMoveReq{}, Resp: pagedto.NodeOpPreviewResp{}, SupportsDryRun: true, RequiresIdem: true})
	ng.POST("/delete", h.DeleteNode).OpenAPI(web.APIMeta{Domain: "pages", ActingAs: []web.APITarget{{Path: "/api/page/draft/save", Method: "POST"}}, Summary: "删除非根画布节点（支持 ?dryRun=true）", Req: pagedto.NodeDeleteReq{}, Resp: pagedto.NodeOpPreviewResp{}, SupportsDryRun: true, RequiresIdem: true})
}

// Setup 挂载 page 的 HTTP 端点、readyz 观测与发布扇出。
func (m *PageModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupPageRoutes(p.API, p.AdminPages, p.WorkbenchPages, m.Service, m.projects, m.projectCreator, m.sites, m.blocks, m.blueprints)
	setupPageOpenAPI(p.OpenAPI, m.Service)
	RegisterPageBacklog(m.Service, p.Backlog)
	RegisterPageFanout(m.Service, p.Fanout)
}

// Tasks 交出 page 的后台循环，启动与停止仍由应用启动层负责。
func (m *PageModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
