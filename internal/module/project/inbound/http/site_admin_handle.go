package projecthttp

import (
	"context"
	"strings"

	"go_wp/config"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

type siteAdminHandle struct {
	projects projectcontract.ProjectService
	sites    *projectservice.SiteService
}

func (h *siteAdminHandle) sitesData(c *web.Ctx, projectID string) (*projectdto.SiteManagePageResp, error) {
	ctx := c.Context()
	data := &projectdto.SiteManagePageResp{
		CaddyBuiltIn: config.CaddyBuiltIn,
	}
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	data.Projects = projects
	selected := projectcontract.PickSelected(projectID, data.Projects)
	data.SelectedProjectID = selected
	data.NoProjectEmpty = len(data.Projects) == 0
	if selected != "" {
		sites, serr := h.sites.ListSites(ctx, selected)
		if serr != nil {
			return nil, serr
		}
		themes, terr := h.projects.ListThemes(ctx, selected)
		if terr != nil {
			return nil, terr
		}
		data.Sites = sites
		data.Themes = themes
	}
	return data, nil
}

func (h *siteAdminHandle) SiteListPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.SiteQuery](c)
	if err != nil {
		return nil, err
	}
	return h.sitesData(c, strings.TrimSpace(q.ProjectID))
}

func (h *siteAdminHandle) NewSiteDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.SiteQuery](c)
	if err != nil {
		return nil, err
	}
	return h.buildNewSiteDrawerData(c.Context(), strings.TrimSpace(q.ProjectID))
}

func (h *siteAdminHandle) buildNewSiteDrawerData(ctx context.Context, projectID string) (*projectdto.SiteManagePageResp, error) {
	data := &projectdto.SiteManagePageResp{CaddyBuiltIn: config.CaddyBuiltIn}
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	data.Projects = projects
	selected := projectcontract.PickSelected(projectID, data.Projects)
	data.SelectedProjectID = selected
	if selected != "" {
		themes, terr := h.projects.ListThemes(ctx, selected)
		if terr != nil {
			return nil, terr
		}
		data.Themes = themes
	}
	return data, nil
}

func (h *siteAdminHandle) EditSiteDrawer(c *web.Ctx) (any, error) {
	site, err := h.loadSiteFromQuery(c)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"Site":             site,
		"EnabledLangsText": strings.Join(site.EnabledLangs, ","),
	}, nil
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

	rawSettings, merr := json.Marshal(map[string]any{
		"siteDesc": strings.TrimSpace(form.SiteDesc),
	})
	if merr != nil {
		return projectParamErr()
	}

	_, uerr := h.sites.UpdateSite(c.Context(), &projectdto.SiteUpdateReq{
		ID:              strings.TrimSpace(form.SiteID),
		ProjectID:       strings.TrimSpace(form.ProjectID),
		Name:            strings.TrimSpace(form.Name),
		DefaultLang:     strings.TrimSpace(form.DefaultLang),
		EnabledLangs:    splitLangsCSV(form.EnabledLangs),
		Settings:        rawSettings,
		ExpectedVersion: form.ExpectedVersion,
	})
	return uerr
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

func splitLangsCSV(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (h *siteAdminHandle) CreateSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteCreateForm](c)
	if err != nil {
		return nil, err
	}
	_, cerr := h.sites.CreateSite(c.Context(), &projectdto.SiteCreateReq{
		ProjectID: strings.TrimSpace(form.ProjectID), Code: strings.TrimSpace(form.Code),
		Name: strings.TrimSpace(form.Name), PrimaryDomain: strings.TrimSpace(form.PrimaryDomain),
		ThemeID: strings.TrimSpace(form.ThemeID), DefaultLang: strings.TrimSpace(form.DefaultLang),
		EnabledLangs: splitLangsCSV(form.EnabledLangs),
	})
	if cerr != nil {
		return nil, cerr
	}
	return h.sitesData(c, form.ProjectID)
}

func (h *siteAdminHandle) ActivateSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if aerr := h.sites.ActivateSite(c.Context(), form.ProjectID, form.SiteID); aerr != nil {
		return nil, aerr
	}
	return h.sitesData(c, form.ProjectID)
}

func (h *siteAdminHandle) DisableSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if derr := h.sites.DisableSite(c.Context(), form.ProjectID, form.SiteID); derr != nil {
		return nil, derr
	}
	return h.sitesData(c, form.ProjectID)
}

func (h *siteAdminHandle) SetDefaultSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if derr := h.sites.SetDefaultSite(c.Context(), form.ProjectID, form.SiteID); derr != nil {
		return nil, derr
	}
	return h.sitesData(c, form.ProjectID)
}

func (h *siteAdminHandle) DeleteDraftSite(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if derr := h.sites.DeleteDraftSite(c.Context(), form.ProjectID, form.SiteID); derr != nil {
		return nil, derr
	}
	return h.sitesData(c, form.ProjectID)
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
	return h.sitesData(c, form.ProjectID)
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
	return h.sitesData(c, form.ProjectID)
}

func (h *siteAdminHandle) UnbindDomain(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if uerr := h.sites.UnbindDomain(c.Context(), form.ProjectID, form.SiteID, form.Domain); uerr != nil {
		return nil, uerr
	}
	return h.sitesData(c, form.ProjectID)
}

func (h *siteAdminHandle) ApplyAppearance(c *web.Ctx) (any, error) {
	form, err := binding.Form[projectdto.SiteActionForm](c)
	if err != nil {
		return nil, err
	}
	if _, aerr := h.sites.ApplyAppearance(c.Context(), &projectdto.SiteAppearanceApplyReq{
		ProjectID: strings.TrimSpace(form.ProjectID), SiteID: strings.TrimSpace(form.SiteID),
		ThemeID: strings.TrimSpace(form.ThemeID),
	}); aerr != nil {
		return nil, aerr
	}
	return h.sitesData(c, form.ProjectID)
}
