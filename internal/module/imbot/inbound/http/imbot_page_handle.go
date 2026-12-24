package imbothttp

import (
	"go_wp/internal/middleware/builtin"
	imbotdto "go_wp/internal/module/imbot/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) BotsPage(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	uid := builtin.CurrentUserID(c)
	isSuper := h.isSuper(c)

	data, err := h.svc.BotsPageData(ctx, uid, isSuper)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) BotNewDrawer(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()

	data, err := h.svc.BotFormPageData(ctx, "")
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) BotEditDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.BotFormPageData(ctx, q.ID)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) BotTestDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.BotTestPageData(ctx, q.ID)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) ReportsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.ReportsPageData(ctx, q)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) ReportNewDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.ReportFormPageData(ctx, q)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) ReportEditDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.ReportFormPageData(ctx, q)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) BotCapabilitiesDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.BotCapabilitiesPageData(ctx, q.ID)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) DirectBindDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()
	uid := builtin.CurrentUserID(c)
	isSuper := h.isSuper(c)

	data, err := h.svc.DirectBindDrawerData(ctx, uid, isSuper, q.ID)
	if err != nil {
		return nil, err
	}

	return data, nil
}
