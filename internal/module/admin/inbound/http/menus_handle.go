package adminhttp

import (
	admindto "go_wp/internal/module/admin/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

const (
	MenusPageTemplate      = "admin/system/menus"
	MenuFormDrawerTemplate = "admin/system/drawers/menu_form.html"
)

func (h *Handle) MenuTree(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[admindto.MenuTreeReq](c)
	if err != nil {
		return nil, err
	}
	data, err := h.menu.MenuTree(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}

func (h *Handle) MenuDetail(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[admindto.MenuDetailReq](c)
	if err != nil {
		return nil, err
	}
	data, err := h.menu.MenuDetail(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}

func (h *Handle) MenuCreate(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[admindto.MenuCreateReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.menu.MenuCreate(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.OK(nil), nil
}

func (h *Handle) MenuUpdate(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[admindto.MenuUpdateReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.menu.MenuUpdate(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.OK(nil), nil
}

func (h *Handle) MenuDelete(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[admindto.MenuDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.menu.MenuDelete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.OK(nil), nil
}

func (h *Handle) MenusPage(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Query[admindto.MenuPageListReq](c)
	if err != nil {
		return nil, err
	}
	data, err := h.menu.MenuPage(c.Request().Context(), req.Page, req.Limit, req.Keyword)
	if err != nil {
		return nil, err
	}
	return c.View(MenusPageTemplate, data), nil
}

func (h *Handle) MenusNewDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	data, err := h.menu.MenuFormData(c.Request().Context(), 0)
	if err != nil {
		return nil, err
	}
	return c.Fragment(MenuFormDrawerTemplate, data), nil
}

func (h *Handle) MenusEditDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Query[admindto.MenuDetailReq](c)
	if err != nil {
		return nil, err
	}
	data, err := h.menu.MenuFormData(c.Request().Context(), req.ID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(MenuFormDrawerTemplate, data), nil
}

func (h *Handle) MenusCreate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.MenuCreateReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.menu.MenuCreate(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) MenusUpdate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.MenuUpdateReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.menu.MenuUpdate(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) MenusDelete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.MenuDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return nil, nil
	}
	if err := h.menu.MenuDelete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
