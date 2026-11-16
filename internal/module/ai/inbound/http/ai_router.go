package aihttp

import (
	"context"

	"go_wp/config"
	aicontract "go_wp/internal/module/ai/contract"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[aicontract.AIService](aicontract.CapAIService, SetupAIRoutes)
	wiring.Register[mcp.IdempotencyStore](aicontract.CapIdempotencyStore, buildIdempotencyStore)
}

// SetupAIRoutes 装配 AI 的 API、页面与两个执行入口。
//
// 路由绑定索引由容器里的槽给出：装配收尾按数据库策略填充，早期给快照会漏掉
// 后注册的操作（商品、订单等），让已授权的工具调用被误拒。
func SetupAIRoutes(caps *wiring.Caps) aicontract.AIService {
	authorizedAPI := wiring.AuthorizedAPI(caps)
	adminPages := wiring.AdminPages(caps)
	db := wiring.DB(caps)
	toolRegistry := wiring.Tools(caps)
	mcpRoot := wiring.Router(caps)
	aiConfig := wiring.Must[sysconfigcontract.Service](caps, wiring.KeySysConfigService)
	dir := wiring.Must[aicontract.PermDirectory](caps, wiring.KeyPermDirectory)
	bindings := wiring.Must[*wiring.Slot[*mw.PermIndex]](caps, wiring.KeyAIBindings)
	if bindings != nil {
		// 索引只来自数据库策略：AI/MCP 入口据此校验令牌 scope 对应的路径是否真实存在。
		bindings.V = loadPermIndexFromPolicy()
	}
	routeBindings := &bindings.V

	svc := aiservice.NewService(aimodel.NewAIModel(db))
	if v, err := config.GetViper(); err == nil && v != nil {
		svc.SetCipherSecret(v.GetString("app.secret"))
	}

	callLog := aimodel.NewCallLogModel(db)
	svc.SetCallLogWriter(callLog)

	handle := NewHandle(svc)

	sessionSvc := aiservice.NewSessionService(aimodel.NewSessionModel(db))

	sessionSvc.SetChatPort(svc)

	// 两个执行入口（站内工具 Runner 与外部 MCP 端点）共用同一个授权闭包：
	// 都按「登记的真实路由绑定 + Casbin 主体/对象/方法」判断，缺一即拒绝。
	// 索引在全部登记完成后才填充；未填充/无绑定一律拒绝，执行期不读全局登记。
	authorize := RouteAuthorizer(routeBindings)
	if toolRegistry != nil {
		// 两个入口签名相同的函数类型不同名，显式转换以保证它们共享同一个闭包值。
		sessionSvc.SetToolProvider(&toolProvider{runner: mcp.NewRunner(toolRegistry, mcp.Authorizer(authorize))})
	}

	// 审计页与写入器共用同一个模型实例：同一张表、同一份 gorm 装配，
	// 分成两处各建一份只会让「谁负责那张表」多出第二个答案。
	toolCalls := aimodel.NewToolCallLogModel(db)
	sessionSvc.SetToolCallLogWriter(toolCalls)
	sessionSvc.SetToolCallLogReader(toolCalls)

	sessionSvc.SetCallLogReader(callLog)
	sessionHandle := NewSessionHandle(sessionSvc)

	tokenSvc := aiservice.NewAccessTokenService(aimodel.NewAccessTokenModel(db))
	tokenSvc.SetScopeValidator(func(ctx context.Context, p string) bool {
		// 令牌 scope 必须同时是「已启用的目录项」与「真实登记过路由的操作」：
		// 只看目录会放行没有执行入口的码，查询失败按拒绝处理。
		if dir == nil || routeBindings == nil || !(*routeBindings).Has(p) {
			return false
		}
		ok, err := dir.Exists(ctx, p)
		return err == nil && ok
	})
	tokenHandle := NewTokenHandle(tokenSvc)

	if mcpRoot != nil && toolRegistry != nil {
		recorder := aiservice.NewToolCallRecorder(toolCalls)
		endpoint := NewMcpEndpoint(tokenSvc, toolRegistry, recorder)
		endpoint.SetAccountAuthorizer(authorize)

		endpoint.SetConfigReader(aiConfig)
		mcpRoot.POST("/mcp", endpoint.Handle)
	}
	g := authorizedAPI.Group("/ai")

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

	SetupAIPages(authorizedAPI.Registry(), adminPages, svc, sessionSvc, tokenSvc, toolRegistry, aiConfig, dir)

	caps.Provide(aicontract.CapAIService, svc)
	return svc
}

// 写工具的幂等存储：表与实现在 ai 模块，别的模块只按接口取用。
func buildIdempotencyStore(caps *wiring.Caps) mcp.IdempotencyStore {
	return mcp.IdempotencyStore(aiservice.NewToolIdempotencyStore(aimodel.NewToolIdempotencyModel(wiring.DB(caps))))
}
