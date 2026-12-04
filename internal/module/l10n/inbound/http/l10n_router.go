package l10nhttp

import (
	"context"

	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	l10ncontract "go_wp/internal/module/l10n/contract"
	l10nservice "go_wp/internal/module/l10n/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
)

// Deps 是翻译中心的装配依赖：服务 + 工程/语言只读端口。
type Deps struct {
	Core    *appcore.Core
	Service *l10nservice.Service

	// ListProjects 给工程下拉；nil 时页面只显示当前一个空工程位。
	ListProjects func(ctx context.Context) ([]l10ncontract.ProjectOption, error)

	// EnabledLangs 读工程启用语种，决定对照语言列与可写语言。
	EnabledLangs func(ctx context.Context, projectID string) ([]string, error)
}

// Module 是统一翻译中心的模块入口。
type Module struct{ deps Deps }

// NewModule 构造模块（组合根显式接线，AGENTS.md 不变量 8）。
func NewModule(deps Deps) *Module { return &Module{deps: deps} }

// NewHandle 构造页面与写端点处理器。
func NewHandle(svc *l10nservice.Service, projects func(ctx context.Context) ([]l10ncontract.ProjectOption, error),
	langs func(ctx context.Context, projectID string) ([]string, error)) *Handle {
	return &Handle{svc: svc, projects: projects, langs: langs}
}

// Setup 挂载页面路由、HTMX 写端点与数据出口。
func (m *Module) Setup() {
	if m == nil || m.deps.Core == nil || m.deps.Core.Platform == nil || m.deps.Service == nil {
		return
	}
	h := NewHandle(m.deps.Service, m.deps.ListProjects, m.deps.EnabledLangs)
	p := m.deps.Core.Platform

	api := p.NewRouteGroup().Group("/translations").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	api.GET("/list", h.TranslationsListJSON)
	api.GET("/export", h.TranslationsExport)
	api.POST("/save", view.HTMLFragment, h.TranslationsWrite)
	api.POST("/import", view.HTMLFragment, h.TranslationsImport)
	api.POST("/ai", view.HTMLFragment, h.TranslationsAI)
	api.POST("/settings", view.HTMLFragment, h.TranslationsSettings)

	if p.AdminPages == nil {
		return
	}
	p.AdminPages.GET("/translations", mw.PageAuthz("/api/translations/list"), h.TranslationsPage)
	p.AdminPages.GET("/translations/edit", mw.PageAuthz("/api/translations/list"), h.TranslationsEditorPage)
	p.AdminPages.GET("/translations/slots", mw.PageAuthz("/api/translations/list"), h.TranslationsSlotList)
}
