package imbothttp

import (
	"go_wp/internal/middleware/builtin"
	imbotdto "go_wp/internal/module/imbot/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) BotsPage(c *web.Ctx) (any, error) {
	uid := builtin.CurrentUserID(c)
	isSuper := h.isSuper(c)

	return h.svc.BotsPageData(c.Context(), uid, isSuper)
}

func (h *Handle) BotNewDrawer(c *web.Ctx) (any, error) {
	return h.svc.BotFormPageData(c.Context(), "")
}

func (h *Handle) BotEditDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.BotFormPageData(c.Context(), q.ID)
}

func (h *Handle) BotTestDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.BotTestPageData(c.Context(), q.ID)
}

func (h *Handle) ReportsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.ReportsPageData(c.Context(), q)
}

func (h *Handle) ReportNewDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.ReportFormPageData(c.Context(), q)
}

func (h *Handle) ReportEditDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.ReportFormPageData(c.Context(), q)
}

func (h *Handle) BotCapabilitiesDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.BotCapabilitiesPageData(c.Context(), q.ID)
}

func (h *Handle) DirectBindDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}

	uid := builtin.CurrentUserID(c)
	isSuper := h.isSuper(c)

	return h.svc.DirectBindDrawerData(c.Context(), uid, isSuper, q.ID)
}
