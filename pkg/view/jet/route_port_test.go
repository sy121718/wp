package jet

import (
	"errors"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
)

// 本文件证明模板 route() 端口的三件事：未装配不编造、装配后按名字反查、
// 出错时开发期报错 / 生产期降级为 #，且任何输出都经过 safeURL。

func resetRoutePort(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { SetRoutePort(nil, false) })
}

func TestRouteUnderscoreWithoutPortReturnsHash(t *testing.T) {
	resetRoutePort(t)
	SetRoutePort(nil, false)
	got, err := route("admin.product.show", "id", "p-1")
	if err != nil {
		t.Fatalf("未装配端口不应报错: %v", err)
	}
	if got != "#" {
		t.Fatalf("未装配端口应返回 #，得到 %q", got)
	}
}

func TestRouteResolvesThroughPort(t *testing.T) {
	resetRoutePort(t)
	SetRoutePort(func(name string, kv ...string) (string, error) {
		if name != "admin.product.show" {
			return "", errors.New("unknown")
		}
		return "/admin/products/" + kv[1] + "?tab=list", nil
	}, true)
	got, err := route("admin.product.show", "id", "p-1")
	if err != nil {
		t.Fatalf("应成功: %v", err)
	}
	if got != "/admin/products/p-1?tab=list" {
		t.Fatalf("生成结果 %q 不符", got)
	}
}

func TestRouteStrictFailsOnUnknownName(t *testing.T) {
	resetRoutePort(t)
	SetRoutePort(func(string, ...string) (string, error) {
		return "", errors.New("未注册的路由名")
	}, true)
	if _, err := route("admin.missing"); err == nil {
		t.Fatal("开发期未知路由名必须报错")
	}
}

func TestRouteProductionDegradesToHash(t *testing.T) {
	resetRoutePort(t)
	SetRoutePort(func(string, ...string) (string, error) {
		return "", errors.New("未注册的路由名")
	}, false)
	got, err := route("admin.missing")
	if err != nil {
		t.Fatalf("生产期不应中断渲染: %v", err)
	}
	if got != "#" {
		t.Fatalf("生产期应降级为 #，得到 %q", got)
	}
}

func TestRouteOddArgsRejected(t *testing.T) {
	resetRoutePort(t)
	SetRoutePort(func(string, ...string) (string, error) { return "/x", nil }, true)
	_, err := route("admin.product.show", "id")
	if err == nil || !strings.Contains(err.Error(), "成对出现") {
		t.Fatalf("奇数参数应报错，得到 %v", err)
	}
}

func TestRouteOutputPassesSafeURL(t *testing.T) {
	resetRoutePort(t)
	SetRoutePort(func(string, ...string) (string, error) {
		return "//evil.example.com/x", nil
	}, true)
	got, err := route("admin.evil")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if got != "#" {
		t.Fatalf("协议相对地址必须被 safeURL 拦成 #，得到 %q", got)
	}
}

func TestRouteGlobalInTemplate(t *testing.T) {
	resetRoutePort(t)
	SetRoutePort(func(name string, kv ...string) (string, error) {
		if name != "admin.product.show" {
			return "", errors.New("未注册的路由名")
		}
		return "/admin/products/" + kv[1], nil
	}, true)
	set := memSet(t, map[string]string{
		"probe/route.html": `{{route("admin.product.show", "id", .ID)}}`,
	})
	tpl, err := set.GetTemplate("probe/route.html")
	if err != nil {
		t.Fatalf("编译模板失败: %v", err)
	}
	var buf strings.Builder
	if err := tpl.Execute(&buf, jet.VarMap{}, map[string]any{"ID": "p-1"}); err != nil {
		t.Fatalf("执行模板失败: %v", err)
	}
	if got := buf.String(); got != "/admin/products/p-1" {
		t.Fatalf("模板内 route() 输出 %q 不符", got)
	}
}

func TestRouteGlobalFailsTemplateInStrictMode(t *testing.T) {
	resetRoutePort(t)
	SetRoutePort(func(string, ...string) (string, error) {
		return "", errors.New("未注册的路由名")
	}, true)
	set := memSet(t, map[string]string{
		"probe/route_bad.html": `{{route("admin.missing")}}`,
	})
	tpl, err := set.GetTemplate("probe/route_bad.html")
	if err != nil {
		t.Fatalf("编译模板失败: %v", err)
	}
	var buf strings.Builder
	if err := tpl.Execute(&buf, jet.VarMap{}, nil); err == nil {
		t.Fatal("开发期模板里拼错路由名必须让渲染失败")
	}
}
