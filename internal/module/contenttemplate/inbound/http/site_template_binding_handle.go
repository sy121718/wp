package contenttemplatehttp

import (
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// SiteTemplateBindingHandle 提供站点级默认内容模板绑定的 JSON API。
type SiteTemplateBindingHandle struct {
	svc *contenttemplateservice.SiteTemplateBindingService
}

func NewSiteTemplateBindingHandle(svc *contenttemplateservice.SiteTemplateBindingService) *SiteTemplateBindingHandle {
	return &SiteTemplateBindingHandle{svc: svc}
}

func (h *SiteTemplateBindingHandle) List(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[contenttemplatedto.ListSiteTemplatesReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListBySite(c.Request().Context(), req.ProjectID, req.SiteID)
	if err != nil {
		return nil, err
	}
	return web.OK(list), nil
}

func (h *SiteTemplateBindingHandle) Set(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[contenttemplatedto.BindSiteTemplateReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.BindSiteDefault(c.Request().Context(), req.ProjectID, req.SiteID, req.EntityType, req.TemplateRole, req.TemplateID); err != nil {
		return nil, err
	}
	return web.OK(nil), nil
}
