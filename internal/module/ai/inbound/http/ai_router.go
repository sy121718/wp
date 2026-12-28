package aihttp

import (
	"context"
	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	aienums "go_wp/internal/module/ai/enums"
	aitasks "go_wp/internal/module/ai/inbound/tasks"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
)

// AIDeps 是 ai 模块构造与挂载所需的依赖。
type AIDeps struct {
	PageEvents   aicontract.PageCommitReader
	DraftPreview aicontract.DraftPreviewCompiler
	Navigation   admincontract.NavigationService
	CanAccess    func(context.Context, int64, string, string) (bool, error)
	Platform     *platform.Platform

	Secret        string
	Settings      sysconfigcontract.Service
	PermDirectory admincontract.AuthzContextService
	Admins        admincontract.AdminBasicReader
	AdminStates   admincontract.AdminStatusReader
	WorkbenchCtx  aicontract.WorkbenchContextPort
}

// AIModule 是 ai 模块的装配结果；工具幂等存储供其他模块共享。
type AIModule struct {
	Service        *aiservice.Service
	Sessions       *aiservice.SessionService
	Tokens         *aiservice.AccessTokenService
	Recorder       *aiservice.ToolCallRecorder
	PendingActions *aiservice.PendingActionService
	TaskService    *aiservice.TaskService
	OpenAPITools   *aiservice.OpenAPIToolProvider
	Assistant      aicontract.AssistantPort

	// OpenAPIIdem 是 /api/v1 写请求的幂等台账（表 api_idempotency 归本模块）。
	OpenAPIIdem *aiservice.OpenAPIIdempotencyStore

	deps AIDeps
}

// NewAIModule 构造 AI 服务、会话、令牌、调用记录与幂等存储。
func NewAIModule(d AIDeps) *AIModule {
	db := d.Platform.DB
	calls := aiservice.NewCallLogPort(db)
	ai := aiservice.NewService(db, d.Secret, calls)
	ai.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Context: d.WorkbenchCtx, Access: workbenchAccess, PageEvents: d.PageEvents, DraftPreview: d.DraftPreview,
		Navigation: d.Navigation, CanAccess: d.CanAccess}})
	toolCalls := aiservice.NewToolCallLogPort(db)
	tokens := aiservice.NewAccessTokenService(db, NewScopeValidator(d.PermDirectory), d.AdminStates)
	pending := aiservice.NewPendingActionService(db, tokens, ai.ValidateWorkbenchScope)
	pending.SetAdminStatusReader(d.AdminStates)
	taskSvc := aiservice.NewTaskService(db, ai)
	tools := aiservice.NewOpenAPIToolProvider(tokens, pending)
	tools.LinkAssistant(ai)
	taskSvc.Link(tools)
	sessions := aiservice.NewSessionService(db, ai, tools, calls, toolCalls, toolCalls)
	sessions.Link(aiservice.SessionLinkDeps{Admins: d.Admins})
	recorder := aiservice.NewToolCallRecorder(toolCalls)
	assistant := aiservice.NewAssistantPort(ai, sessions, pending)
	return &AIModule{
		Service: ai, Sessions: sessions, Tokens: tokens, Recorder: recorder,
		PendingActions: pending,
		TaskService:    taskSvc,
		OpenAPITools:   tools,
		Assistant:      assistant,
		OpenAPIIdem:    aiservice.NewOpenAPIIdempotencyStore(db),
		deps:           d,
	}
}

// LinkOpenAPIRuntime 晚接完整 HTTP 路由器到 AI 三元工具运行时（在所有模块 Setup 之后调用）。
func (m *AIModule) LinkOpenAPIRuntime(h http.Handler, routes ...web.APIRoute) {
	if m == nil || m.OpenAPITools == nil {
		return
	}
	m.OpenAPITools.SetRouter(h)
	if len(routes) > 0 {
		m.OpenAPITools.SetRoutes(routes)
	}
}

// Setup 挂载 AI 的后台 API、页面与待确认动作入口。
func (m *AIModule) Setup() {
	if m == nil || m.deps.Platform == nil {
		return
	}
	setupAIRoutes(m.deps.Platform, m.Service, m.Sessions, m.Tokens, m.PendingActions, m.TaskService,
		m.OpenAPITools, m.deps.Settings, m.deps.PermDirectory, m.Recorder, m.deps.AdminStates)
}

// setupAIRoutes 只建 Handle 并注册路由：服务、令牌与权限目录都由启动层传入。
func setupAIRoutes(p *platform.Platform, svc *aiservice.Service, sessionSvc *aiservice.SessionService,
	tokenSvc *aiservice.AccessTokenService, pendingSvc *aiservice.PendingActionService, taskSvc *aiservice.TaskService,
	openAPITools *aiservice.OpenAPIToolProvider,
	cfg sysconfigcontract.Service, dir admincontract.AuthzContextService, recorder *aiservice.ToolCallRecorder, states admincontract.AdminStatusReader) {
	if p == nil || p.API == nil {
		return
	}
	handle := NewHandle(svc)

	sessionHandle := NewSessionHandle(sessionSvc)

	tokenHandle := NewTokenHandle(tokenSvc)

	g := p.API.Scene(aiErrScene).Group("/ai")
	gJSON := g.JSON()
	frag := g.Fragment()

	gJSON.GET("/provider/list", handle.ListProviders)
	gJSON.GET("/provider/get", handle.GetProvider)
	gJSON.GET("/provider/models/list", handle.ListModels)

	frag.POST("/provider/save", handle.SaveProvider)
	frag.POST("/provider/delete", handle.DeleteProvider)
	frag.POST("/provider/status", handle.SetProviderStatus)
	frag.POST("/provider/models/save", handle.SaveModels)
	frag.POST("/provider/models/restore", handle.RestoreDefaultModels)
	gJSON.POST("/provider/models/fetch", handle.FetchAvailableModels).OnSuccess(aienums.MsgModelsFetched)

	// 候选与追加各有独立权限点：前者会解密密钥打远端 /models，后者会改写目录。
	frag.POST("/provider/models/candidates", handle.ModelCandidates)
	frag.POST("/provider/models/append", handle.AppendModels)

	gJSON.GET("/session/list", sessionHandle.List)
	gJSON.GET("/session/get", sessionHandle.Get)
	gJSON.GET("/session/events", sessionHandle.Events)
	gJSON.POST("/session/fold/plan", sessionHandle.FoldPlan)
	gJSON.POST("/session/append", sessionHandle.Append).OnSuccess(aienums.MsgSessionAppended)
	gJSON.POST("/session/rename", sessionHandle.Rename).OnSuccess(aienums.MsgSessionRenamed)
	gJSON.POST("/session/archive", sessionHandle.Archive).OnSuccess(aienums.MsgSessionRenamed)
	gJSON.POST("/session/fold", sessionHandle.Fold).OnSuccess(aienums.MsgSessionFolded)
	RegisterSessionSendRoute(g, sessionHandle)

	gJSON.POST("/chat", handle.Chat)

	gJSON.GET("/token/list", tokenHandle.List)
	frag.POST("/token/create", tokenHandle.Create)
	frag.POST("/token/revoke", tokenHandle.Revoke)
	// 清理已撤销令牌复用 revoke 的策略：能撤销就能收拾自己撤销出来的行，不需要新权限码。
	frag.POST("/token/purge-revoked", tokenHandle.PurgeRevoked)

	// 工具调用审计：只读出口。/admin/ai/audit 页面与这条 JSON 共用同一个查询。
	auditHandle := NewToolCallAuditHandle(sessionSvc)
	gJSON.GET("/toolcall/list", auditHandle.List)

	setupAIPages(p.AdminPages, svc, sessionSvc, tokenSvc, pendingSvc, taskSvc, openAPITools, cfg, dir, states)
}

// RegisterSessionSendRoute 在明确 JSON 组上注册会话发送入口，供生产与集成测试共用。
func RegisterSessionSendRoute(g *web.Router, h *SessionHandle) {
	if g == nil || h == nil {
		return
	}
	g.JSON().POST("/session/send", h.Send).OnSuccess(aienums.MsgSessionSent)
}

// setupAIPages 挂载 AI 的后台页面与页面级字节流端点。
func setupAIPages(adminPages *web.Router, svc aicontract.AIService,
	sessionSvc *aiservice.SessionService, tokenSvc *aiservice.AccessTokenService,
	pendingSvc *aiservice.PendingActionService, taskSvc *aiservice.TaskService,
	openAPITools *aiservice.OpenAPIToolProvider,
	aiConfig sysconfigcontract.Service, dir admincontract.AuthzContextService, states admincontract.AdminStatusReader) {
	if adminPages == nil {
		return
	}
	adminPages = adminPages.Scene(aiErrScene)
	h := NewHandle(svc, AIPagePorts{
		Sessions: sessionSvc, SessionPort: sessionSvc, Providers: svc,
		Tokens: tokenSvc, Config: aiConfig, PermDir: dir,
	})

	adminPages.Page().GET("/ai/tokens", mw.PageAuthz("/api/ai/token/list"), h.TokensPage).Name("admin.ai.aiTokens")

	// 老地址：532 迁移把「AI 模型」菜单并进了 /admin/ai/sessions?tab=models，
	// 这条留着只为旧书签不 404，渲染的是同一个页面（不发 302）。
	adminPages.GET("/ai/providers", mw.PageAuthz("/api/ai/provider/list"), h.ProvidersPage).Name("admin.ai.aiProviders")
	adminPages.JSON().GET("/ai/provider/models/lookup", mw.CasbinMiddlewareForPathAs("/api/ai/provider/list", http.MethodGet), h.LookupModel).Name("admin.ai.providerModelLookup")

	// 供应商与模型的写操作只有 /api 一条入口：页面侧不再保留转发路由。
	adminPages.GET("/ai/sessions", mw.PageAuthz("/api/ai/session/list"), h.SessionsPage).Name("admin.ai.aiSessions")

	adminPages.GET("/ai/sessions/detail", mw.PageAuthz("/api/ai/session/get"), mw.PageAuthz("/api/ai/session/events"), h.SessionDetailPage).Name("admin.ai.aiSessionsDetail")
	adminPages.GET("/ai/overview", mw.PageAuthz("/api/ai/session/list"), h.OverviewPage).Name("admin.ai.aiOverview")

	// 我的 AI 会话：服务端固定 CreateBy，不提供创建人/全部视图。
	adminPages.GET("/my/ai-sessions", mw.PageAuthz("/admin/my/ai-sessions"), h.MySessionsPage).Name("admin.ai.myAiSessions")

	adminPages.GET("/my/ai-sessions/detail", mw.PageAuthz("/admin/my/ai-sessions"), h.MySessionDetailPage).Name("admin.ai.myAiSessionsDetail")

	// 我的工具调用：服务端固定当前登录人，不提供全站口径。
	adminPages.GET("/my/ai-audit", mw.PageAuthz("/admin/my/ai-audit"), h.MyAuditPage).Name("admin.ai.myAiAudit")

	// 我的访问令牌：只列自己的令牌；撤销登记走 /api/ai/token/revoke，按本人/超管收口。
	adminPages.Page().GET("/my/ai-tokens", mw.PageAuthz("/admin/my/ai-tokens"), h.MyTokensPage).Name("admin.ai.myAiTokens")

	// 工具调用审计是独立页：它读的是当前登录人的流水，与会话列表的聚合口径不同。
	// `.Page()` 是协议声明：这条路由回整页 HTML，失败也必须是 HTML 错误页。
	adminPages.GET("/ai/audit", mw.PageAuthz("/api/ai/toolcall/list"), h.AuditPage).Name("admin.ai.aiAudit")

	if pendingSvc != nil {
		ah := &aiActionHandle{pending: pendingSvc}
		actions := adminPages.Group("", pageview.MachineErrors).JSON()
		actions.POST("/ai/actions/{actionId}/confirm", mw.CasbinMiddlewareForPath("/api/ai/chat"), ah.ConfirmAction).Name("admin.ai.actionConfirm")
		actions.POST("/ai/actions/{actionId}/cancel", mw.CasbinMiddlewareForPath("/api/ai/chat"), ah.CancelAction).Name("admin.ai.actionCancel")
	}
	if taskSvc != nil {
		th := &aiTaskHandle{tasks: taskSvc}
		tg := adminPages.JSON()
		tg.POST("/ai/workbench/tasks", mw.CasbinMiddlewareForPath("/api/ai/chat"), th.Create).Name("admin.ai.workbenchTasksCreate")
		tg.GET("/ai/workbench/tasks", mw.CasbinMiddlewareForPathAs("/api/ai/session/list", http.MethodGet), th.List).Name("admin.ai.workbenchTasksList")
		tg.GET("/ai/workbench/tasks/metrics", mw.CasbinMiddlewareForPathAs("/api/ai/session/list", http.MethodGet), th.Metrics).Name("admin.ai.workbenchTasksMetrics")
		tg.GET("/ai/workbench/tasks/{id}", mw.CasbinMiddlewareForPathAs("/api/ai/session/get", http.MethodGet), th.Get).Name("admin.ai.workbenchTasksGet")
		tg.POST("/ai/workbench/tasks/{id}/control", mw.CasbinMiddlewareForPath("/api/ai/chat"), th.Control).Name("admin.ai.workbenchTasksControl")
		tg.POST("/ai/workbench/tasks/{id}/archive", mw.CasbinMiddlewareForPath("/api/ai/chat"), th.Archive).Name("admin.ai.workbenchTasksArchive")
		tg.POST("/ai/workbench/tasks/{id}/btw", mw.CasbinMiddlewareForPath("/api/ai/chat"), th.SideQuestion).Name("admin.ai.workbenchTasksBtw")
		adminPages.GET("/ai/workbench/tasks/{id}/events", web.PrivateNoStore, mw.CasbinMiddlewareForPathAs("/api/ai/session/events", http.MethodGet), mw.NoWriteTimeout, th.EventsStream).Name("admin.ai.workbenchTasksEvents")
	}

	if fullSvc, ok := svc.(*aiservice.Service); ok {
		wh := &aiWorkbenchHandle{svc: fullSvc, sessions: sessionSvc, tasks: taskSvc, tools: openAPITools,
			daily: aiservice.DailyRunner{Tasks: taskSvc, Sessions: sessionSvc, States: states}}
		private := adminPages.Group("", web.PrivateNoStore)
		private.GET("/ai/workbench/capabilities", mw.CasbinMiddlewareForPathAs("/api/ai/chat", http.MethodPost), wh.Capabilities).Fragment("admin/ai/drawers/capabilities.html")
		manager := adminPages.Group("/ai/workbench/manage")
		guard := mw.CasbinMiddlewareForPath("/api/ai/chat")
		private.GET("/ai/workbench/manage", mw.CasbinMiddlewareForPathAs("/api/ai/chat", http.MethodPost), wh.Manager).Fragment("admin/ai/drawers/manage.html")
		private.POST("/ai/workbench/search", guard, wh.PublicSearch).Fragment("admin/ai/components/public_results.html")
		private.POST("/ai/workbench/browser/claim", guard, mw.NoWriteTimeout, wh.ClaimBrowser).JSON()
		private.POST("/ai/workbench/browser/result", guard, mw.AllowUploadBody, wh.SubmitBrowser).JSON()
		private.POST("/ai/workbench/replica", guard, mw.CasbinMiddlewareForPath("/api/page/create"), mw.AllowUploadBody, mw.NoWriteTimeout, wh.Replica).JSON()
		private.POST("/ai/workbench/file/import", guard, mw.AllowUploadBody, wh.ImportFile).JSON()
		private.POST("/ai/workbench/file/export", guard, wh.ExportFile).Stream()
		experts := private.Group("/ai/workbench/manage/experts")
		experts.GET("", mw.CasbinMiddlewareForPathAs("/api/ai/chat", http.MethodPost), wh.Experts).Fragment("admin/ai/drawers/experts.html")
		experts.POST("/save", guard, wh.SaveExpert).Fragment("admin/ai/drawers/experts.html")
		experts.POST("/change", guard, wh.ChangeExpert).Fragment("admin/ai/drawers/experts.html")
		experts.POST("/preview", guard, wh.PreviewExpert).Fragment("admin/ai/components/expert_preview.html")
		experts.POST("/match", guard, wh.MatchRole).Fragment("admin/ai/components/expert_match.html")
		private.GET("/ai/workbench/manage/tools", mw.CasbinMiddlewareForPathAs("/api/ai/chat", http.MethodPost), wh.ToolManager).Fragment("admin/ai/drawers/tools.html")
		private.POST("/ai/workbench/manage/review", guard, wh.ReviewTool).Fragment("admin/ai/components/operation_review.html")
		private.GET("/ai/workbench/manage/tool-count", mw.CasbinMiddlewareForPathAs("/api/ai/chat", http.MethodPost), wh.ToolSuggestions).Fragment("admin/ai/components/tool_count.html")
		private.GET("/ai/workbench/manage/operations", mw.CasbinMiddlewareForPathAs("/api/ai/chat", http.MethodPost), wh.Operations).Fragment("admin/ai/drawers/operations.html")
		private.GET("/ai/workbench/manage/operation-count", mw.CasbinMiddlewareForPathAs("/api/ai/chat", http.MethodPost), wh.OperationCount).Fragment("admin/ai/components/operation_count.html")
		manager.POST("/operation", guard, wh.WriteOperation)
		manager.POST("/tool", guard, wh.DecideTool)
		manager.POST("/memory", guard, wh.WriteMemory)
		manager.POST("/recall", guard, wh.SwitchMemory)
		manager.POST("/forget", guard, wh.RemoveMemory)
		manager.POST("/schedule", guard, wh.WriteSchedule)
		manager.POST("/control", guard, mw.NoWriteTimeout, wh.ControlSchedule)
		// 例外：SSE 是字节流，不是 {code,message,data} 的 JSON 出口，所以留在页面组上；
		// 它读的仍是 /api/ai/chat 的权限点，并放行默认路由写超时避免长流中断。
		// 支持多模态图片 data URI，需放行上传体上限（BUG-375）。
		adminPages.POST("/ai/ask/stream", mw.CasbinMiddlewareForPath("/api/ai/chat"), mw.AllowUploadBody, mw.NoWriteTimeout, wh.FabAskStream).Name("admin.ai.aiAskStream")

		privateData := private.JSON()
		privateData.POST("/ai/workbench/target", guard, wh.Target).Name("admin.ai.workbenchTarget")
		privateData.GET("/ai/fab/history", mw.CasbinMiddlewareForPathAs("/api/ai/session/events", http.MethodGet), wh.FabHistory).Name("admin.ai.aiFabHistory")
		privateData.GET("/ai/workbench/bootstrap", mw.CasbinMiddlewareForPathAs("/api/ai/chat", http.MethodPost), wh.Bootstrap).Name("admin.ai.workbenchBootstrap")
		wg := adminPages.JSON()
		wg.GET("/ai/workbench/context", mw.CasbinMiddlewareForPathAs("/api/ai/session/events", http.MethodGet), wh.Context).Name("admin.ai.workbenchContext")
		wg.POST("/ai/workbench/compact", mw.CasbinMiddlewareForPath("/api/ai/chat"), wh.Compact).Name("admin.ai.workbenchCompact")
		wg.POST("/ai/workbench/rewind", mw.CasbinMiddlewareForPath("/api/ai/chat"), wh.Rewind).Name("admin.ai.workbenchRewind")
		if taskSvc != nil {
			wg.GET("/ai/workbench/tasks/{id}/turns", mw.CasbinMiddlewareForPathAs("/api/ai/session/events", http.MethodGet), wh.TaskTurns).Name("admin.ai.workbenchTaskTurns")
		}
		adminPages.GET("/ai/workbench/export", web.NoStore, mw.CasbinMiddlewareForPathAs("/api/ai/session/events", http.MethodGet), wh.Export).Name("admin.ai.workbenchExport")
		adminPages.POST("/ai/workbench/stream", mw.CasbinMiddlewareForPath("/api/ai/chat"), mw.AllowUploadBody, mw.NoWriteTimeout, wh.Stream).Name("admin.ai.workbenchStream")
	}
}

// Tasks 注册每日只读计划和过期凭据清理。
func (m *AIModule) Tasks() []lifecycle.BackgroundTask {
	if m == nil {
		return nil
	}
	return aitasks.Tasks(m.OpenAPIIdem, m.Tokens, aiservice.DailyRunner{Tasks: m.TaskService, Sessions: m.Sessions, States: m.deps.AdminStates})
}

// 与后台路由守卫查同一个账号和授权目标，不能由角色名或模型参数推断权限。
func workbenchAccess(uid int64) (aiservice.WorkbenchAccess, error) {
	var access aiservice.WorkbenchAccess
	for _, check := range []struct {
		path, method string
		allowed      *bool
	}{
		{"/api/ai/session/list", http.MethodGet, &access.ListSessions},
		{"/api/ai/chat", http.MethodPost, &access.Chat},
		{"/api/project/list", http.MethodGet, &access.ListProjects},
		{"/api/sites/list", http.MethodGet, &access.ListSites},
		{"/api/page/list", http.MethodGet, &access.ReadPages},
		{"/admin/ai/skills", http.MethodGet, &access.ListSkills},
		{"/admin/ai/skills/run", http.MethodPost, &access.RunSkills},
		{"/admin/knowledge", http.MethodGet, &access.ReadKnowledge},
	} {
		ok, err := mw.EnforceForUser(uid, check.path, check.method)
		if err != nil {
			return aiservice.WorkbenchAccess{}, err
		}
		*check.allowed = ok
	}
	return access, nil
}
