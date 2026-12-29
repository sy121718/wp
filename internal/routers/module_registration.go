package routers

import (
	"fmt"
	"slices"
	"strings"

	"go_wp/pkg/lifecycle"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/web"
)

// mountModules 先校验主路由，再按生成的构造顺序准备实例。
// 整批核对清单和挂载能力后才调用 Setup，防止过期接线只挂载了部分路由。
func mountModules(manifests []modulekit.Manifest, build func() ([]modulekit.Provider, error)) ([]modulekit.Provider, error) {
	if err := modulekit.Validate(manifests); err != nil {
		return nil, err
	}
	modules, err := build()
	if err != nil {
		return nil, fmt.Errorf("构造业务模块失败: %w", err)
	}
	if len(modules) != len(manifests) {
		return nil, fmt.Errorf("主路由登记 %d 个模块，生成接线包含 %d 个，请运行 go run ./cmd/wp wire", len(manifests), len(modules))
	}
	setups := make([]func() error, len(modules))
	for i, m := range modules {
		name := manifests[i].Name
		if m == nil {
			return nil, fmt.Errorf("模块 %s 缺少实例，请检查构造并运行 go run ./cmd/wp wire", name)
		}
		if got := m.ModuleManifest().Name; got != name {
			return nil, fmt.Errorf("主路由第 %d 项为 %s，生成接线却是 %s，请运行 go run ./cmd/wp wire", i+1, name, got)
		}
		switch current := m.(type) {
		case interface{ Setup() error }:
			setups[i] = current.Setup
		case modulekit.SetupModule:
			setups[i] = func() error { current.Setup(); return nil }
		default:
			return nil, fmt.Errorf("模块 %s 缺少 Setup 方法", name)
		}
	}
	for i, setup := range setups {
		if err := setup(); err != nil {
			return nil, fmt.Errorf("挂载模块 %s: %w", manifests[i].Name, err)
		}
	}
	return modules, nil
}

// moduleTasks 收齐处理器后再取任务。新增模块按主路由顺序参与普通业务阶段，
// 保持既有任务的启动和逆序停止顺序，失效事件、预译和消息循环最后启动。
func moduleTasks(modules []modulekit.Provider) []lifecycle.BackgroundTask {
	for _, m := range modules {
		if h, ok := m.(interface{ RegisterTaskHandlers() }); ok {
			h.RegisterTaskHandlers()
		}
	}
	// 此处仅约束已有任务的启动顺序，未指定顺序的模块按主路由次序启动。
	order := []string{"project", "analytics", "ai", "seo", "membership", "admin", "security", "build",
		"mail", "webhook", "media", "page", "presentation", "order", "cart", "loyalty", "affiliate", "subscription", "funnel", "fx",
		"", "product", "l10n", "imbot", "livechat"}
	groups := make([][]modulekit.TaskModule, len(order))
	for _, m := range modules {
		if source, ok := m.(modulekit.TaskModule); ok {
			i := slices.Index(order, m.ModuleManifest().Name)
			if i < 0 {
				i = slices.Index(order, "")
			}
			groups[i] = append(groups[i], source)
		}
	}
	var tasks []lifecycle.BackgroundTask
	for _, group := range groups {
		for _, source := range group {
			tasks = append(tasks, source.Tasks()...)
		}
	}
	return tasks
}

// checkRouteCollisions 在登记完整后检查 pkg/web.routeIndex.add 会遮蔽的同位置同方法路由。
// 不把静态段、单段参数与通配分支混为一谈，三者有各自的匹配优先级。
func checkRouteCollisions(routes []web.RouteInfo) error {
	type key struct{ method, shape string }
	seen := make(map[key]int, len(routes))
	for i, route := range routes {
		k := key{route.Method, routeShape(route.Path)}
		if prev, exists := seen[k]; exists {
			first := routes[prev]
			return fmt.Errorf("路由 %s 重复注册：%s (%s) 遮蔽了 %s (%s)", route.Method, first.Path, first.Handler, route.Path, route.Handler)
		}
		seen[k] = i
	}
	return nil
}

// routeShape 同步 pkg/web 的 normalizeStaticKey 与 splitSegments 规则。
// 保留中间空段，参数名不参与路由树的位置判定。
func routeShape(pattern string) string {
	if !strings.ContainsAny(pattern, ":*{") {
		return strings.TrimRight(pattern, "/")
	}
	parts := strings.Split(strings.Trim(pattern, "/"), "/")
	dynamic := false
	for i, part := range parts {
		if strings.HasPrefix(part, ":") {
			part = "{" + part[1:] + "}"
		}
		if strings.HasPrefix(part, "*") {
			part = "{" + part[1:] + "...}"
		}
		if len(part) > 2 && part[0] == '{' && part[len(part)-1] == '}' {
			dynamic = true
			if strings.HasSuffix(part, "...}") {
				parts[i] = "{_...}"
			} else {
				parts[i] = "{_}"
			}
		}
	}
	if !dynamic {
		return strings.TrimRight(pattern, "/")
	}
	return "/" + strings.Join(parts, "/")
}
