package routers

import (
	"fmt"
	"slices"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/platform"
)

// 每次启动独立创建清单。工具只读 manifest，不打开数据库、不构造服务。
type moduleRoute struct {
	manifest modulekit.Manifest
	build    func(*moduleWiring) modulekit.Provider
}

type moduleInstance interface {
	modulekit.Provider
	comparable
}

func module[M moduleInstance](manifest func() modulekit.Manifest, build func(*moduleWiring) M) moduleRoute {
	return moduleRoute{manifest: manifest(), build: func(w *moduleWiring) modulekit.Provider {
		m := build(w)
		var zero M
		if m == zero {
			return nil
		}
		return m
	}}
}

func mounted[M moduleInstance](manifest func() modulekit.Manifest, m M) moduleRoute {
	return module(manifest, func(*moduleWiring) M { return m })
}

// admin 只传平台和工程读口。额外依赖直接在主路由用 module 指定。
func admin[M moduleInstance](manifest func() modulekit.Manifest, build func(*platform.Platform, projectcontract.ProjectLister) M) moduleRoute {
	return module(manifest, func(w *moduleWiring) M {
		if w.platform == nil || w.platform.AdminPages == nil || w.projects == nil || w.projects.Service == nil {
			var zero M
			return zero
		}
		return build(w.platform, w.projects.Service)
	})
}

func ModuleManifests() []modulekit.Manifest {
	return routeManifests(new(moduleWiring).moduleRoutes())
}

func routeManifests(routes []moduleRoute) []modulekit.Manifest {
	manifests := make([]modulekit.Manifest, len(routes))
	for i, r := range routes {
		manifests[i] = r.manifest
	}
	return manifests
}

func mountModules(w *moduleWiring, routes []moduleRoute) ([]modulekit.Provider, error) {
	if err := modulekit.Validate(routeManifests(routes)); err != nil {
		return nil, err
	}
	modules := make([]modulekit.Provider, 0, len(routes))
	for _, r := range routes {
		m := r.build(w)
		if m == nil {
			return nil, fmt.Errorf("模块 %s 缺少实例或必要依赖", r.manifest.Name)
		}
		if name := m.ModuleManifest().Name; name != r.manifest.Name {
			return nil, fmt.Errorf("模块 %s 误接到 %s", r.manifest.Name, name)
		}
		switch current := m.(type) {
		case interface{ Setup() error }:
			if err := current.Setup(); err != nil {
				return nil, fmt.Errorf("挂载模块 %s: %w", r.manifest.Name, err)
			}
		case modulekit.SetupModule:
			current.Setup()
		default:
			return nil, fmt.Errorf("模块 %s 缺少 Setup 方法", r.manifest.Name)
		}
		modules = append(modules, m)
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
