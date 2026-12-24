package i18nhttp

import (
	"go_wp/internal/middleware/builtin"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// Deps 是词条管理页需要的跨模块读口。
type Deps struct {
	Platform *platform.Platform
	Pages    i18nPageMarker
	Dict     sysconfigcontract.DictReader
}

// Module 是全局词条管理的模块入口。
type Module struct {
	deps Deps
}

func NewModule(deps Deps) *Module { return &Module{deps: deps} }

func (m *Module) Setup() {
	if m == nil || m.deps.Platform == nil {
		return
	}
	setupRoutes(m.deps.Platform, NewHandleWithDeps(m.deps.Pages, m.deps.Dict))
}

func setupRoutes(p *platform.Platform, h *Handle) {
	if p == nil || h == nil {
		return
	}
	var api *web.Router
	if p.API != nil {
		api = p.API.Group("/i18n").Scene(i18nErrScene)
	} else {
		api = p.BaseAPI.Group("/i18n").Scene(i18nErrScene).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})
		api.Use(
			mw.SessionAuthMiddleware(),
			builtin.CSRFMiddleware(),
			mw.CasbinMiddleware(),
		)
	}
	api.Group("").Fragment().POST("/save", h.I18nEntryWrite)

	if p.AdminPages == nil {
		return
	}
	adminPages := p.AdminPages.Scene(i18nErrScene)
	adminPages.GET("/i18n", mw.PageAuthz("/api/i18n/list"), h.I18nEntriesPage).Page(I18nPageTemplate).Name("admin.i18n.index")
	adminPages.GET("/i18n/new",
		mw.PageAuthzAs("/api/i18n/save", "POST"),
		h.I18nEntryNewPage).Page(I18nFormPageTemplate)
	adminPages.GET("/i18n/edit",
		mw.PageAuthzAs("/api/i18n/save", "POST"),
		h.I18nEntryEditPage).Page(I18nFormPageTemplate)
}
