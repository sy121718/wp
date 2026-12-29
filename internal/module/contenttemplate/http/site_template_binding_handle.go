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

func (h *SiteTemplateBindingHandle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[contenttemplatedto.ListSiteTemplatesReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.ListBySite(c.Context(), req.ProjectID, req.SiteID)
}

func (h *SiteTemplateBindingHandle) Set(c *web.Ctx) (any, error) {
	req, err := binding.JSON[contenttemplatedto.BindSiteTemplateReq](c)
	if err != nil {
		return nil, err
	}

	return nil, h.svc.BindSiteDefault(c.Context(), req.ProjectID, req.SiteID, req.EntityType, req.TemplateRole, req.TemplateID)
}
