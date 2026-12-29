package routers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go_wp/pkg/lifecycle"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/web"
)

type routeProbe struct {
	name                            string
	router                          *web.Router
	setups, handlers, tasks, starts int
}

func (m *routeProbe) ModuleManifest() modulekit.Manifest { return modulekit.Manifest{Name: m.name} }
func (m *routeProbe) Setup() {
	m.setups++
	m.router.GET("/"+m.name, func(c *web.Ctx) { c.AbortWithStatus(http.StatusNoContent) })
}
func (m *routeProbe) RegisterTaskHandlers() { m.handlers++ }
func (m *routeProbe) Tasks() []lifecycle.BackgroundTask {
	m.tasks++
	return []lifecycle.BackgroundTask{{Name: m.name + ".refresh", Start: func(context.Context) func() { m.starts++; return func() {} }}}
}

func TestAdminModuleRegistration(t *testing.T) {
	var previous *routeProbe
	for range 2 {
		r := web.New(nil)
		probe := &routeProbe{name: "probe", router: r}
		manifest := probe.ModuleManifest()
		build := func() ([]modulekit.Provider, error) { return []modulekit.Provider{probe}, nil }
		mods, err := mountModules([]modulekit.Manifest{manifest}, build)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", nil))
		if rec.Code != http.StatusNoContent || probe.setups != 1 {
			t.Fatalf("路由响应 %d，挂载次数 %d", rec.Code, probe.setups)
		}
		if probe.handlers != 0 || probe.tasks != 0 {
			t.Fatal("路由挂载时提前收集任务")
		}
		tasks := moduleTasks(mods)
		if len(tasks) != 1 || tasks[0].Name != "probe.refresh" || probe.handlers != 1 || probe.tasks != 1 || probe.starts != 0 {
			t.Fatalf("任务收集异常 %+v", probe)
		}
		stop := tasks[0].Start(t.Context())
		stop()
		if probe.starts != 1 || (previous != nil && previous.starts != 1) {
			t.Fatal("任务未绑定到本次挂载实例")
		}
		previous = probe
	}
}

type failingProbe struct{ err error }

func (*failingProbe) ModuleManifest() modulekit.Manifest { return modulekit.Manifest{Name: "failure"} }
func (p *failingProbe) Setup() error                     { return p.err }

func TestModuleSetupFailure(t *testing.T) {
	failure := errors.New("装配失败")
	p := &failingProbe{failure}
	for _, build := range []func() ([]modulekit.Provider, error){
		func() ([]modulekit.Provider, error) { return nil, failure },
		func() ([]modulekit.Provider, error) { return []modulekit.Provider{p}, nil },
	} {
		if mods, err := mountModules([]modulekit.Manifest{p.ModuleManifest()}, build); !errors.Is(err, failure) || len(mods) != 0 {
			t.Fatalf("未保留错误 %v", err)
		}
	}
}

func TestMiswiredModuleRejected(t *testing.T) {
	probe := &routeProbe{name: "probe", router: web.New(nil)}
	want := []modulekit.Manifest{probe.ModuleManifest(), {Name: "other"}}
	if _, err := mountModules([]modulekit.Manifest{want[0], want[0]}, func() ([]modulekit.Provider, error) {
		t.Fatal("应在构造前拒绝重复模块")
		return nil, nil
	}); err == nil {
		t.Fatal("未拒绝重复登记")
	}
	for _, mods := range [][]modulekit.Provider{{probe}, {probe, nil}, {probe, probe}, {probe, probe, probe}} {
		_, err := mountModules(want, func() ([]modulekit.Provider, error) { return mods, nil })
		if err == nil || !strings.Contains(err.Error(), "wp wire") {
			t.Fatalf("未报告失效的生成文件 %v", err)
		}
		if probe.setups != 0 {
			t.Fatal("失效接线导致部分模块提前挂载")
		}
	}
}

func TestGeneratedTaskOrder(t *testing.T) {
	var mods []modulekit.Provider
	for _, name := range []string{"product", "first", "livechat", "fx", "second", "project", "l10n", "imbot"} {
		mods = append(mods, &routeProbe{name: name})
	}
	var got []string
	for _, task := range moduleTasks(mods) {
		got = append(got, task.Name)
	}
	want := []string{"project.refresh", "fx.refresh", "first.refresh", "second.refresh", "product.refresh", "l10n.refresh", "imbot.refresh", "livechat.refresh"}
	if !slices.Equal(got, want) {
		t.Fatalf("任务顺序 %v，期望 %v", got, want)
	}
}

func firstRouteProbe(*web.Ctx)  {}
func secondRouteProbe(*web.Ctx) {}

func TestModuleRouteCollisions(t *testing.T) {
	for _, tt := range []struct {
		first, second, method string
		duplicate             bool
	}{
		{"/admin/orders", "/admin/orders", "GET", true},
		{"/admin/orders", "/admin/orders///", "GET", true},
		{"/orders/{id}", "/orders/{code}", "GET", true},
		{"/orders/{id}", "/orders/:code/", "GET", true},
		{"/orders/{id}/line/:number", "/orders/:order/line/{item}", "GET", true},
		{"/files/{path...}", "/files/*rest", "GET", true},
		{"/files/{path...}", "/files/{id}", "GET", false},
		{"/files/{path...}", "/files/special", "GET", false},
		{"/orders/{id}", "/orders/list", "GET", false},
		{"/orders/{id}", "/orders/:code", "POST", false},
		{"/orders/{id}", "/orders/:code", "HEAD", false},
		{"/orders/{id}/line", "/orders/{id}/detail", "GET", false},
	} {
		r := web.New(nil)
		r.GET(tt.first, firstRouteProbe)
		r.Handle(tt.method, tt.second, secondRouteProbe)
		err := checkRouteCollisions(r.Routes())
		if !tt.duplicate {
			if err != nil {
				t.Errorf("%s 和 %s %s 不应冲突：%v", tt.first, tt.method, tt.second, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("未识别冲突 %s 与 %s", tt.first, tt.second)
			continue
		}
		for _, want := range []string{tt.method, tt.first, tt.second, "firstRouteProbe", "secondRouteProbe"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("冲突未指明 %q: %v", want, err)
			}
		}
	}
}
