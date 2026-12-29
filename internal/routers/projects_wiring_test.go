package routers

import (
	"path/filepath"
	"strings"
	"testing"

	orderhttp "go_wp/internal/module/order/http"
	orderservice "go_wp/internal/module/order/service"
	projecthttp "go_wp/internal/module/project/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/tools/modulewire"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// 旧判据仅检查 Projects 的字段名。生成器同时核对手写的构造、晚接与所有生成字段。
func TestModuleConstructorsWireProjects(t *testing.T) {
	if err := modulewire.Run(t.Context(), filepath.Join("..", ".."), true); err != nil {
		t.Fatal(err)
	}
}

func TestLoyaltyRejectsMissingService(t *testing.T) {
	w := &moduleWiring{
		platform:      &platform.Platform{},
		orders:        &orderhttp.OrderModule{Service: new(orderservice.Service)},
		projects:      &projecthttp.ProjectModule{Service: new(projectservice.Service), Sites: new(projectservice.SiteService)},
		visitorWrites: []web.Middleware{func(c *web.Ctx) { c.Next() }},
	}
	for _, tc := range []struct {
		name   string
		remove func(*moduleWiring)
	}{
		{"Platform", func(w *moduleWiring) { w.platform = nil }},
		{"Orders", func(w *moduleWiring) { w.orders = nil }},
		{"Orders", func(w *moduleWiring) { w.orders = &orderhttp.OrderModule{} }},
		{"Projects", func(w *moduleWiring) { w.projects = &projecthttp.ProjectModule{} }},
		{"Sites", func(w *moduleWiring) { w.projects = &projecthttp.ProjectModule{Service: w.projects.Service} }},
		{"PublicMiddleware", func(w *moduleWiring) { w.visitorWrites = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := *w
			tc.remove(&bad)
			m, err := bad.wireLoyalty()
			if m != nil || err == nil || !strings.Contains(err.Error(), "LoyaltyDeps."+tc.name) {
				t.Fatalf("应在构造前指出缺失的 %s，实际 %v", tc.name, err)
			}
		})
	}
	if m, err := w.wireLoyalty(); err != nil || m == nil || m.Service == nil {
		t.Fatalf("完整实例应构造成功，实际 %v", err)
	}
}
