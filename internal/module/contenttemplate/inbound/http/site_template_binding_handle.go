package contenttemplatehttp

import (
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// SiteTemplateBindingHandle 提供站点级默认内容模板绑定的 JSON API。
type SiteTemplateBindingHandle struct {
	svc *contenttemplateservice.SiteTemplateBindingService
}

func NewSiteTemplateBindingHandle(svc *contenttemplateservice.SiteTemplateBindingService) *SiteTemplateBindingHandle {
	return &SiteTemplateBindingHandle{svc: svc}
}

func (h *SiteTemplateBindingHandle) List(c *web.Ctx) {
	req, err := binding.ParseQuery[contenttemplatedto.ListSiteTemplatesReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	list, err := h.svc.ListBySite(c.Request().Context(), req.ProjectID, req.SiteID)
	if err != nil {
		pageview.FailScene(c, "contenttemplate", err)
		return
	}
	response.Success(c, list)
}

func (h *SiteTemplateBindingHandle) Set(c *web.Ctx) {
	req, err := binding.ParseJSON[contenttemplatedto.BindSiteTemplateReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	if err := h.svc.BindSiteDefault(c.Request().Context(), req.ProjectID, req.SiteID, req.EntityType, req.TemplateRole, req.TemplateID); err != nil {
		pageview.FailScene(c, "contenttemplate", err)
		return
	}
	response.Success(c, nil)
}
