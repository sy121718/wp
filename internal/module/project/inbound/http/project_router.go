package projecthttp

import (
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projecttasks "go_wp/internal/module/project/inbound/tasks"
	projectservice "go_wp/internal/module/project/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// setupProjectAPI 挂工程、站点与主题端点；它只由 Setup 调用。
func setupProjectAPI(g *web.Router, svc *projectservice.Service, sites *projectservice.SiteService) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	theme := &ThemeHandle{svc: svc}
	themeGroup := g.Group("/theme", mw.SessionAuthMiddleware()).Scene(projectErrScene)
	themeGroup.JSON().GET("/list", theme.List)
	themeGroup.JSON().POST("/create", theme.Create)
	themeGroup.JSON().POST("/update", theme.Update)
	themeGroup.JSON().POST("/delete", theme.Delete)
	themeGroup.JSON().POST("/preset", theme.Preset)
	themeGroup.JSON().GET("/export", web.NoStore, theme.Export)
	themeGroup.JSON().POST("/import", theme.Import)
	themeGroup.JSON().POST("/copy", theme.Copy)

	group := g.Group("/project", mw.SessionAuthMiddleware()).Scene(projectErrScene)
	group.JSON().POST("/create", handle.Create).OnSuccess(projectenums.MsgProjectCreated)
	group.JSON().GET("/list", handle.List)
	group.JSON().GET("/detail", handle.Detail)
	group.JSON().POST("/update", handle.Update).OnSuccess(projectenums.MsgProjectUpdated)

	if sites != nil {
		sh := NewSiteHandle(sites)
		sg := g.Group("/sites", mw.SessionAuthMiddleware()).Scene(projectErrScene)
		sg.JSON().GET("/list", sh.List)
		sg.JSON().GET("/{id}", sh.Get)
		sg.JSON().POST("/create", sh.Create)
		sg.JSON().POST("/appearance", sh.ApplyAppearance)
		sg.JSON().POST("/{id}/activate", sh.Activate)
		sg.JSON().POST("/{id}/disable", sh.Disable)
		sg.JSON().POST("/{id}/default", sh.SetDefault)
		sg.JSON().DELETE("/{id}", sh.DeleteDraft)
		sg.JSON().POST("/domains", sh.BindDomain)
		sg.JSON().POST("/{id}/domains/{domain}/verify", sh.VerifyDomain)
		sg.JSON().DELETE("/{id}/domains/{domain}", sh.UnbindDomain)
	}
}

// ProjectDeps 是 project 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type ProjectDeps struct {
	Platform *platform.Platform

	StructureTemplates projectcontract.StructureTemplateOptionsPort
	TemplateExistence  projectcontract.TemplateExistenceTxReader
	LocaleRetire       projectcontract.LocaleRetirePort
	Pages              ProjectPagePort
	Presentations      PresentationThemePort
	Dict               sysconfigcontract.DictReader
}

// ProjectModule 是 project 模块的装配结果。
type ProjectModule struct {
	Service      *projectservice.Service
	Sites        *projectservice.SiteService
	HostRegistry *projectservice.HostRegistry

	platform      *platform.Platform
	pages         ProjectPagePort
	presentations PresentationThemePort
	dict          sysconfigcontract.DictReader
}

// NewProjectModule 构造 project 服务与多前台站点/HostRegistry 服务。
func NewProjectModule(d ProjectDeps) *ProjectModule {
	registry := projectservice.NewHostRegistry()
	return &ProjectModule{
		Service:       projectservice.NewService(d.Platform.DB),
		Sites:         projectservice.NewSiteService(d.Platform.DB, registry),
		HostRegistry:  registry,
		platform:      d.Platform,
		pages:         d.Pages,
		presentations: d.Presentations,
		dict:          d.Dict,
	}
}

// Link 接齐 project 的晚接端口与页面读口。
func (m *ProjectModule) Link(d ProjectDeps) {
	if d.Pages != nil {
		m.pages = d.Pages
	}
	if d.Presentations != nil {
		m.presentations = d.Presentations
	}
	if d.Dict != nil {
		m.dict = d.Dict
	}
	m.Service.Link(projectservice.ProjectLinkDeps{
		StructureTemplates: d.StructureTemplates,
		TemplateExistence:  d.TemplateExistence,
		LocaleRetire:       d.LocaleRetire,
	})
}

// ProjectPagePort 是 project 后台页面入口所需的最小页面端口（主题刷新 + i18n 失效标记）。
type ProjectPagePort interface {
	PageThemePort
	PageI18nStalePort
}

// Setup 是 project 模块唯一入口：API、后台页面与工作台面板都从这里挂。
func (m *ProjectModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupProjectAPI(p.API, m.Service, m.Sites)
	setupProjectOpenAPI(p.OpenAPI, m.Service)
	setupProjectPages(p.AdminPages, p.WorkbenchPages, m.Service, m.Sites, m.pages, m.presentations, m.dict)
}

func setupProjectOpenAPI(api *web.Router, svc *projectservice.Service) {
	if api == nil || svc == nil {
		return
	}
	h := &projectOpenAPIHandle{svc: svc}
	pg := api.Group("/projects")
	pg.GET("", h.ListProjects).OpenAPI(web.APIMeta{Domain: "projects", ActingAs: []web.APITarget{{Path: "/api/project/list", Method: "GET"}}, Summary: "列出当前有权限的站点工程", Resp: []projectdto.ProjectResp{}})
	pg.GET("/{id}", h.GetProject).OpenAPI(web.APIMeta{Domain: "projects", ActingAs: []web.APITarget{{Path: "/api/project/detail", Method: "GET"}}, Summary: "读取指定站点工程详情", Resp: projectdto.ProjectResp{}})

	tg := api.Group("/themes")
	tg.POST("/preset", h.PresetTheme).OpenAPI(web.APIMeta{Domain: "projects", ActingAs: []web.APITarget{{Path: "/api/theme/preset", Method: "POST"}}, Summary: "套用主题预设（支持 ?dryRun=true 预演）", Req: projectdto.ThemePresetReq{}, Resp: projectdto.ThemeResp{}, SupportsDryRun: true, RequiresIdem: true})
	tg.POST("/update", h.UpdateTheme).OpenAPI(web.APIMeta{Domain: "projects", ActingAs: []web.APITarget{{Path: "/api/theme/update", Method: "POST"}}, Summary: "更新主题设置（支持 ?dryRun=true 校验与对比度预演）", Req: projectdto.ThemeUpdateReq{}, Resp: projectdto.ThemeResp{}, SupportsDryRun: true, RequiresIdem: true})
	tg.GET("/export", web.NoStore, h.ExportTheme).OpenAPI(web.APIMeta{Domain: "projects", ActingAs: []web.APITarget{{Path: "/api/theme/export", Method: "GET"}}, Summary: "导出主题 JSON 设置", Query: projectdto.DetailReq{}})
	tg.POST("/import", h.ImportTheme).OpenAPI(web.APIMeta{Domain: "projects", ActingAs: []web.APITarget{{Path: "/api/theme/import", Method: "POST"}}, Summary: "导入并覆盖主题 JSON 设置（支持 ?dryRun=true 预演校验）", Req: projectdto.ThemeImportReq{}, Resp: projectdto.ThemeResp{}, SupportsDryRun: true, RequiresIdem: true})
}

func setupSitePages(adminPages *web.Router, svc projectcontract.ProjectService, sites *projectservice.SiteService) {
	if adminPages == nil || sites == nil {
		return
	}
	adminPages = adminPages.Scene(projectErrScene)
	sa := &siteAdminHandle{projects: svc, sites: sites}
	adminPages.Page().GET("/sites", mw.PageAuthz("/api/sites/list"), sa.SiteListPage).Name("admin.project.sites")
	adminPages.GET("/sites/new", mw.PageAuthzAs("/api/sites/create", "POST"), sa.NewSiteDrawer).Fragment().Name("admin.project.sitesNew")
	adminPages.GET("/sites/edit", mw.PageAuthzAs("/api/sites/{id}", "GET"), sa.EditSiteDrawer).Fragment().Name("admin.project.sitesEdit")
	adminPages.GET("/sites/domains", mw.PageAuthzAs("/api/sites/{id}", "GET"), sa.SiteDomainsDrawer).Fragment().Name("admin.project.sitesDomains")
	adminPages.Fragment().POST("/sites/create", mw.CasbinMiddlewareForPathAs("/api/sites/create", "POST"), sa.CreateSite).Name("admin.project.sitesCreate")
	// 更新站点基本信息与工程更新共用授权目标。
	adminPages.POST("/sites/update", mw.CasbinMiddlewareForPath("/api/project/update"), sa.UpdateSite).Name("admin.project.sitesUpdate")
	adminPages.Fragment().POST("/sites/activate", mw.CasbinMiddlewareForPathAs("/api/sites/{id}/activate", "POST"), sa.ActivateSite).Name("admin.project.sitesActivate")
	adminPages.Fragment().POST("/sites/disable", mw.CasbinMiddlewareForPathAs("/api/sites/{id}/disable", "POST"), sa.DisableSite).Name("admin.project.sitesDisable")
	adminPages.Fragment().POST("/sites/default", mw.CasbinMiddlewareForPathAs("/api/sites/{id}/default", "POST"), sa.SetDefaultSite).Name("admin.project.sitesDefault")
	adminPages.Fragment().POST("/sites/delete", mw.CasbinMiddlewareForPathAs("/api/sites/{id}", "DELETE"), sa.DeleteDraftSite).Name("admin.project.sitesDelete")
	adminPages.Fragment().POST("/sites/domains/bind", mw.CasbinMiddlewareForPathAs("/api/sites/domains", "POST"), sa.BindDomain).Name("admin.project.sitesDomainBind")
	adminPages.Fragment().POST("/sites/domains/check", mw.CasbinMiddlewareForPathAs("/api/sites/{id}/domains/{domain}/verify", "POST"), sa.CheckDomain).Name("admin.project.sitesDomainCheck")
	adminPages.Fragment().POST("/sites/domains/verify", mw.CasbinMiddlewareForPathAs("/api/sites/{id}/domains/{domain}/verify", "POST"), sa.VerifyDomain).Name("admin.project.sitesDomainVerify")
	adminPages.Fragment().POST("/sites/domains/unbind", mw.CasbinMiddlewareForPathAs("/api/sites/{id}/domains/{domain}", "DELETE"), sa.UnbindDomain).Name("admin.project.sitesDomainUnbind")
	adminPages.Fragment().POST("/sites/appearance", mw.CasbinMiddlewareForPathAs("/api/sites/appearance", "POST"), sa.ApplyAppearance).Name("admin.project.sitesAppearance")
}

// setupProjectPages 挂工程相关后台页与工作台面板；它只由 Setup 调用。
func setupProjectPages(adminPages, workbenchPages *web.Router,
	svc projectcontract.ProjectService, sites *projectservice.SiteService, pages ProjectPagePort, presentations PresentationThemePort,
	dict sysconfigcontract.DictReader) {
	if adminPages != nil {
		adminPages = adminPages.Scene(projectErrScene)
		setupSitePages(adminPages, svc, sites)
		themes := &themeAdminHandle{projects: svc, pages: pages, presentations: presentations}
		adminPages.GET("/themes",
			mw.PageAuthz("/api/theme/list"),
			themes.ThemeManage).Name("admin.project.themes")

		adminPages.SuccessFragment().POST("/themes/create", mw.CasbinMiddlewareForPath("/api/theme/create"), themes.CreateTheme).OnSuccess(projectenums.ThemeOKCreated, "主题已创建").Name("admin.project.themesCreate")

		adminPages.SuccessFragment().POST("/themes/delete", mw.CasbinMiddlewareForPath("/api/theme/delete"), themes.DeleteTheme).OnSuccess(projectenums.ThemeOKDeleted, "主题已删除").Name("admin.project.themesDelete")

		adminPages.GET("/themes/settings",
			mw.PageAuthz("/api/theme/list"),
			themes.ThemeSettings).Name("admin.project.themesSettings")

		adminPages.SuccessFragment().POST("/themes/settings/save", mw.CasbinMiddlewareForPath("/api/theme/update"),
			themes.SaveThemeSettings).OnSuccess(projectenums.ThemeSettingsOKSaved, themeSettingsSavedTextFallback).Name("admin.project.themesSettingsSave")

		adminPages.GET("/themes/export", web.NoStore, mw.PageAuthz("/api/theme/export"), themes.ExportTheme).Name("admin.project.themesExport")
		adminPages.SuccessFragment().POST("/themes/import", mw.CasbinMiddlewareForPath("/api/theme/import"), themes.ImportTheme).OnSuccess(projectenums.ThemeSettingsOKSaved, themeSettingsSavedTextFallback).Name("admin.project.themesImport")
		adminPages.SuccessFragment().POST("/themes/copy", mw.CasbinMiddlewareForPath("/api/theme/copy"), themes.CopyTheme).OnSuccess(projectenums.ThemeOKCreated, "主题已创建").Name("admin.project.themesCopy")
		adminPages.SuccessFragment().POST("/themes/preset", mw.CasbinMiddlewareForPath("/api/theme/preset"), themes.PresetTheme).OnSuccess(projectenums.ThemeSettingsOKSaved, themeSettingsSavedTextFallback).Name("admin.project.themesPreset")
		adminPages.Page().GET("/theme", themes.ThemeRedirect).Name("admin.project.theme")

		settings := &siteSettingsAdminHandle{projects: svc, pages: pages, dict: dict}
		adminPages.GET("/settings",
			mw.PageAuthz("/api/project/detail"),
			settings.SiteSettings).Name("admin.project.settings")

		adminPages.SuccessFragment().POST("/settings/save", mw.CasbinMiddlewareForPath("/api/project/update"), settings.SaveSiteSettings).OnSuccess(projectenums.MsgSiteSettingsSaved, "站点设置已保存").Name("admin.project.settingsSave")

		// 站点脚本会在访客页执行：写权限独立为高权限码，不能随普通项目更新权限下放。
		adminPages.SuccessFragment().POST("/settings/scripts/save", mw.CasbinMiddlewareForPath("/admin/settings/scripts/save"), settings.SaveSiteScripts).OnSuccess(projectenums.MsgSiteSettingsSaved, "站点设置已保存").Name("admin.project.settingsScriptsSave")

		adminPages.Fragment().POST("/settings/locales/rows", mw.CasbinMiddlewareForPath("/api/project/update"),
			settings.LocaleRowsFragment).Name("admin.project.settingsLocalesRows")

		adminPages.SuccessFragment().POST("/settings/locales/save", mw.CasbinMiddlewareForPath("/api/project/update"), settings.SaveSiteLocales).OnSuccess(projectenums.SiteLocalesSaved, siteLocalesSavedFallback).Name("admin.project.settingsLocalesSave")

	}
	if workbenchPages != nil {
		// 登记与**实际守卫**必须成对出现：父组只提供会话/CSRF/权限上下文，
		// 不代替逐操作鉴权。三块面板读的是站点设置文档，守卫用项目更新对象。
		// 失败按已声明的 HTML 片段协议输出。
		wbPanels := &workbenchPanelHandle{projects: svc}
		workbenchPages.Fragment().POST("/workbench/settings", mw.CasbinMiddlewareForPath("/api/project/update"),
			wbPanels.SettingsPanel)

		workbenchPages.Fragment().POST("/workbench/seo-score-panel", mw.CasbinMiddlewareForPath("/api/project/update"),
			WorkbenchSeoScorePanel)

		workbenchPages.Fragment().POST("/workbench/global", mw.CasbinMiddlewareForPath("/api/project/update"),
			WorkbenchGlobalPanel)

	}
}

// Tasks 交出 project 的后台循环。
func (m *ProjectModule) Tasks() []lifecycle.BackgroundTask {
	return projecttasks.Tasks(m.Service)
}
