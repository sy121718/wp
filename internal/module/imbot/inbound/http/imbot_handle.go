package imbothttp

import (
	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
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
	ok, err := h.permDir.IsSuperAdmin(c.Request().Context(), builtin.CurrentUserID(c))
	return err == nil && ok
}

func (h *Handle) ListBots(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()

	data, err := h.svc.ListBots(ctx)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) SaveBot(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[imbotdto.BotFormReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.SaveBot(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(imbotenums.MsgImBotSaved, "机器人已保存"), nil
}

func (h *Handle) DeleteBot(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[imbotdto.BotIDReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteBot(c.Request().Context(), req.ID); err != nil {
		return nil, err
	}
	return web.SuccessMessage(imbotenums.MsgImBotDel, "机器人已删除"), nil
}

func (h *Handle) SetBotStatus(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[imbotdto.BotStatusReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SetBotStatus(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(imbotenums.MsgImStatusOk, "状态已更新"), nil
}

func (h *Handle) TestBotSend(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[imbotdto.BotTestReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.TestBotSend(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(imbotenums.MsgImTestSent, "测试消息已发送"), nil
}

func (h *Handle) ListBindings(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	uid := builtin.CurrentUserID(c)
	isSuper := h.isSuper(c)

	data, err := h.svc.ListBindings(ctx, uid, isSuper)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) IssueBindCode(c *web.Ctx) (any, error) {
	_, err := binding.Form[imbotdto.BindCodeReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()
	uid := builtin.CurrentUserID(c)

	data, err := h.svc.IssueBindCode(ctx, uid)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) DeleteBinding(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[imbotdto.BindingDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteBinding(c.Request().Context(), builtin.CurrentUserID(c), h.isSuper(c), req.ID); err != nil {
		return nil, err
	}
	return web.SuccessMessage(imbotenums.MsgImBindDel, "已解除 IM 绑定"), nil
}

func (h *Handle) DirectBind(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[imbotdto.DirectBindReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DirectBindAdmin(c.Request().Context(), builtin.CurrentUserID(c), h.isSuper(c), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(imbotenums.MsgImBindOk, "已完成 IM 绑定"), nil
}
