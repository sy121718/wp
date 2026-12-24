package projecthttp

import (
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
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

func (h *SiteHandle) List(c *web.Ctx) (web.Result, error) {
	projectID := queryParam(c, "projectId")
	if projectID == "" {
		return nil, projectParamErr()
	}
	sites, err := h.svc.ListSites(c.Request().Context(), projectID)
	if err != nil {
		return nil, err
	}
	return web.OK(sites), nil
}

func (h *SiteHandle) Get(c *web.Ctx) (web.Result, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}
	site, err := h.svc.GetSite(c.Request().Context(), projectID, siteID)
	if err != nil {
		return nil, err
	}
	return web.OK(site), nil
}

func (h *SiteHandle) Create(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.SiteCreateReq](c)
	if err != nil {
		return nil, err
	}
	site, err := h.svc.CreateSite(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(site), nil
}

func (h *SiteHandle) ApplyAppearance(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.SiteAppearanceApplyReq](c)
	if err != nil {
		return nil, err
	}
	site, err := h.svc.ApplyAppearance(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(site), nil
}

func (h *SiteHandle) Activate(c *web.Ctx) (web.Result, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}
	if err := h.svc.ActivateSite(c.Request().Context(), projectID, siteID); err != nil {
		return nil, err
	}
	return web.OK(map[string]bool{"ok": true}), nil
}

func (h *SiteHandle) Disable(c *web.Ctx) (web.Result, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}
	if err := h.svc.DisableSite(c.Request().Context(), projectID, siteID); err != nil {
		return nil, err
	}
	return web.OK(map[string]bool{"ok": true}), nil
}

func (h *SiteHandle) SetDefault(c *web.Ctx) (web.Result, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}
	if err := h.svc.SetDefaultSite(c.Request().Context(), projectID, siteID); err != nil {
		return nil, err
	}
	return web.OK(map[string]bool{"ok": true}), nil
}

func (h *SiteHandle) DeleteDraft(c *web.Ctx) (web.Result, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}
	if err := h.svc.DeleteDraftSite(c.Request().Context(), projectID, siteID); err != nil {
		return nil, err
	}
	return web.OK(map[string]bool{"ok": true}), nil
}

func (h *SiteHandle) BindDomain(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.SiteDomainBindReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.BindDomain(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.OK(map[string]bool{"ok": true}), nil
}

func (h *SiteHandle) VerifyDomain(c *web.Ctx) (web.Result, error) {
	if err := h.svc.VerifyDomainDNS(c.Request().Context(), queryParam(c, "projectId"), c.Param("id"), c.Param("domain"), nil); err != nil {
		return nil, err
	}
	return web.OK(map[string]bool{"verified": true}), nil
}

func (h *SiteHandle) UnbindDomain(c *web.Ctx) (web.Result, error) {
	if err := h.svc.UnbindDomain(c.Request().Context(), queryParam(c, "projectId"), c.Param("id"), c.Param("domain")); err != nil {
		return nil, err
	}
	return web.OK(map[string]bool{"ok": true}), nil
}
