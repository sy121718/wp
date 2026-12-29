package projecthttp

import (
	"strings"

	"go_wp/config"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type siteAdminHandle struct {
	projects *projectservice.Service
	sites    *projectservice.SiteService
}

func (h *siteAdminHandle) SiteListPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.SiteQuery](c)
	if err != nil {
		return nil, err
	}
	return h.sites.SiteManagement(c.Context(), h.projects, strings.TrimSpace(q.ProjectID))
}

func (h *siteAdminHandle) NewSiteDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.SiteQuery](c)
	if err != nil {
		return nil, err
	}
	return projectservice.SiteCreation(c.Context(), h.projects, q.ProjectID)
}

func (h *siteAdminHandle) EditSiteDrawer(c *web.Ctx) (any, error) {
	return h.loadSiteFromQuery(c)
}

func (h *siteAdminHandle) loadSiteFromQuery(c *web.Ctx) (*projectdto.SiteResp, error) {
	q, err := binding.Query[projectdto.SiteQuery](c)
	if err != nil {
		return nil, err
	}
	projectID, siteID := strings.TrimSpace(q.ProjectID), strings.TrimSpace(q.SiteID)
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}
	site, err := h.sites.GetSite(c.Context(), projectID, siteID)
	if err != nil {
		return nil, err
	}
	if site == nil {
		return nil, projectParamErr()
	}
	return site, nil
}

func (h *siteAdminHandle) UpdateSite(c *web.Ctx) error {
	form, err := binding.Form[projectdto.SiteUpdateForm](c)
	if err != nil {
		return err
	}

	return h.sites.UpdateSiteForm(c.Context(), form)
}

func (h *siteAdminHandle) SiteDomainsDrawer(c *web.Ctx) (any, error) {
	site, err := h.loadSiteFromQuery(c)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"Site":         site,
		"CaddyBuiltIn": config.CaddyBuiltIn,
	}, nil
}

func (h *siteAdminHandle) CreateSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteCreateForm](c)
	if err != nil {
		return nil, err
	}
	cerr := h.sites.CreateSiteForm(c.Context(), form)
	if cerr != nil {
		return nil, cerr
	}
	return h.sites.SiteManagement(c.Context(), h.projects, form.ProjectID)
}

func (h *siteAdminHandle) ActivateSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if aerr := h.sites.ActivateSite(c.Context(), form.ProjectID, form.SiteID); aerr != nil {
		return nil, aerr
	}
	return h.sites.SiteManagement(c.Context(), h.projects, form.ProjectID)
}

func (h *siteAdminHandle) DisableSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if derr := h.sites.DisableSite(c.Context(), form.ProjectID, form.SiteID); derr != nil {
		return nil, derr
	}
	return h.sites.SiteManagement(c.Context(), h.projects, form.ProjectID)
}

func (h *siteAdminHandle) SetDefaultSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if derr := h.sites.SetDefaultSite(c.Context(), form.ProjectID, form.SiteID); derr != nil {
		return nil, derr
	}
	return h.sites.SiteManagement(c.Context(), h.projects, form.ProjectID)
}

func (h *siteAdminHandle) DeleteDraftSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if derr := h.sites.DeleteDraftSite(c.Context(), form.ProjectID, form.SiteID); derr != nil {
		return nil, derr
	}
	return h.sites.SiteManagement(c.Context(), h.projects, form.ProjectID)
}

func (h *siteAdminHandle) BindDomain(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	isPrimary := form.IsPrimary == "1" || form.IsPrimary == "true" || form.IsPrimary == "on"
	if berr := h.sites.BindDomain(c.Context(), &projectdto.SiteDomainBindReq{
		ProjectID: strings.TrimSpace(form.ProjectID), SiteID: strings.TrimSpace(form.SiteID),
		Domain: strings.TrimSpace(form.Domain), IsPrimary: isPrimary,
	}); berr != nil {
		return nil, berr
	}
	return h.sites.SiteManagement(c.Context(), h.projects, form.ProjectID)
}

func (h *siteAdminHandle) CheckDomain(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	res, cerr := h.sites.CheckDomainDNS(c.Context(), form.ProjectID, form.SiteID, form.Domain, c.Request().Host, nil)
	if cerr != nil {
		return nil, cerr
	}
	return map[string]any{
		"Check": res,
	}, nil
}

func (h *siteAdminHandle) VerifyDomain(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if verr := h.sites.VerifyDomainDNS(c.Context(), form.ProjectID, form.SiteID, form.Domain, nil); verr != nil {
		return nil, verr
	}
	return h.sites.SiteManagement(c.Context(), h.projects, form.ProjectID)
}

func (h *siteAdminHandle) UnbindDomain(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if uerr := h.sites.UnbindDomain(c.Context(), form.ProjectID, form.SiteID, form.Domain); uerr != nil {
		return nil, uerr
	}
	return h.sites.SiteManagement(c.Context(), h.projects, form.ProjectID)
}

func (h *siteAdminHandle) SiteThemeDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.SiteQuery](c)
	if err != nil {
		return nil, err
	}
	return h.sites.SiteThemeOptions(c.Context(), h.projects, q)
}

func (h *siteAdminHandle) ApplyAppearance(c *web.Ctx) error {
	form, err := binding.Form[projectdto.SiteThemeForm](c)
	if err != nil {
		return err
	}
	_, err = h.sites.ApplyAppearance(c.Context(), &projectdto.SiteAppearanceApplyReq{
		ProjectID: form.ProjectID, SiteID: form.SiteID, ThemeID: form.ThemeID, ExpectedVersion: form.ExpectedVersion,
	})
	return err
}
