package routers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projecthttp "go_wp/internal/module/project/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

type routeProbe struct {
	p               *platform.Platform
	handlers, tasks int
}

func probeManifest() modulekit.Manifest                { return modulekit.Manifest{Name: "probe"} }
func (*routeProbe) ModuleManifest() modulekit.Manifest { return probeManifest() }
func (m *routeProbe) Setup() {
	m.p.API.GET("/probe", func(c *web.Ctx) { c.AbortWithStatus(http.StatusNoContent) })
}
func (m *routeProbe) RegisterTaskHandlers() { m.handlers++ }
func (m *routeProbe) Tasks() []lifecycle.BackgroundTask {
	m.tasks++
	return []lifecycle.BackgroundTask{{Name: "probe.refresh"}}
}

func TestAdminModuleRegistration(t *testing.T) {
	for range 2 {
		r := web.New(nil)
		w := &moduleWiring{
			platform: &platform.Platform{API: r.Group("/api"), AdminPages: r.Group("/admin").Page()},
			projects: &projecthttp.ProjectModule{Service: new(projectservice.Service)},
		}
		var probe *routeProbe
		routes := []moduleRoute{admin(probeManifest, func(p *platform.Platform, projects projectcontract.ProjectLister) *routeProbe {
			if projects != w.projects.Service || p != w.platform {
				t.Fatal("注入的依赖不属于本次装配")
			}
			probe = &routeProbe{p: p}
			return probe
		})}
		if _, err := mountModules(w, append(routes, routes...)); err == nil || probe != nil {
			t.Fatal("重复模块应在构造前拒绝")
		}
		mods, err := mountModules(w, routes)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/probe", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("路由响应 %d", rec.Code)
		}
		if probe.handlers != 0 || probe.tasks != 0 {
			t.Fatal("路由注册时提前收集任务")
		}
		tasks := moduleTasks(mods)
		if len(tasks) != 1 || tasks[0].Name != "probe.refresh" || probe.handlers != 1 || probe.tasks != 1 {
			t.Fatalf("任务收集异常 %+v", probe)
		}
	}
}

type failingProbe struct{ err error }

func (*failingProbe) ModuleManifest() modulekit.Manifest { return probeManifest() }
func (p *failingProbe) Setup() error                     { return p.err }

func TestModuleSetupFailure(t *testing.T) {
	failure := errors.New("挂载失败")
	routes := []moduleRoute{module(probeManifest, func(*moduleWiring) *failingProbe { return &failingProbe{err: failure} })}
	if mods, err := mountModules(&moduleWiring{}, routes); !errors.Is(err, failure) || len(mods) != 0 {
		t.Fatalf("未保留挂载错误 %v", err)
	}
}

func TestMiswiredModuleRejected(t *testing.T) {
	other := func() modulekit.Manifest { return modulekit.Manifest{Name: "other"} }
	for _, route := range []moduleRoute{
		mounted(probeManifest, (*routeProbe)(nil)),
		mounted(other, &routeProbe{}),
		admin(probeManifest, func(*platform.Platform, projectcontract.ProjectLister) *routeProbe {
			t.Fatal("缺少后台路由组时不应构造模块")
			return nil
		}),
	} {
		if _, err := mountModules(&moduleWiring{}, []moduleRoute{route}); err == nil {
			t.Fatal("未拒绝错误接线")
		}
	}
}
