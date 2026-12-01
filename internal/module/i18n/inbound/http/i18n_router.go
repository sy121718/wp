package i18nhttp

import (
	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
)

// Deps 是词条管理页需要的跨模块读口。
type Deps struct {
	Core  *appcore.Core
	Pages i18nPageMarker
	Dict  sysconfigcontract.DictReader
}

// Module 是全局词条管理的模块入口。
type Module struct {
	deps Deps
}

func NewModule(deps Deps) *Module { return &Module{deps: deps} }

func (m *Module) Setup() {
	if m == nil || m.deps.Core == nil || m.deps.Core.Platform == nil {
		return
	}
	setupRoutes(m.deps.Core.Platform, NewHandleWithDeps(m.deps.Pages, m.deps.Dict))
}

func setupRoutes(p *platform.Platform, h *Handle) {
	if p == nil || h == nil {
		return
	}
	api := p.NewRouteGroup().Group("/i18n").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	api.POST("/save", view.HTMLFragment, h.I18nEntryWrite)

	if p.AdminPages == nil {
		return
	}
	p.AdminPages.GET("/i18n", mw.PageAuthz("/api/i18n/list"), h.I18nEntriesPage)
	p.AdminPages.GET("/i18n/new",
		mw.PageAuthzAs("/api/i18n/save", "POST"),
		h.I18nEntryNewPage)
	p.AdminPages.GET("/i18n/edit",
		mw.PageAuthzAs("/api/i18n/save", "POST"),
		h.I18nEntryEditPage)
}
