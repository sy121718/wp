package imbothttp

import (
	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	imbotdto "go_wp/internal/module/imbot/dto"
	imbotservice "go_wp/internal/module/imbot/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// Handle 是 imbot 模块唯一的主控制器，覆写机器人、绑定、汇报与页面出口。
type Handle struct {
	svc     *imbotservice.Service
	permDir admincontract.AuthzContextService
}

// NewHandle 构造 imbot 控制器。
func NewHandle(svc *imbotservice.Service, permDir admincontract.AuthzContextService) *Handle {
	return &Handle{svc: svc, permDir: permDir}
}

func (h *Handle) isSuper(c *web.Ctx) bool {
	if h == nil || h.permDir == nil {
		return false
	}
	ok, err := h.permDir.IsSuperAdmin(c.Context(), builtin.CurrentUserID(c))
	return err == nil && ok
}

func (h *Handle) ListBots(c *web.Ctx) (any, error) {
	return h.svc.ListBots(c.Context())
}

func (h *Handle) SaveBot(c *web.Ctx) error {
	req, err := binding.Form[imbotdto.BotFormReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.SaveBot(c.Context(), req)
	return err
}

func (h *Handle) DeleteBot(c *web.Ctx) error {
	req, err := binding.Form[imbotdto.BotIDReq](c)
	if err != nil {
		return err
	}
	return h.svc.DeleteBot(c.Context(), req.ID)
}

func (h *Handle) SetBotStatus(c *web.Ctx) error {
	req, err := binding.Form[imbotdto.BotStatusReq](c)
	if err != nil {
		return err
	}
	return h.svc.SetBotStatus(c.Context(), req)
}

func (h *Handle) TestBotSend(c *web.Ctx) error {
	req, err := binding.Form[imbotdto.BotTestReq](c)
	if err != nil {
		return err
	}
	return h.svc.TestBotSend(c.Context(), req)
}

func (h *Handle) ListBindings(c *web.Ctx) (any, error) {
	uid := builtin.CurrentUserID(c)
	isSuper := h.isSuper(c)

	return h.svc.ListBindings(c.Context(), uid, isSuper)
}

func (h *Handle) IssueBindCode(c *web.Ctx) (any, error) {
	_, err := binding.Form[imbotdto.BindCodeReq](c)
	if err != nil {
		return nil, err
	}

	uid := builtin.CurrentUserID(c)

	return h.svc.IssueBindCode(c.Context(), uid)
}

func (h *Handle) DeleteBinding(c *web.Ctx) error {
	req, err := binding.Form[imbotdto.BindingDeleteReq](c)
	if err != nil {
		return err
	}
	return h.svc.DeleteBinding(c.Context(), builtin.CurrentUserID(c), h.isSuper(c), req.ID)
}

func (h *Handle) DirectBind(c *web.Ctx) error {
	req, err := binding.Form[imbotdto.DirectBindReq](c)
	if err != nil {
		return err
	}
	return h.svc.DirectBindAdmin(c.Context(), builtin.CurrentUserID(c), h.isSuper(c), req)
}
