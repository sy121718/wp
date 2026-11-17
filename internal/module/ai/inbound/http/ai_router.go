package aihttp

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	aimcp "go_wp/internal/module/ai/inbound/mcp"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
)

// SetupAIRoutes 只建 Handle 并注册路由：服务、工具注册表、配置与权限索引都由启动层传入。
//
// 授权闭包（RouteAuthorizer）在这里构造 —— 它是 http 适配物，不是装配：
// 站内 Runner 与外部 MCP 端点必须共用同一个判定，缺注入即拒绝。
func SetupAIRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup, mcpRoot *gin.Engine,
	svc *aiservice.Service, sessionSvc *aiservice.SessionService, tokenSvc *aiservice.AccessTokenService,
	tools *mcp.Registry, cfg sysconfigcontract.Service, dir aicontract.PermDirectory,
	perms *mw.PermIndex, recorder *aiservice.ToolCallRecorder) {
	if api == nil {
		return
	}
	handle := NewHandle(svc)

	// 两个执行入口共用同一个授权闭包：都按「数据库策略投影出的权限索引 + Casbin 主体/对象/方法」
	// 判断，缺一即拒绝。
	authorize := RouteAuthorizer(perms)

	sessionHandle := NewSessionHandle(sessionSvc)

	tokenHandle := NewTokenHandle(tokenSvc, cfg)

	if mcpRoot != nil && tools != nil {
		endpoint := NewMcpEndpoint(tokenSvc, tools, recorder, authorize, cfg)
		mcpRoot.POST("/mcp", endpoint.Handle)
	}

	g := api.Group("/ai")

	g.GET("/provider/list", handle.ListProviders)
	g.GET("/provider/get", handle.GetProvider)
	g.GET("/provider/models/list", handle.ListModels)

	g.POST("/provider/save", handle.SaveProvider)
	g.POST("/provider/delete", handle.DeleteProvider)
	g.POST("/provider/status", handle.SetProviderStatus)
	g.POST("/provider/models/save", handle.SaveModels)
	g.POST("/provider/models/restore", handle.RestoreDefaultModels)
	g.POST("/provider/models/fetch", handle.FetchAvailableModels)

	// 候选与追加各有独立权限点：前者会解密密钥打远端 /models，后者会改写目录。
	g.POST("/provider/models/candidates", handle.ModelCandidates)
	g.POST("/provider/models/append", handle.AppendModels)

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
	g.POST("/token/create", tokenHandle.Create)
	g.POST("/token/revoke", tokenHandle.Revoke)

	// 对外接入点开关有自己的权限点：它不改令牌，改的是「本站数据要不要对外开口」。
	g.POST("/token/toggle", tokenHandle.SetMcpEnabled)

	// 工具调用审计：只读出口。/admin/ai/audit 页面与这条 JSON 共用同一个查询，
	// 身份一律来自认证上下文，请求参数里没有「看谁」。
	auditHandle := NewToolCallAuditHandle(sessionSvc)
	g.GET("/toolcall/list", auditHandle.List)

	SetupAIPages(adminPages, svc, sessionSvc, tokenSvc, tools, cfg, dir)
}

// NewToolProvider 构造站内工具 Runner 的提供者（会话服务要用它跑工具轮次）。
func NewToolProvider(registry *mcp.Registry, authorize AccountAuthorizer) aiservice.ToolProvider {
	if registry == nil {
		return nil
	}
	return &toolProvider{runner: mcp.NewRunner(registry, mcp.Authorizer(authorize))}
}

// NewScopeValidator 构造令牌 scope 校验：必须同时是「已启用的目录项」与「真实登记过路由的操作」。
//
// 只看目录会放行没有执行入口的码，查询失败按拒绝处理。
func NewScopeValidator(dir aicontract.PermDirectory, perms *mw.PermIndex) aiservice.ScopeValidator {
	return func(ctx context.Context, perm string) bool {
		if dir == nil || perms == nil || !perms.Has(perm) {
			return false
		}
		ok, err := dir.Exists(ctx, perm)
		return err == nil && ok
	}
}

// AIConfig 是 ai 模块构造自身所需的依赖。
type AIConfig struct {
	DB *gorm.DB

	Secret        string
	Tools         *mcp.Registry
	Settings      sysconfigcontract.Service
	PermDirectory aicontract.PermDirectory
}

// AIModule 是 ai 模块的装配结果；工具幂等存储供其他模块共享。
type AIModule struct {
	Service  *aiservice.Service
	Sessions *aiservice.SessionService
	Tokens   *aiservice.AccessTokenService
	Recorder *aiservice.ToolCallRecorder
	Idem     *aiservice.ToolIdempotencyStore

	perms *mw.PermIndex
	cfg   AIConfig
}

// NewAIModule 构造 AI 服务、会话、令牌、调用记录与幂等存储。
func NewAIModule(c AIConfig) *AIModule {
	calls := aiservice.NewCallLogPort(c.DB)
	ai := aiservice.NewService(c.DB, c.Secret, calls)
	perms := PermIndexFromPolicy()
	toolCalls := aiservice.NewToolCallLogPort(c.DB)
	sessions := aiservice.NewSessionService(c.DB, ai,
		NewToolProvider(c.Tools, RouteAuthorizer(perms)), calls, toolCalls, toolCalls)
	tokens := aiservice.NewAccessTokenService(c.DB, NewScopeValidator(c.PermDirectory, perms))
	recorder := aiservice.NewToolCallRecorder(toolCalls)
	return &AIModule{
		Service: ai, Sessions: sessions, Tokens: tokens, Recorder: recorder,
		Idem:  aiservice.NewToolIdempotencyStore(c.DB),
		perms: perms,
		cfg:   c,
	}
}

// Setup 挂载 AI 的后台 API、页面与 MCP 根入口。
func (m *AIModule) Setup(p *platform.Platform) {
	SetupAIRoutes(p.API, p.AdminPages, p.Router, m.Service, m.Sessions, m.Tokens,
		m.cfg.Tools, m.cfg.Settings, m.cfg.PermDirectory, m.perms, m.Recorder)
	if m.cfg.Tools != nil {
		if err := m.RegisterTools(); err != nil {
			panic("ai 工具注册失败: " + err.Error())
		}
	}
}

// RegisterTools 注册 AI 自身的 MCP 工具。
func (m *AIModule) RegisterTools() error {
	return aimcp.Register(m.cfg.Tools, func(name string) bool {
		_, ok := m.cfg.Tools.Lookup(name)
		return ok
	})
}
