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
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const SiteManagePageTemplate = "admin/project/sites"

const siteManagePanelTemplate = "admin/project/components/sites_panel"
const siteNewDrawerTemplate = "admin/project/drawers/site_new"
const siteEditDrawerTemplate = "admin/project/drawers/site_edit"
const siteDomainsDrawerTemplate = "admin/project/drawers/site_domains"
const siteDomainCheckTemplate = "admin/project/components/site_domain_check"

type siteAdminHandle struct {
	projects projectcontract.ProjectService
	sites    *projectservice.SiteService
}

func (h *siteAdminHandle) renderSites(c *web.Ctx, projectID string) {
	ctx := c.Request().Context()
	data := &projectdto.SiteManagePageResp{
		CaddyBuiltIn: config.CaddyBuiltIn,
	}
	if projects, err := h.projects.List(ctx); err == nil {
		data.Projects = projects
	}
	selected := projectcontract.PickSelected(projectID, data.Projects)
	data.SelectedProjectID = selected
	data.NoProjectEmpty = len(data.Projects) == 0
	if selected != "" {
		data.Sites, _ = h.sites.ListSites(ctx, selected)
		data.Themes, _ = h.projects.ListThemes(ctx, selected)
	}
	if pageview.IsFragment(c) {
		pageview.RenderFragment(c, siteManagePanelTemplate, data)
		return
	}
	pageview.RenderPage(c, SiteManagePageTemplate, data)
}

func (h *siteAdminHandle) SiteListPage(c *web.Ctx) {
	h.renderSites(c, queryParam(c, "projectId"))
}

func (h *siteAdminHandle) NewSiteDrawer(c *web.Ctx) {
	data := h.buildNewSiteDrawerData(c.Request().Context(), queryParam(c, "projectId"))
	pageview.RenderFragment(c, siteNewDrawerTemplate, data)
}

func (h *siteAdminHandle) buildNewSiteDrawerData(ctx context.Context, projectID string) *projectdto.SiteManagePageResp {
	data := &projectdto.SiteManagePageResp{CaddyBuiltIn: config.CaddyBuiltIn}
	if projects, err := h.projects.List(ctx); err == nil {
		data.Projects = projects
	}
	selected := projectcontract.PickSelected(projectID, data.Projects)
	data.SelectedProjectID = selected
	if selected != "" {
		data.Themes, _ = h.projects.ListThemes(ctx, selected)
	}
	return data
}

func (h *siteAdminHandle) EditSiteDrawer(c *web.Ctx) {
	site, ok := h.loadSiteFromQuery(c)
	if !ok {
		return
	}
	pageview.RenderFragment(c, siteEditDrawerTemplate, map[string]any{
		"Site":             site,
		"EnabledLangsText": strings.Join(site.EnabledLangs, ","),
	})
}

func (h *siteAdminHandle) loadSiteFromQuery(c *web.Ctx) (*projectdto.SiteResp, bool) {
	projectID, siteID := strings.TrimSpace(queryParam(c, "projectId")), strings.TrimSpace(queryParam(c, "siteId"))
	if projectID == "" || siteID == "" {
		pageview.FailParam(c, projectErrScene)
		return nil, false
	}
	site, err := h.sites.GetSite(c.Request().Context(), projectID, siteID)
	if err != nil || site == nil {
		pageview.FailScene(c, projectErrScene, err)
		return nil, false
	}
	return site, true
}

func (h *siteAdminHandle) UpdateSite(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteUpdateForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	rawSettings, merr := json.Marshal(map[string]any{
		"siteDesc": strings.TrimSpace(form.SiteDesc),
	})
	if merr != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	if _, uerr := h.sites.UpdateSite(c.Request().Context(), &projectdto.SiteUpdateReq{
		ID:              strings.TrimSpace(form.SiteID),
		ProjectID:       strings.TrimSpace(form.ProjectID),
		Name:            strings.TrimSpace(form.Name),
		DefaultLang:     strings.TrimSpace(form.DefaultLang),
		EnabledLangs:    splitLangsCSV(form.EnabledLangs),
		Settings:        rawSettings,
		ExpectedVersion: form.ExpectedVersion,
	}); uerr != nil {
		pageview.FailScene(c, projectErrScene, uerr)
		return
	}
	pageview.Success(c)
}

func (h *siteAdminHandle) SiteDomainsDrawer(c *web.Ctx) {
	site, ok := h.loadSiteFromQuery(c)
	if !ok {
		return
	}
	pageview.RenderFragment(c, siteDomainsDrawerTemplate, map[string]any{
		"Site":         site,
		"CaddyBuiltIn": config.CaddyBuiltIn,
	})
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

func (h *siteAdminHandle) CreateSite(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteCreateForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	_, cerr := h.sites.CreateSite(c.Request().Context(), &projectdto.SiteCreateReq{
		ProjectID: strings.TrimSpace(form.ProjectID), Code: strings.TrimSpace(form.Code),
		Name: strings.TrimSpace(form.Name), PrimaryDomain: strings.TrimSpace(form.PrimaryDomain),
		ThemeID: strings.TrimSpace(form.ThemeID), DefaultLang: strings.TrimSpace(form.DefaultLang),
		EnabledLangs: splitLangsCSV(form.EnabledLangs),
	})
	if cerr != nil {
		pageview.FailScene(c, projectErrScene, cerr)
		return
	}
	h.renderSites(c, form.ProjectID)
}

func (h *siteAdminHandle) ActivateSite(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteActionForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	if aerr := h.sites.ActivateSite(c.Request().Context(), form.ProjectID, form.SiteID); aerr != nil {
		pageview.FailScene(c, projectErrScene, aerr)
		return
	}
	h.renderSites(c, form.ProjectID)
}

func (h *siteAdminHandle) DisableSite(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteActionForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	if derr := h.sites.DisableSite(c.Request().Context(), form.ProjectID, form.SiteID); derr != nil {
		pageview.FailScene(c, projectErrScene, derr)
		return
	}
	h.renderSites(c, form.ProjectID)
}

func (h *siteAdminHandle) SetDefaultSite(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteActionForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	if derr := h.sites.SetDefaultSite(c.Request().Context(), form.ProjectID, form.SiteID); derr != nil {
		pageview.FailScene(c, projectErrScene, derr)
		return
	}
	h.renderSites(c, form.ProjectID)
}

func (h *siteAdminHandle) DeleteDraftSite(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteActionForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	if derr := h.sites.DeleteDraftSite(c.Request().Context(), form.ProjectID, form.SiteID); derr != nil {
		pageview.FailScene(c, projectErrScene, derr)
		return
	}
	h.renderSites(c, form.ProjectID)
}

func (h *siteAdminHandle) BindDomain(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteActionForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	isPrimary := form.IsPrimary == "1" || form.IsPrimary == "true" || form.IsPrimary == "on"
	if berr := h.sites.BindDomain(c.Request().Context(), &projectdto.SiteDomainBindReq{
		ProjectID: strings.TrimSpace(form.ProjectID), SiteID: strings.TrimSpace(form.SiteID),
		Domain: strings.TrimSpace(form.Domain), IsPrimary: isPrimary,
	}); berr != nil {
		pageview.FailScene(c, projectErrScene, berr)
		return
	}
	h.renderSites(c, form.ProjectID)
}

func (h *siteAdminHandle) CheckDomain(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteActionForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	res, cerr := h.sites.CheckDomainDNS(c.Request().Context(), form.ProjectID, form.SiteID, form.Domain, c.Request().Host, nil)
	if cerr != nil {
		pageview.FailScene(c, projectErrScene, cerr)
		return
	}
	pageview.RenderFragment(c, siteDomainCheckTemplate, map[string]any{
		"Check": res,
	})
}

func (h *siteAdminHandle) VerifyDomain(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteActionForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	if verr := h.sites.VerifyDomainDNS(c.Request().Context(), form.ProjectID, form.SiteID, form.Domain, nil); verr != nil {
		pageview.FailScene(c, projectErrScene, verr)
		return
	}
	h.renderSites(c, form.ProjectID)
}

func (h *siteAdminHandle) UnbindDomain(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteActionForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	if uerr := h.sites.UnbindDomain(c.Request().Context(), form.ProjectID, form.SiteID, form.Domain); uerr != nil {
		pageview.FailScene(c, projectErrScene, uerr)
		return
	}
	h.renderSites(c, form.ProjectID)
}

func (h *siteAdminHandle) ApplyAppearance(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteActionForm](c)
	if err != nil {
		pageview.FailParam(c, projectErrScene)
		return
	}
	if _, aerr := h.sites.ApplyAppearance(c.Request().Context(), &projectdto.SiteAppearanceApplyReq{
		ProjectID: strings.TrimSpace(form.ProjectID), SiteID: strings.TrimSpace(form.SiteID),
		ThemeID: strings.TrimSpace(form.ThemeID),
	}); aerr != nil {
		pageview.FailScene(c, projectErrScene, aerr)
		return
	}
	h.renderSites(c, form.ProjectID)
}
