package projecthttp

import (
	"strings"

	"go_wp/config"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const SiteManagePageTemplate = "admin/project/sites"

const siteManagePanelTemplate = "admin/project/components/sites_panel"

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
