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

	return h.svc.MenuTree(c.Context(), req)
}

func (h *Handle) MenuDetail(c *web.Ctx) (any, error) {
	req, err := binding.Query[admindto.MenuDetailReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.MenuDetail(c.Context(), req)
}

func (h *Handle) MenusPage(c *web.Ctx) (any, error) {

	req, err := binding.Query[admindto.MenuPageListReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.MenuPage(c.Context(), req.Page, req.Limit, req.Keyword)
}

func (h *Handle) MenusNewDrawer(c *web.Ctx) (any, error) {

	return h.svc.MenuFormData(c.Context(), 0)
}

func (h *Handle) MenusEditDrawer(c *web.Ctx) (any, error) {

	req, err := binding.Query[admindto.MenuDetailReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.MenuFormData(c.Context(), req.ID)
}

func (h *Handle) MenusCreate(c *web.Ctx) error {
	req, err := binding.Form[admindto.MenuCreateReq](c)
	if err != nil {
		return err
	}

	return h.svc.MenuCreate(c.Context(), req)
}

func (h *Handle) MenusUpdate(c *web.Ctx) error {
	req, err := binding.Form[admindto.MenuUpdateReq](c)
	if err != nil {
		return err
	}

	return h.svc.MenuUpdate(c.Context(), req)
}

func (h *Handle) MenusDelete(c *web.Ctx) error {
	req, err := binding.Form[admindto.MenuDeleteReq](c)
	if err != nil {
		return err
	}

	return h.svc.MenuDelete(c.Context(), req)
}
