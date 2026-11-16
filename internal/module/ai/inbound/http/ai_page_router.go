package aihttp

import (
	pageview "go_wp/pkg/view"
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	aicontract "go_wp/internal/module/ai/contract"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
)

func SetupAIPages(reg *mw.Registry, adminPages *gin.RouterGroup, svc aicontract.AIService,
	sessionSvc *aiservice.SessionService, tokenSvc *aiservice.AccessTokenService,
	toolRegistry *mcp.Registry, aiConfig sysconfigcontract.Service, dir aicontract.PermDirectory) {
	if adminPages == nil {
		return
	}
	sessionPage := NewSessionPageHandle(sessionSvc, svc)

	auditPage := NewAuditPageHandle(sessionSvc)

	mcpPage := NewMcpPageHandle(tokenSvc, toolRegistry)
	mcpPage.SetPermDirectory(dir)

	mcpPage.SetConfigService(aiConfig)
	adminPages.GET("/ai/mcp", mw.PageAuthz("/api/ai/token/list"), pageview.Slot(McpPageTemplate, pageview.RenderPage), mcpPage.Page)

	// 令牌的生成 / 撤销 / 对外接入点开关都只有 /api 一条入口（ai_router.go 的
	// /ai/token/{create,revoke,toggle}）：页面侧的 POST 双轨已经清退。

	// 老地址：532 迁移把「AI 模型」菜单并进了 /admin/ai/sessions?tab=models，
	// 这条留着只为旧书签不 404，渲染的是同一个页面（不发 302）。
	adminPages.GET("/ai/providers", mw.PageAuthz("/api/ai/provider/list"), pageview.Slot(SessionsPageTemplate, pageview.RenderPage), sessionPage.ProvidersPage)

	// 供应商与模型的写操作只有 /api 一条入口（见 ai_router.go 的 /ai/provider/*）：
	// 页面侧的 POST 双轨已经清退 —— 同一件事有两个 URL 就必然有两份绑定与两份出口，
	// 前端也永远不知道哪一条才是真的。写基座直接打 /api，这里不再保留转发路由。

	adminPages.GET("/ai/sessions", mw.PageAuthz("/api/ai/session/list"), pageview.Slot(SessionsPageTemplate, pageview.RenderPage), sessionPage.SessionsPage)

	// 工具调用审计是独立页：它读的是**当前登录人**的流水，和会话列表的聚合口径不同，
	// 不塞进会话页当第三个标签。
	// view.HTMLPage 是协议声明：这条路由回的是整页 HTML，失败也必须是 HTML 错误页
	// （pkg/view 的共享失败写出器按标记选择出口，不看 Accept / HX-Request）。
	adminPages.GET("/ai/audit", pageview.HTMLPage, mw.PageAuthz("/api/ai/toolcall/list"), pageview.Slot(AuditPageTemplate, pageview.RenderPage), auditPage.Page)

	// 会话的 append / rename / archive / fold / send 同样只有 /api 一条入口
	// （ai_router.go 的 /ai/session/* 与 /ai/chat）。

	// 例外：SSE。它是字节流（AGENTS「响应协议」：字节流直接写 body 后 return ErrHandled），
	// 不是 {code,message,data} 的 JSON 出口 —— 流式响应没法先给一个 JSON 信封。
	// 所以这条留在页面组上，但它读的仍是 /api/ai/chat 的权限点。
	adminPages.POST("/ai/ask/stream", builtin.CasbinMiddlewareForPath("/api/ai/chat"), sessionPage.FabAskStream)

	adminPages.GET("/ai/fab/history", builtin.CasbinMiddlewareForPathAs("/api/ai/session/events", http.MethodGet), sessionPage.FabHistory)

}

const (
	McpPageTemplate = "admin/ai/mcp"

	SessionsPageTemplate = "admin/ai/sessions"

	AuditPageTemplate = "admin/ai/audit"

	ProviderPickerPartialTemplate = "admin/ai/provider_picker"
)
