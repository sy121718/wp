package adminhttp

import (
	admindto "go_wp/internal/module/admin/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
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
	return c.Respond(h.menu.MenuPage(c.Request().Context(), req.Page, req.Limit, req.Keyword))
}

func (h *Handle) MenusNewDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	return c.Respond(h.menu.MenuFormData(c.Request().Context(), 0))
}

func (h *Handle) MenusEditDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Query[admindto.MenuDetailReq](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.menu.MenuFormData(c.Request().Context(), req.ID))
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
	if err := checkBulkDeleteOverLimit(req.IDList()); err != nil {
		return nil, err
	}
	if err := h.menu.MenuDelete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
