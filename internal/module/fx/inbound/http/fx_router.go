package fxhttp

import (
	"net/http"

	"go_wp/internal/middleware/builtin"
	fxcontract "go_wp/internal/module/fx/contract"
	fxtasks "go_wp/internal/module/fx/inbound/tasks"
	fxservice "go_wp/internal/module/fx/service"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

// FxDeps 是 fx 模块装配依赖。
type FxDeps struct {
	Platform  *platform.Platform
	Projects  projectcontract.ProjectReader
	Providers []fxcontract.RateProvider
	SysConfig sysconfigcontract.ConfigReader
	// AdminPages 由业务侧（设置页）读取本服务，这里不重复暴露。
}

// FxModule 是 fx 模块装配结果。
type FxModule struct {
	Service *fxservice.Service

	platform *platform.Platform
	projects projectcontract.ProjectReader
}

func NewFxModule(d FxDeps) *FxModule {
	projects := projectcontract.ProjectResolver(d.Projects)
	svc := fxservice.NewService(fxservice.Deps{
		DB: d.Platform.DB, Projects: projects, SysConfig: d.SysConfig,
		Providers: d.Providers,
	})
	return &FxModule{Service: svc, platform: d.Platform}
}

// Setup 挂 fx 的页面与写端点（「币种与汇率」设置页）。
func (m *FxModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	if p.AdminPages == nil {
		return
	}
	// 设置页需要工程列表：由组合根持有的 Projects（同时满足 Resolver 与 Lister）注入。
	m.Service.Link(fxservice.FxLinkDeps{PageProjects: m.projects})
	h := NewFxSettingsHandle(m.Service)
	p.AdminPages.GET("/system/fx", mw.PageAuthz("/api/fx/settings/get"), h.FxSettingsPage)
	p.AdminPages.GET("/system/fx/rate-form",
		builtin.CasbinMiddlewareForPathAs("/api/fx/rate/add", http.MethodPost),
		pageview.HTMLFragment, h.FxRateForm)
	p.AdminPages.POST("/system/fx/settings", builtin.CasbinMiddlewareForPath("/api/fx/settings/save"), pageview.HTMLFragment, h.SaveSettings)
	p.AdminPages.POST("/system/fx/rate", builtin.CasbinMiddlewareForPath("/api/fx/rate/add"), pageview.HTMLFragment, h.AddRate)
	p.AdminPages.POST("/system/fx/pending", builtin.CasbinMiddlewareForPath("/api/fx/pending/resolve"), pageview.HTMLFragment, h.ResolvePending)
}

// Tasks 交出汇率同步后台循环。
func (m *FxModule) Tasks() []lifecycle.BackgroundTask {
	if m == nil || m.Service == nil {
		return nil
	}
	return fxtasks.Tasks(m.Service)
}

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name:       "fx",
		Tables:     []string{"currency_rates", "currency_rate_sync_logs", "fx_settings"},
		I18nShards: []string{"fx"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *FxModule) ModuleManifest() modulekit.Manifest { return Manifest() }
