package aihttp

import (
	"go_wp/internal/middleware/adminctx"
	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	aimcp "go_wp/internal/module/ai/inbound/mcp"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
	"net/http"
	"time"
)

// AIDeps 是 ai 模块构造与挂载所需的依赖。
type AIDeps struct {
	Platform *platform.Platform

	Secret        string
	Tools         *mcp.Registry
	Settings      sysconfigcontract.Service
	PermDirectory admincontract.AuthzContextService
	Admins        admincontract.AdminBasicReader
	AdminStates   admincontract.AdminStatusReader
	// PermIndex 是按权限码反查入口的不可变索引，由组合根构造后传入。
	PermIndex *mw.PermIndex
}

// AIModule 是 ai 模块的装配结果；工具幂等存储供其他模块共享。
type AIModule struct {
	Service  *aiservice.Service
	Sessions *aiservice.SessionService
	Tokens   *aiservice.AccessTokenService
	Recorder *aiservice.ToolCallRecorder
	Idem     *aiservice.ToolIdempotencyStore

	perms *mw.PermIndex
	deps  AIDeps
}

// NewAIModule 构造 AI 服务、会话、令牌、调用记录与幂等存储。
func NewAIModule(d AIDeps) *AIModule {
	db := d.Platform.DB
	calls := aiservice.NewCallLogPort(db)
	ai := aiservice.NewService(db, d.Secret, calls)
	perms := d.PermIndex
	toolCalls := aiservice.NewToolCallLogPort(db)
	sessions := aiservice.NewSessionService(db, ai,
		NewToolProvider(d.Tools, RouteAuthorizer(perms)), calls, toolCalls, toolCalls)
	sessions.Link(aiservice.SessionLinkDeps{Admins: d.Admins})
	tokens := aiservice.NewAccessTokenService(db, NewScopeValidator(d.PermDirectory, perms), d.AdminStates)
	recorder := aiservice.NewToolCallRecorder(toolCalls)
	return &AIModule{
		Service: ai, Sessions: sessions, Tokens: tokens, Recorder: recorder,
		Idem:  aiservice.NewToolIdempotencyStore(db),
		perms: perms,
		deps:  d,
	}
}

// Setup 挂载 AI 的后台 API、页面与 MCP 根入口。
func (m *AIModule) Setup() {
	if m == nil || m.deps.Platform == nil {
		return
	}
	setupAIRoutes(m.deps.Platform, m.Service, m.Sessions, m.Tokens,
		m.deps.Tools, m.deps.Settings, m.deps.PermDirectory, m.perms, m.Recorder)
	if m.deps.Tools != nil {
		if err := m.RegisterTools(); err != nil {
			panic("ai 工具注册失败: " + err.Error())
		}
	}
}

// setupAIRoutes 只建 Handle 并注册路由：服务、工具注册表、配置与权限索引都由启动层传入。
//
// 授权闭包（RouteAuthorizer）在这里构造 —— 它是 http 适配物，不是装配：
// 站内 Runner 与外部 MCP 端点必须共用同一个判定，缺注入即拒绝。
func setupAIRoutes(p *platform.Platform, svc *aiservice.Service, sessionSvc *aiservice.SessionService,
	tokenSvc *aiservice.AccessTokenService, tools *mcp.Registry, cfg sysconfigcontract.Service,
	dir admincontract.AuthzContextService, perms *mw.PermIndex, recorder *aiservice.ToolCallRecorder) {
	if p == nil || p.API == nil {
		return
	}
	handle := NewHandle(svc)

	// 两个执行入口共用同一个授权闭包：都按「数据库策略投影出的权限索引 + Casbin 主体/对象/方法」
	// 判断，缺一即拒绝。
	authorize := RouteAuthorizer(perms)

	sessionHandle := NewSessionHandle(sessionSvc)

	tokenHandle := NewTokenHandle(tokenSvc, cfg)

	if p.Router != nil && tools != nil {
		endpoint := NewMcpEndpoint(tokenSvc, tools, recorder, authorize, cfg)
		p.Router.POST("/mcp", mw.RequestRateLimitMiddleware(60, time.Minute), endpoint.Handle)
	}

	g := p.API.Group("/ai")
	var frag *web.Router
	if dir != nil {
		frag = g.Group("", adminctx.PermContextMiddleware(dir)).Fragment()
	} else {
		frag = g.Group("").Fragment()
	}

	g.GET("/provider/list", handle.ListProviders)
	g.GET("/provider/get", handle.GetProvider)
	g.GET("/provider/models/list", handle.ListModels)

	frag.POST("/provider/save", handle.SaveProvider)
	frag.POST("/provider/delete", handle.DeleteProvider)
	frag.POST("/provider/status", handle.SetProviderStatus)
	frag.POST("/provider/models/save", handle.SaveModels)
	frag.POST("/provider/models/restore", handle.RestoreDefaultModels)
	g.POST("/provider/models/fetch", handle.FetchAvailableModels)

	// 候选与追加各有独立权限点：前者会解密密钥打远端 /models，后者会改写目录。
	frag.POST("/provider/models/candidates", handle.ModelCandidates)
	frag.POST("/provider/models/append", handle.AppendModels)

	g.GET("/session/list", sessionHandle.List)
	g.GET("/session/get", sessionHandle.Get)
	g.GET("/session/events", sessionHandle.Events)
	g.POST("/session/fold/plan", sessionHandle.FoldPlan)
	g.POST("/session/append", sessionHandle.Append)
	g.POST("/session/rename", sessionHandle.Rename)
	g.POST("/session/archive", sessionHandle.Archive)
	g.POST("/session/fold", sessionHandle.Fold)
	g.POST("/session/send", sessionHandle.Send)

	g.POST("/chat", handle.Chat)

	g.GET("/token/list", tokenHandle.List)
	frag.POST("/token/create", tokenHandle.Create)
	frag.POST("/token/revoke", tokenHandle.Revoke)
	// 清理已撤销令牌复用 revoke 的策略：能撤销就能收拾自己撤销出来的行，不需要新权限码。
	frag.POST("/token/purge-revoked", tokenHandle.PurgeRevoked)

	// 对外接入点开关有自己的权限点：它不改令牌，改的是「本站数据要不要对外开口」。
	frag.POST("/token/toggle", tokenHandle.SetMcpEnabled)

	// 工具调用审计：只读出口。/admin/ai/audit 页面与这条 JSON 共用同一个查询。
	auditHandle := NewToolCallAuditHandle(sessionSvc)
	g.GET("/toolcall/list", auditHandle.List)

	setupAIPages(p.AdminPages, svc, sessionSvc, tokenSvc, tools, cfg, dir)
}

// setupAIPages 挂载 AI 的后台页面与页面级字节流端点。
func setupAIPages(adminPages *web.Router, svc aicontract.AIService,
	sessionSvc *aiservice.SessionService, tokenSvc *aiservice.AccessTokenService,
	toolRegistry *mcp.Registry, aiConfig sysconfigcontract.Service, dir admincontract.AuthzContextService) {
	if adminPages == nil {
		return
	}
	h := NewHandle(svc, AIPagePorts{
		Sessions: sessionSvc, SessionPort: sessionSvc, Providers: svc,
		Tokens: tokenSvc, Registry: toolRegistry, Config: aiConfig, PermDir: dir,
	})

	adminPages.GET("/ai/mcp", mw.PageAuthz("/api/ai/token/list"), h.McpPage).Name("admin.ai.aiMcp")

	// 老地址：532 迁移把「AI 模型」菜单并进了 /admin/ai/sessions?tab=models，
	// 这条留着只为旧书签不 404，渲染的是同一个页面（不发 302）。
	adminPages.GET("/ai/providers", mw.PageAuthz("/api/ai/provider/list"), h.ProvidersPage).Name("admin.ai.aiProviders")

	// 供应商与模型的写操作只有 /api 一条入口：页面侧不再保留转发路由。
	adminPages.GET("/ai/sessions", mw.PageAuthz("/api/ai/session/list"), h.SessionsPage).Name("admin.ai.aiSessions")

	adminPages.GET("/ai/sessions/detail", mw.PageAuthz("/api/ai/session/list"), h.SessionDetailPage).Name("admin.ai.aiSessionsDetail")
	adminPages.GET("/ai/overview", mw.PageAuthz("/api/ai/session/list"), h.OverviewPage).Name("admin.ai.aiOverview")

	// 我的 AI 会话：服务端固定 CreateBy，不提供创建人/全部视图。
	adminPages.GET("/my/ai-sessions", mw.PageAuthz("/admin/my/ai-sessions"), h.MySessionsPage).Name("admin.ai.myAiSessions")

	adminPages.GET("/my/ai-sessions/detail", mw.PageAuthz("/admin/my/ai-sessions"), h.MySessionDetailPage).Name("admin.ai.myAiSessionsDetail")

	// 我的工具调用：服务端固定当前登录人，不提供全站口径。
	adminPages.Group("").Page().GET("/my/ai-audit", mw.PageAuthz("/admin/my/ai-audit"), h.MyAuditPage).Name("admin.ai.myAiAudit")

	// 我的访问令牌：只列自己的令牌；撤销登记走 /api/ai/token/revoke，按本人/超管收口。
	adminPages.GET("/my/ai-tokens", mw.PageAuthz("/admin/my/ai-tokens"), h.MyMcpPage).Name("admin.ai.myAiTokens")

	// 工具调用审计是独立页：它读的是当前登录人的流水，与会话列表的聚合口径不同。
	// `.Page()` 是协议声明：这条路由回整页 HTML，失败也必须是 HTML 错误页。
	adminPages.Group("").Page().GET("/ai/audit", mw.PageAuthz("/api/ai/toolcall/list"), h.AuditPage).Name("admin.ai.aiAudit")

	// 例外：SSE 是字节流，不是 {code,message,data} 的 JSON 出口，所以留在页面组上；
	// 它读的仍是 /api/ai/chat 的权限点，并放行默认路由写超时避免长流中断。
	adminPages.POST("/ai/ask/stream", mw.CasbinMiddlewareForPath("/api/ai/chat"), mw.NoWriteTimeout, h.FabAskStream).Name("admin.ai.aiAskStream")

	adminPages.GET("/ai/fab/history", mw.CasbinMiddlewareForPathAs("/api/ai/session/events", http.MethodGet), h.FabHistory).Name("admin.ai.aiFabHistory")
}

// RegisterTools 注册 AI 自身的 MCP 工具。
func (m *AIModule) RegisterTools() error {
	return aimcp.Register(m.deps.Tools, func(name string) bool {
		_, ok := m.deps.Tools.Lookup(name)
		return ok
	})
}
