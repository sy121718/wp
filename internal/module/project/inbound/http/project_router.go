package projecthttp

import (
	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	projectcontract "go_wp/internal/module/project/contract"
	projecttasks "go_wp/internal/module/project/inbound/tasks"
	projectservice "go_wp/internal/module/project/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// setupProjectAPI 挂工程与主题端点；它只由 Setup 调用。
func setupProjectAPI(g *mw.RouteGroup, svc *projectservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	theme := &ThemeHandle{svc: svc}
	themeGroup := g.Group("/theme", builtin.SessionAuthMiddleware())
	themeGroup.GET("/list", theme.List)
	themeGroup.POST("/create", theme.Create)
	themeGroup.POST("/update", theme.Update)
	themeGroup.POST("/activate", theme.Activate)
	themeGroup.POST("/delete", theme.Delete)
	themeGroup.GET("/active", theme.Active)

	group := g.Group("/project", builtin.SessionAuthMiddleware())
	group.POST("/create", handle.Create)
	group.GET("/list", handle.List)
	group.GET("/detail", handle.Detail)
	group.POST("/update", handle.Update)
}

// ProjectDeps 是 project 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type ProjectDeps struct {
	Platform *platform.Platform

	StructureTemplates projectcontract.StructureTemplateOptionsPort
	TemplateExistence  projectcontract.TemplateExistenceTxReader
	LocaleRetire       projectcontract.LocaleRetirePort
	Pages              ProjectPagePort
	Blocks             blockcontract.BlockService
	Dict               sysconfigcontract.DictReader
}

// ProjectModule 是 project 模块的装配结果。
type ProjectModule struct {
	Service *projectservice.Service

	platform *platform.Platform
	pages    ProjectPagePort
	blocks   blockcontract.BlockService
	dict     sysconfigcontract.DictReader
}

// NewProjectModule 构造 project 服务。
func NewProjectModule(d ProjectDeps) *ProjectModule {
	return &ProjectModule{
		Service:  projectservice.NewService(d.Platform.DB),
		platform: d.Platform,
		pages:    d.Pages,
		blocks:   d.Blocks,
		dict:     d.Dict,
	}
}

// Link 接齐 project 的晚接端口与页面读口。
func (m *ProjectModule) Link(d ProjectDeps) {
	if d.Pages != nil {
		m.pages = d.Pages
	}
	if d.Blocks != nil {
		m.blocks = d.Blocks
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
	setupProjectAPI(p.API, m.Service)
	setupProjectPages(p.AdminPages, p.WorkbenchPages, m.Service, m.pages, m.blocks, m.dict)
}

// setupProjectPages 挂工程相关后台页与工作台面板；它只由 Setup 调用。
func setupProjectPages(adminPages, workbenchPages *web.Router,
	svc projectcontract.ProjectService, pages ProjectPagePort, blocks blockcontract.BlockService,
	dict sysconfigcontract.DictReader) {
	if adminPages != nil {
		themes := &themeAdminHandle{projects: svc, pages: pages, blocks: blocks}
		adminPages.GET("/themes",
			mw.PageAuthz("/api/theme/list"),
			themes.ThemeManage).Name("admin.project.themes")

		adminPages.POST("/themes/create", builtin.CasbinMiddlewareForPath("/api/theme/create"), pageview.HTMLFragment, themes.CreateTheme).Name("admin.project.themesCreate")

		adminPages.POST("/themes/activate", builtin.CasbinMiddlewareForPath("/api/theme/activate"), pageview.HTMLFragment, themes.ActivateTheme).Name("admin.project.themesActivate")

		adminPages.POST("/themes/delete", builtin.CasbinMiddlewareForPath("/api/theme/delete"), pageview.HTMLFragment, themes.DeleteTheme).Name("admin.project.themesDelete")

		adminPages.GET("/themes/settings",
			mw.PageAuthz("/api/theme/list"),
			themes.ThemeSettings).Name("admin.project.themesSettings")

		adminPages.POST("/themes/settings/save", builtin.CasbinMiddlewareForPath("/api/theme/update"),
			pageview.HTMLFragment, themes.SaveThemeSettings).Name("admin.project.themesSettingsSave")

		adminPages.GET("/theme", themes.ThemeRedirect).Name("admin.project.theme")

		settings := &siteSettingsAdminHandle{projects: svc, pages: pages, dict: dict}
		adminPages.GET("/settings",
			mw.PageAuthz("/api/project/detail"),
			settings.SiteSettings).Name("admin.project.settings")

		adminPages.POST("/settings/save", builtin.CasbinMiddlewareForPath("/api/project/update"), pageview.HTMLFragment, settings.SaveSiteSettings).Name("admin.project.settingsSave")

		adminPages.POST("/settings/locales/rows", builtin.CasbinMiddlewareForPath("/api/project/update"),
			pageview.HTMLFragment, settings.LocaleRowsFragment).Name("admin.project.settingsLocalesRows")

		adminPages.POST("/settings/locales/save", builtin.CasbinMiddlewareForPath("/api/project/update"), pageview.HTMLFragment, settings.SaveSiteLocales).Name("admin.project.settingsLocalesSave")

	}
	if workbenchPages != nil {
		// 登记与**实际守卫**必须成对出现：父组只提供会话/CSRF/权限上下文，
		// 不代替逐操作鉴权。三块面板读的是站点设置文档，守卫用项目更新对象。
		// 失败按已声明的 HTML 片段协议输出。
		wbPanels := &workbenchPanelHandle{projects: svc}
		workbenchPages.POST("/workbench/settings", builtin.CasbinMiddlewareForPath("/api/project/update"),
			pageview.HTMLFragment, wbPanels.SettingsPanel)

		workbenchPages.POST("/workbench/seo-score-panel", builtin.CasbinMiddlewareForPath("/api/project/update"),
			pageview.HTMLFragment, WorkbenchSeoScorePanel)

		workbenchPages.POST("/workbench/global", builtin.CasbinMiddlewareForPath("/api/project/update"),
			pageview.HTMLFragment, WorkbenchGlobalPanel)

	}
}

// Tasks 交出 project 的后台循环。
func (m *ProjectModule) Tasks() []lifecycle.BackgroundTask {
	return projecttasks.Tasks(m.Service)
}
