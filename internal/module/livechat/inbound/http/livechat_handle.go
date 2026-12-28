package livechathttp

import (
	"go_wp/internal/middleware/builtin"
	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	livechatservice "go_wp/internal/module/livechat/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/realtime"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// Handle 是 livechat 模块控制器，负责营销客服工作台、设置页与访客悬浮球 API。
type Handle struct {
	svc *livechatservice.Service
	hub *realtime.Hub
}

// NewHandle 构造 livechat 控制器。
func NewHandle(svc *livechatservice.Service, hub *realtime.Hub) *Handle {
	return &Handle{svc: svc, hub: hub}
}

func (h *Handle) ConversationsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[livechatdto.ConvListQuery](c)
	if err != nil {
		return nil, err
	}

	uid := builtin.CurrentUserID(c)
	perms := livechatservice.PermissionsSnapshot{CanDetail: view.CanAccess(c, "/api/livechat/conversations/detail"), CanPresence: view.CanAccess(c, "/api/livechat/presence", "POST")}

	return h.svc.ConversationsPageData(c.Context(), uid, q, perms)
}

func (h *Handle) SettingsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[livechatdto.ProjectQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.SettingsPageData(c.Context(), q.ProjectID)
}

func (h *Handle) ConversationDetailFragment(c *web.Ctx) (any, error) {
	q, err := binding.Query[livechatdto.ConvDetailQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.GetConversationDetail(c.Context(), q.ProjectID, q.ID)
}

func (h *Handle) AdminReply(c *web.Ctx) (any, error) {
	req, err := binding.Form[livechatdto.AgentReplyReq](c)
	if err != nil {
		return nil, err
	}

	uid := builtin.CurrentUserID(c)

	return h.svc.AdminReply(c.Context(), uid, req)
}

func (h *Handle) AdminTakeover(c *web.Ctx) (any, error) {
	req, err := binding.Form[livechatdto.ConvActionReq](c)
	if err != nil {
		return nil, err
	}

	uid := builtin.CurrentUserID(c)

	return h.svc.AdminTakeover(c.Context(), uid, req)
}

func (h *Handle) AdminReleaseToAI(c *web.Ctx) (any, error) {
	req, err := binding.Form[livechatdto.ConvActionReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.AdminReleaseToAI(c.Context(), req)
}

func (h *Handle) AdminClose(c *web.Ctx) (any, error) {
	req, err := binding.Form[livechatdto.ConvActionReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.AdminClose(c.Context(), req)
}

func (h *Handle) AdminDissolveRoom(c *web.Ctx) (any, error) {
	req, err := binding.Form[livechatdto.ConvActionReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.AdminDissolveRoom(c.Context(), req)
}

func (h *Handle) SetPresence(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[livechatdto.PresenceReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.SetAgentPresence(c.Context(), builtin.CurrentUserID(c), req); err != nil {
		return nil, err
	}
	switch req.Presence {
	case livechatenums.PresenceOnline:
		return web.SuccessMessage("lcAgentOn", "在线"), nil
	case livechatenums.PresenceBusy:
		return web.SuccessMessage("lcAgentBusy", "忙碌"), nil
	case livechatenums.PresenceOffline:
		return web.SuccessMessage("lcAgentOff", "下线"), nil
	default:
		return web.SuccessMessage("lcAgentOn", "在线"), nil
	}
}

func (h *Handle) GetSettings(c *web.Ctx) (any, error) {
	q, err := binding.Query[livechatdto.ProjectQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.GetSettings(c.Context(), q.ProjectID)
}

func (h *Handle) SaveSettings(c *web.Ctx) error {
	req, err := binding.Form[livechatdto.SettingsSaveReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.SaveSettings(c.Context(), req)
	return err
}
