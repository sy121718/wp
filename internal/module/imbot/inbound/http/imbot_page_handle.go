package imbothttp

import (
	"go_wp/internal/middleware/builtin"
	imbotdto "go_wp/internal/module/imbot/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) BotsPage(c *web.Ctx) (web.Result, error) {
	return c.Respond(h.svc.BotsPageData(c.Request().Context(), builtin.CurrentUserID(c), h.isSuper(c)))
}

func (h *Handle) BotNewDrawer(c *web.Ctx) (web.Result, error) {
	return c.Respond(h.svc.BotFormPageData(c.Request().Context(), ""))
}

func (h *Handle) BotEditDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.BotFormPageData(c.Request().Context(), q.ID))
}

func (h *Handle) BotTestDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.BotTestPageData(c.Request().Context(), q.ID))
}

func (h *Handle) ReportsPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.ReportsPageData(c.Request().Context(), q))
}

func (h *Handle) ReportNewDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.ReportFormPageData(c.Request().Context(), q))
}

func (h *Handle) ReportEditDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.ReportFormPageData(c.Request().Context(), q))
}

func (h *Handle) BotCapabilitiesDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.BotCapabilitiesPageData(c.Request().Context(), q.ID))
}

func (h *Handle) DirectBindDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.DirectBindDrawerData(c.Request().Context(), builtin.CurrentUserID(c), h.isSuper(c), q.ID))
}
