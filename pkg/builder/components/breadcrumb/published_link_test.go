package breadcrumb

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestBreadcrumbPublishedAncestors(t *testing.T) {
	ctx := &core.RenderContext{CurrentPath: "/en/products/pods", SiteBaseURL: "https://shop.example", RoutePublished: func(p string) bool { return p == "/en" }}
	v := BuildView(&Props{JSONLD: true}, ctx)
	if len(v.Items) != 3 || v.Items[1].URL != "https://shop.example/en" || !v.Items[2].Current || v.Items[2].URL != "https://shop.example/en/products/pods" {
		t.Fatalf("错误的站点层级 %+v", v.Items)
	}
	var doc ldDocView
	if err := json.Unmarshal([]byte(scriptJSONLD(t, v, "Home")), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.ItemListElement) != 3 {
		t.Fatal(doc.ItemListElement)
	}
	for i, row := range doc.ItemListElement {
		if row.Position != i+1 || row.Item != v.Items[i].URL {
			t.Fatalf("结构化数据与导航不一致 %+v", row)
		}
	}
	manual := BuildView(&Props{Items: []Item{{Label: "Shop", URL: "/custom"}, {Label: "Current", URL: "/current"}}}, ctx)
	if len(manual.Items) != 2 || !strings.HasSuffix(manual.Items[0].URL, "/custom") {
		t.Fatal(manual.Items)
	}
}
