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

func (h *SiteHandle) List(c *web.Ctx) (any, error) {
	projectID := queryParam(c, "projectId")
	if projectID == "" {
		return nil, projectParamErr()
	}

	ctx := c.Request().Context()

	sites, err := h.svc.ListSites(ctx, projectID)
	if err != nil {
		return nil, err
	}

	return sites, nil
}

func (h *SiteHandle) Get(c *web.Ctx) (any, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	ctx := c.Request().Context()

	site, err := h.svc.GetSite(ctx, projectID, siteID)
	if err != nil {
		return nil, err
	}

	return site, nil
}

func (h *SiteHandle) Create(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.SiteCreateReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	site, err := h.svc.CreateSite(ctx, req)
	if err != nil {
		return nil, err
	}

	return site, nil
}

func (h *SiteHandle) ApplyAppearance(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.SiteAppearanceApplyReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	site, err := h.svc.ApplyAppearance(ctx, req)
	if err != nil {
		return nil, err
	}

	return site, nil
}

func (h *SiteHandle) Activate(c *web.Ctx) (any, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	ctx := c.Request().Context()

	err := h.svc.ActivateSite(ctx, projectID, siteID)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (h *SiteHandle) Disable(c *web.Ctx) (any, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	ctx := c.Request().Context()

	err := h.svc.DisableSite(ctx, projectID, siteID)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (h *SiteHandle) SetDefault(c *web.Ctx) (any, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	ctx := c.Request().Context()

	err := h.svc.SetDefaultSite(ctx, projectID, siteID)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (h *SiteHandle) DeleteDraft(c *web.Ctx) (any, error) {
	projectID := queryParam(c, "projectId")
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	ctx := c.Request().Context()

	err := h.svc.DeleteDraftSite(ctx, projectID, siteID)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (h *SiteHandle) BindDomain(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.SiteDomainBindReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	err = h.svc.BindDomain(ctx, req)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (h *SiteHandle) VerifyDomain(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()

	err := h.svc.VerifyDomainDNS(ctx, queryParam(c, "projectId"), c.Param("id"), c.Param("domain"), nil)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"verified": true}, nil
}

func (h *SiteHandle) UnbindDomain(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()

	err := h.svc.UnbindDomain(ctx, queryParam(c, "projectId"), c.Param("id"), c.Param("domain"))
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}
