package projecthttp

import (
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// SiteHandle 提供多前台站点与域名的后台数据接口。
type SiteHandle struct {
	svc *projectservice.SiteService
}

func NewSiteHandle(svc *projectservice.SiteService) *SiteHandle {
	return &SiteHandle{svc: svc}
}

func queryParam(c *web.Ctx, key string) string {
	return strings.TrimSpace(c.Request().URL.Query().Get(key))
}

func (h *SiteHandle) List(c *web.Ctx) {
	projectID := queryParam(c, "projectId")
	if projectID == "" {
		view.FailParam(c, projectErrScene)
		return
	}
	sites, err := h.svc.ListSites(c.Request().Context(), projectID)
	if err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, sites)
}

func (h *SiteHandle) Get(c *web.Ctx) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		view.FailParam(c, projectErrScene)
		return
	}
	site, err := h.svc.GetSite(c.Request().Context(), projectID, siteID)
	if err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, site)
}

func (h *SiteHandle) Create(c *web.Ctx) {
	req, err := binding.ParseJSON[projectdto.SiteCreateReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	site, err := h.svc.CreateSite(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, site)
}

func (h *SiteHandle) ApplyAppearance(c *web.Ctx) {
	req, err := binding.ParseJSON[projectdto.SiteAppearanceApplyReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	site, err := h.svc.ApplyAppearance(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, site)
}

func (h *SiteHandle) Activate(c *web.Ctx) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		view.FailParam(c, projectErrScene)
		return
	}
	if err := h.svc.ActivateSite(c.Request().Context(), projectID, siteID); err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, map[string]bool{"ok": true})
}

func (h *SiteHandle) Disable(c *web.Ctx) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		view.FailParam(c, projectErrScene)
		return
	}
	if err := h.svc.DisableSite(c.Request().Context(), projectID, siteID); err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, map[string]bool{"ok": true})
}

func (h *SiteHandle) SetDefault(c *web.Ctx) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		view.FailParam(c, projectErrScene)
		return
	}
	if err := h.svc.SetDefaultSite(c.Request().Context(), projectID, siteID); err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, map[string]bool{"ok": true})
}

func (h *SiteHandle) DeleteDraft(c *web.Ctx) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		view.FailParam(c, projectErrScene)
		return
	}
	if err := h.svc.DeleteDraftSite(c.Request().Context(), projectID, siteID); err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, map[string]bool{"ok": true})
}

func (h *SiteHandle) BindDomain(c *web.Ctx) {
	req, err := binding.ParseJSON[projectdto.SiteDomainBindReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	if err := h.svc.BindDomain(c.Request().Context(), req); err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, map[string]bool{"ok": true})
}

func (h *SiteHandle) VerifyDomain(c *web.Ctx) {
	if err := h.svc.VerifyDomainDNS(c.Request().Context(), queryParam(c, "projectId"), c.Param("id"), c.Param("domain"), nil); err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, map[string]bool{"verified": true})
}

func (h *SiteHandle) UnbindDomain(c *web.Ctx) {
	if err := h.svc.UnbindDomain(c.Request().Context(), queryParam(c, "projectId"), c.Param("id"), c.Param("domain")); err != nil {
		view.FailScene(c, projectErrScene, err)
		return
	}
	response.Success(c, map[string]bool{"ok": true})
}
