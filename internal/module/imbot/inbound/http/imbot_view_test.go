package imbothttp

import (
	"go_wp/internal/templates"
	"go_wp/pkg/web"
	"testing"
)

func TestImbotViewBindings(t *testing.T) {
	for _, dev := range []bool{true, false} {
		r := web.New(templates.NewJetHTMLRender("internal/templates", dev))
		h := new(Handle)
		setupImbotPages(r.Group("/admin"), h)
		setupImbotAPI(r.Group("/api"), h)
		if err := r.Group("/admin/imbot").BindViews(); err != nil {
			t.Fatal(err)
		}
		if err := r.Group("/api/imbot").BindViews(); err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, route := range r.Routes() {
			if route.View.Template != "" {
				count++
			}
		}
		if count != 10 {
			t.Fatalf("已绑定 %d 个视图，应为 10", count)
		}
	}
}
