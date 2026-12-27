package l10nhttp

import (
	"context"
	"net/http"

	"go_wp/internal/middleware/builtin"
	l10ncontract "go_wp/internal/module/l10n/contract"
	l10nservice "go_wp/internal/module/l10n/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/realtime"
	"go_wp/pkg/web"
)

// Deps 是翻译中心的装配依赖：服务 + 工程/语言只读端口。
type Deps struct {
	Platform *platform.Platform
	Service  *l10nservice.Service

	// ListProjects 给工程下拉；nil 时页面只显示当前一个空工程位。
	ListProjects func(ctx context.Context) ([]l10ncontract.ProjectOption, error)

	// EnabledLangs 读工程启用语种，决定对照语言列与可写语言。
	EnabledLangs func(ctx context.Context, projectID string) ([]string, error)

	// ResolveProject 解析工程身份：显式工程号交服务端校验存在性，空值时只在
	// 系统恰好一个工程时自动选中。隔离由下游 RLS 作用域承担，不在这里拼谓词。
	// 供 AI 预译进度与实时通道确定工程命名空间；nil 时进度出口按未配置处理。
	ResolveProject func(ctx context.Context, explicit string) (string, error)

	// Hub 是实时广播中心（组合根装配），nil 时进度只读可用、SSE 端点返回未配置。
	Hub *realtime.Hub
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
	if m == nil || m.deps.Platform == nil || m.deps.Service == nil {
		return
	}
	h := NewHandle(m.deps.Service, m.deps.ListProjects, m.deps.EnabledLangs)
	p := m.deps.Platform

	api := p.API.Group("/translations").Scene(translationErrScene)

	api.JSON().GET("/list", h.TranslationsListJSON)
	api.GET("/export", web.NoStore, h.TranslationsExport)
	api.Fragment().POST("/save", h.TranslationsWrite)
	api.Fragment().POST("/save-batch", h.TranslationsBatchWrite)
	api.Fragment().POST("/import", h.TranslationsImport)
	api.Fragment().POST("/ai", h.TranslationsAI)
	api.Fragment().POST("/settings", h.TranslationsSettings)

	// 预览同时需要预译和读权，进度只需读权。
	private := p.BaseAPI.Group("/translations").Scene(translationErrScene)
	private.Use(
		mw.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
	)
	private.POST("/ai/role-preview", web.PrivateNoStore, mw.CasbinMiddlewareForPath("/api/translations/ai"),
		mw.CasbinMiddlewareForPathAs("/api/translations/list", http.MethodGet), h.RolePreview).Fragment()
	ph := newProgressHandle(m.deps.Service, m.deps.ResolveProject, m.deps.Hub)
	private.GET("/ai/progress", web.NoStore, mw.CasbinMiddlewareForPath("/api/translations/list"), ph.AIProgressPanel).Fragment()
	private.Stream().GET("/ai/progress/stream", web.PrivateNoStore, mw.CasbinMiddlewareForPath("/api/translations/list"), mw.NoWriteTimeout, ph.AIProgressStream)

	if p.AdminPages == nil {
		return
	}
	adminPages := p.AdminPages.Scene(translationErrScene)
	adminPages.GET("/translations", mw.PageAuthz("/api/translations/list"), h.TranslationsPage).Name("admin.l10n.translations")
	adminPages.GET("/translations/edit", mw.PageAuthz("/api/translations/list"), h.TranslationsEditorPage).Name("admin.l10n.translationsEdit")
	adminPages.GET("/translations/slots", mw.PageAuthz("/api/translations/list"), h.TranslationsSlotList).Fragment().Name("admin.l10n.translationsSlots")
}
