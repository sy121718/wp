package imbothttp

import (
	"go_wp/internal/middleware/builtin"
	imbotdto "go_wp/internal/module/imbot/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

const (
	BotsPageTemplate       = "admin/imbot/bots.html"
	BotFormDrawerTemplate  = "admin/imbot/drawers/bot_form.html"
	BotTestDrawerTemplate  = "admin/imbot/drawers/bot_test.html"
	BotCapsDrawerTemplate  = "admin/imbot/drawers/bot_capabilities.html"
	BindPickerDrawerTpl    = "admin/imbot/drawers/binding_picker.html"
	BindCodeResultTemplate = "admin/imbot/components/bind_code_result.html"
	ReportsPageTemplate    = "admin/imbot/reports.html"
	ReportFormDrawerTpl    = "admin/imbot/drawers/report_form.html"
)

func (h *Handle) BotsPage(c *web.Ctx) (web.Result, error) {
	data, err := h.svc.BotsPageData(c.Request().Context(), builtin.CurrentUserID(c), h.isSuper(c))
	if err != nil {
		return nil, err
	}
	return c.View(BotsPageTemplate, data), nil
}

func (h *Handle) BotNewDrawer(c *web.Ctx) (web.Result, error) {
	data, err := h.svc.BotFormPageData(c.Request().Context(), "")
	if err != nil {
		return nil, err
	}
	return c.Fragment(BotFormDrawerTemplate, data), nil
}

func (h *Handle) BotEditDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.BotFormPageData(c.Request().Context(), q.ID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(BotFormDrawerTemplate, data), nil
}

func (h *Handle) BotTestDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.BotTestPageData(c.Request().Context(), q.ID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(BotTestDrawerTemplate, data), nil
}

func (h *Handle) ReportsPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.ReportsPageData(c.Request().Context(), q)
	if err != nil {
		return nil, err
	}
	return c.View(ReportsPageTemplate, data), nil
}

func (h *Handle) ReportNewDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.ReportFormPageData(c.Request().Context(), q)
	if err != nil {
		return nil, err
	}
	return c.Fragment(ReportFormDrawerTpl, data), nil
}

func (h *Handle) ReportEditDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.ReportFormPageData(c.Request().Context(), q)
	if err != nil {
		return nil, err
	}
	return c.Fragment(ReportFormDrawerTpl, data), nil
}

func (h *Handle) BotCapabilitiesDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.BotCapabilitiesPageData(c.Request().Context(), q.ID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(BotCapsDrawerTemplate, data), nil
}

func (h *Handle) DirectBindDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.BotEditQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.DirectBindDrawerData(c.Request().Context(), builtin.CurrentUserID(c), h.isSuper(c), q.ID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(BindPickerDrawerTpl, data), nil
}
