package livechathttp

import (
	"context"
	livechatenums "go_wp/internal/module/livechat/enums"
	"net/http"
	"time"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	imbotcontract "go_wp/internal/module/imbot/contract"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	livechattasks "go_wp/internal/module/livechat/inbound/tasks"
	livechatservice "go_wp/internal/module/livechat/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/realtime"
	"go_wp/pkg/web"
)

// LivechatDeps 是 livechat 模块唯一的装配依赖声明。
type LivechatDeps struct {
	Platform         *platform.Platform
	Secret           string
	Projects         projectcontract.ProjectReader
	ModuleSettings   projectcontract.ModuleSettingsPort
	AI               aicontract.AIService
	Knowledge        knowledgecontract.SearchService
	Admins           admincontract.AdminBasicReader
	RoleMembers      admincontract.RoleMemberReader
	PermDirectory    admincontract.AuthzContextService
	IMBridge         imbotcontract.BridgePort
	Hub              *realtime.Hub
	PublicMiddleware []web.Middleware
}

// LivechatModule 是 livechat 模块的装配结果。
type LivechatModule struct {
	Service *livechatservice.Service

	platform         *platform.Platform
	permDir          admincontract.AuthzContextService
	hub              *realtime.Hub
	publicMiddleware []web.Middleware
	tasks            []lifecycle.BackgroundTask
}

// NewLivechatModule 构造 livechat 服务与定时超时任务。
func NewLivechatModule(d LivechatDeps) *LivechatModule {
	permDir := d.PermDirectory
	var permCheck func(ctx context.Context, adminUserID uint64, permCode string) bool
	if permDir != nil {
		permCheck = func(ctx context.Context, adminUserID uint64, permCode string) bool {
			codes, err := permDir.EffectivePermissionCodes(ctx, adminUserID)
			if err != nil {
				return false
			}
			for _, code := range codes {
				if code == permCode {
					return true
				}
			}
			return false
		}
	}
	svc := livechatservice.NewService(livechatservice.ServiceDeps{
		DB:             d.Platform.DB,
		CookieSecret:   d.Secret,
		Projects:       d.Projects,
		ModuleSettings: d.ModuleSettings,
		AI:             d.AI,
		Knowledge:      d.Knowledge,
		Admins:         d.Admins,
		RoleMembers:    d.RoleMembers,
		IMBridge:       d.IMBridge,
		Hub:            d.Hub,
		PermCheck:      permCheck,
	})
	return &LivechatModule{
		Service:          svc,
		platform:         d.Platform,
		permDir:          d.PermDirectory,
		hub:              d.Hub,
		publicMiddleware: d.PublicMiddleware,
		tasks:            livechattasks.Tasks(svc),
	}
}

// Setup 挂载 livechat 的后台管理、营销工作台页面以及访客悬浮球公开接口。
func (m *LivechatModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	h := NewHandle(m.Service, m.permDir, m.hub)
	setupLivechatAdminAPI(m.platform, h)
	setupLivechatPages(m.platform.AdminPages, h)
	setupLivechatVisitorAPI(m.platform.Router, h, m.publicMiddleware)
}

// Tasks 返回由组合根统一启停的后台任务。
func (m *LivechatModule) Tasks() []lifecycle.BackgroundTask {
	if m == nil {
		return nil
	}
	return m.tasks
}

func setupLivechatAdminAPI(p *platform.Platform, h *Handle) {
	if p == nil || h == nil || p.API == nil {
		return
	}
	g := p.API.Group("/livechat").Scene("livechat")
	g.JSON().GET("/conversations", h.ListConversations)
	g.GET("/conversations/detail", h.ConversationDetailFragment).Fragment()
	g.POST("/reply", h.AdminReply).Fragment()
	g.POST("/takeover", h.AdminTakeover).Fragment()
	g.POST("/release", h.AdminReleaseToAI).Fragment()
	g.POST("/close", h.AdminClose).Fragment()
	g.POST("/dissolve-room", h.AdminDissolveRoom).Fragment()
	g.Fragment().POST("/presence", h.SetPresence)
	g.JSON().GET("/settings", h.GetSettings)
	g.SuccessFragment().POST("/settings", h.SaveSettings).OnSuccess(livechatenums.MsgLcSetSaved, "客服设置已保存")
	g.HandleWithProtocol(http.MethodGet, "/stream", web.ProtocolStream, mw.NoWriteTimeout, h.AdminStream)
}

func setupLivechatPages(pages *web.Router, h *Handle) {
	if pages == nil || h == nil {
		return
	}
	g := pages.Scene("livechat")
	g.GET("/livechat/conversations", mw.PageAuthz("/api/livechat/conversations"), h.ConversationsPage).Page().Name("admin.livechat.conversations")
	g.GET("/livechat/settings", mw.PageAuthz("/api/livechat/settings"), h.SettingsPage).Page().Name("admin.livechat.settings")
}

func setupLivechatVisitorAPI(router *web.Router, h *Handle, publicMW []web.Middleware) {
	if router == nil || h == nil {
		return
	}
	g := router.Group("/api/site/chat", publicMW...)
	g.JSON().GET("/config", mw.RequestRateLimitMiddleware(90, time.Minute), h.VisitorConfig)
	g.JSON().POST("/sessions", mw.RequestRateLimitMiddleware(20, time.Minute), h.VisitorOpenSession)
	g.JSON().GET("/sessions/:id/messages", mw.RequestRateLimitMiddleware(90, time.Minute), h.VisitorMessages)
	g.JSON().POST("/sessions/:id/messages", mw.RequestRateLimitMiddleware(30, time.Minute), h.VisitorSendMessage)
	g.JSON().POST("/sessions/:id/handoff", mw.RequestRateLimitMiddleware(10, time.Minute), h.VisitorHandoff)
	g.HandleWithProtocol(http.MethodGet, "/sessions/:id/stream", web.ProtocolStream, mw.RequestRateLimitMiddleware(30, time.Minute), mw.NoWriteTimeout, h.VisitorStream)
}
