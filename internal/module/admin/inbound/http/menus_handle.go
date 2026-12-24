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

	ctx := c.Request().Context()

	data, err := h.menu.MenuTree(ctx, req)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) MenuDetail(c *web.Ctx) (any, error) {
	req, err := binding.Query[admindto.MenuDetailReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.menu.MenuDetail(ctx, req)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) MenuCreate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[admindto.MenuCreateReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	err = h.menu.MenuCreate(ctx, req)
	if err != nil {
		return nil, err
	}

	return nil, nil
}

func (h *Handle) MenuUpdate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[admindto.MenuUpdateReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	err = h.menu.MenuUpdate(ctx, req)
	if err != nil {
		return nil, err
	}

	return nil, nil
}

func (h *Handle) MenuDelete(c *web.Ctx) (any, error) {
	req, err := binding.JSON[admindto.MenuDeleteReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	err = h.menu.MenuDelete(ctx, req)
	if err != nil {
		return nil, err
	}

	return nil, nil
}

func (h *Handle) MenusPage(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")

	req, err := binding.Query[admindto.MenuPageListReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.menu.MenuPage(ctx, req.Page, req.Limit, req.Keyword)
	if err != nil {
		return nil, err
	}

	return c.Respond(data, nil)
}

func (h *Handle) MenusNewDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")

	ctx := c.Request().Context()

	data, err := h.menu.MenuFormData(ctx, 0)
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

	ctx := c.Request().Context()

	data, err := h.menu.MenuFormData(ctx, req.ID)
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

	ctx := c.Request().Context()

	err = h.menu.MenuCreate(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) MenusUpdate(c *web.Ctx) error {
	req, err := binding.Form[admindto.MenuUpdateReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.menu.MenuUpdate(ctx, req)
	if err != nil {
		return err
	}

	return nil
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

	ctx := c.Request().Context()

	err = h.menu.MenuDelete(ctx, req)
	if err != nil {
		return err
	}

	return nil
}
