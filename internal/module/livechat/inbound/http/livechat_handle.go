package livechathttp

import (
	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	livechatservice "go_wp/internal/module/livechat/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/realtime"
	"go_wp/pkg/web"
)

const (
	ConversationsPageTemplate  = "admin/livechat/conversations.html"
	SettingsPageTemplate       = "admin/livechat/settings.html"
	ConvDetailFragmentTemplate = "admin/livechat/components/conversation_detail.html"
)

// Handle 是 livechat 模块控制器，负责营销客服工作台、设置页与访客悬浮球 API。
type Handle struct {
	svc     *livechatservice.Service
	permDir admincontract.AuthzContextService
	hub     *realtime.Hub
}

// NewHandle 构造 livechat 控制器。
func NewHandle(svc *livechatservice.Service, permDir admincontract.AuthzContextService, hub *realtime.Hub) *Handle {
	return &Handle{svc: svc, permDir: permDir, hub: hub}
}

func (h *Handle) perms(c *web.Ctx) livechatservice.PermissionsSnapshot {
	if h == nil || h.permDir == nil {
		return livechatservice.PermissionsSnapshot{}
	}
	codes, err := h.permDir.EffectivePermissionCodes(c.Request().Context(), builtin.CurrentUserID(c))
	if err != nil {
		return livechatservice.PermissionsSnapshot{}
	}
	return livechatservice.PermissionsFromCodes(codes)
}

func (h *Handle) ConversationsPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[livechatdto.ConvListQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.ConversationsPageData(c.Request().Context(), builtin.CurrentUserID(c), q, h.perms(c))
	if err != nil {
		return nil, err
	}
	return c.View(ConversationsPageTemplate, data), nil
}

func (h *Handle) SettingsPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[livechatdto.ProjectQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.SettingsPageData(c.Request().Context(), q.ProjectID, h.perms(c))
	if err != nil {
		return nil, err
	}
	return c.View(SettingsPageTemplate, data), nil
}

func (h *Handle) ListConversations(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[livechatdto.ConvListQuery](c)
	if err != nil {
		return nil, err
	}
	res, _, err := h.svc.ListConversations(c.Request().Context(), q)
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}

func (h *Handle) ConversationDetailFragment(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[livechatdto.ConvDetailQuery](c)
	if err != nil {
		return nil, err
	}
	if err := q.Validate(); err != nil {
		return nil, err
	}
	detail, err := h.svc.GetConversationDetail(c.Request().Context(), q.ProjectID, q.ID)
	if err != nil {
		return nil, err
	}
	applyDetailPerms(detail, h.perms(c))
	return c.Fragment(ConvDetailFragmentTemplate, detail), nil
}

func (h *Handle) AdminReply(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[livechatdto.AgentReplyReq](c)
	if err != nil {
		return nil, err
	}
	detail, err := h.svc.AdminReply(c.Request().Context(), builtin.CurrentUserID(c), req)
	if err != nil {
		return nil, err
	}
	applyDetailPerms(detail, h.perms(c))
	return c.Fragment(ConvDetailFragmentTemplate, detail), nil
}

func (h *Handle) AdminTakeover(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[livechatdto.ConvActionReq](c)
	if err != nil {
		return nil, err
	}
	detail, err := h.svc.AdminTakeover(c.Request().Context(), builtin.CurrentUserID(c), req)
	if err != nil {
		return nil, err
	}
	applyDetailPerms(detail, h.perms(c))
	return c.Fragment(ConvDetailFragmentTemplate, detail), nil
}

func (h *Handle) AdminReleaseToAI(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[livechatdto.ConvActionReq](c)
	if err != nil {
		return nil, err
	}
	detail, err := h.svc.AdminReleaseToAI(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	applyDetailPerms(detail, h.perms(c))
	return c.Fragment(ConvDetailFragmentTemplate, detail), nil
}

func (h *Handle) AdminClose(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[livechatdto.ConvActionReq](c)
	if err != nil {
		return nil, err
	}
	detail, err := h.svc.AdminClose(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	applyDetailPerms(detail, h.perms(c))
	return c.Fragment(ConvDetailFragmentTemplate, detail), nil
}

func (h *Handle) AdminDissolveRoom(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[livechatdto.ConvActionReq](c)
	if err != nil {
		return nil, err
	}
	detail, err := h.svc.AdminDissolveRoom(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	applyDetailPerms(detail, h.perms(c))
	return c.Fragment(ConvDetailFragmentTemplate, detail), nil
}

func (h *Handle) SetPresence(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[livechatdto.PresenceReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.SetAgentPresence(c.Request().Context(), builtin.CurrentUserID(c), req); err != nil {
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

func (h *Handle) GetSettings(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[livechatdto.ProjectQuery](c)
	if err != nil {
		return nil, err
	}
	st, err := h.svc.GetSettings(c.Request().Context(), q.ProjectID)
	if err != nil {
		return nil, err
	}
	return web.OK(st), nil
}

func (h *Handle) SaveSettings(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[livechatdto.SettingsSaveReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.SaveSettings(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(livechatenums.MsgLcSetSaved, "客服设置已保存"), nil
}

func applyDetailPerms(detail *livechatdto.ConversationDetailResp, p livechatservice.PermissionsSnapshot) {
	if detail == nil {
		return
	}
	detail.CanReply = detail.CanReply && p.CanReply
	detail.CanTakeover = detail.CanTakeover && p.CanTakeover
	detail.CanRelease = detail.CanRelease && p.CanRelease
	detail.CanClose = detail.CanClose && p.CanClose
	detail.CanDissolveRoom = detail.CanDissolveRoom && p.CanDissolveRoom
}
