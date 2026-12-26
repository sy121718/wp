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

func (h *SiteHandle) List(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.ProjectIDQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(q.ProjectID)
	if projectID == "" {
		return nil, projectParamErr()
	}

	return h.svc.ListSites(c.Context(), projectID)
}

func (h *SiteHandle) Get(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.ProjectIDQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(q.ProjectID)
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	return h.svc.GetSite(c.Context(), projectID, siteID)
}

func (h *SiteHandle) Create(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.SiteCreateReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.CreateSite(c.Context(), req)
}

func (h *SiteHandle) ApplyAppearance(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.SiteAppearanceApplyReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.ApplyAppearance(c.Context(), req)
}

func (h *SiteHandle) Activate(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.ProjectIDQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(q.ProjectID)
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	err = h.svc.ActivateSite(c.Context(), projectID, siteID)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (h *SiteHandle) Disable(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.ProjectIDQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(q.ProjectID)
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	err = h.svc.DisableSite(c.Context(), projectID, siteID)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (h *SiteHandle) SetDefault(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.ProjectIDQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(q.ProjectID)
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	err = h.svc.SetDefaultSite(c.Context(), projectID, siteID)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (h *SiteHandle) DeleteDraft(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.ProjectIDQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(q.ProjectID)
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	err = h.svc.DeleteDraftSite(c.Context(), projectID, siteID)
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

	err = h.svc.BindDomain(c.Context(), req)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (h *SiteHandle) VerifyDomain(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.ProjectIDQuery](c)
	if err != nil {
		return nil, err
	}
	err = h.svc.VerifyDomainDNS(c.Context(), strings.TrimSpace(q.ProjectID), c.Param("id"), c.Param("domain"), nil)
	if err != nil {
		return nil, err
	}

	return map[string]bool{"verified": true}, nil
}

func (h *SiteHandle) UnbindDomain(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.ProjectIDQuery](c)
	if err != nil {
		return nil, err
	}
	err = h.svc.UnbindDomain(c.Context(), strings.TrimSpace(q.ProjectID), c.Param("id"), c.Param("domain"))
	if err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}
