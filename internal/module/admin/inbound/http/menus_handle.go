package adminhttp

import (
	admindto "go_wp/internal/module/admin/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) MenuTree(c *web.Ctx) (any, error) {
	req, err := binding.Query[admindto.MenuTreeReq](c)
	if err != nil {
		return nil, err
	}

	return h.menu.MenuTree(c.Context(), req)
}

func (h *Handle) MenuDetail(c *web.Ctx) (any, error) {
	req, err := binding.Query[admindto.MenuDetailReq](c)
	if err != nil {
		return nil, err
	}

	return h.menu.MenuDetail(c.Context(), req)
}

func (h *Handle) MenuCreate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[admindto.MenuCreateReq](c)
	if err != nil {
		return nil, err
	}

	return nil, h.menu.MenuCreate(c.Context(), req)
}

func (h *Handle) MenuUpdate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[admindto.MenuUpdateReq](c)
	if err != nil {
		return nil, err
	}

	return nil, h.menu.MenuUpdate(c.Context(), req)
}

func (h *Handle) MenuDelete(c *web.Ctx) (any, error) {
	req, err := binding.JSON[admindto.MenuDeleteReq](c)
	if err != nil {
		return nil, err
	}

	return nil, h.menu.MenuDelete(c.Context(), req)
}

func (h *Handle) MenusPage(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")

	req, err := binding.Query[admindto.MenuPageListReq](c)
	if err != nil {
		return nil, err
	}

	data, err := h.menu.MenuPage(c.Context(), req.Page, req.Limit, req.Keyword)
	if err != nil {
		return nil, err
	}

	return c.Respond(data, nil)
}

func (h *Handle) MenusNewDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")

	data, err := h.menu.MenuFormData(c.Context(), 0)
	if err != nil {
		return nil, err
	}

	return c.Respond(data, nil)
}

func (h *Handle) MenusEditDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")

	req, err := binding.Query[admindto.MenuDetailReq](c)
	if err != nil {
		return nil, err
	}

	data, err := h.menu.MenuFormData(c.Context(), req.ID)
	if err != nil {
		return nil, err
	}

	return c.Respond(data, nil)
}

func (h *Handle) MenusCreate(c *web.Ctx) error {
	req, err := binding.Form[admindto.MenuCreateReq](c)
	if err != nil {
		return err
	}

	return h.menu.MenuCreate(c.Context(), req)
}

func (h *Handle) MenusUpdate(c *web.Ctx) error {
	req, err := binding.Form[admindto.MenuUpdateReq](c)
	if err != nil {
		return err
	}

	return h.menu.MenuUpdate(c.Context(), req)
}

func (h *Handle) MenusDelete(c *web.Ctx) error {
	req, err := binding.Form[admindto.MenuDeleteReq](c)
	if err != nil {
		return err
	}

	err = checkBulkDeleteOverLimit(req.IDList())
	if err != nil {
		return err
	}

	return h.menu.MenuDelete(c.Context(), req)
}
