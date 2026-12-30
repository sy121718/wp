package productplan

import (
	"context"
	"fmt"
	"go_wp/internal/builder/commerceport"
	"go_wp/pkg/builder/core"
	"strings"
	"testing"
)

type catalogRows []map[string]any

func (r catalogRows) ResolveCollection(_ context.Context, s string, f map[string]string) ([]map[string]any, error) {
	if s != "content:product" || f["status"] != "published" {
		return nil, fmt.Errorf("集合或状态不符")
	}
	return r, nil
}
func TestPlanPublicVariants(t *testing.T) {
	variants := `[{"id":"hidden","enabled":false},{"id":"one","enabled":true,"price":"19.99","options":{"size":"m","color":"blue"}}]`
	rows := catalogRows{{"slug": "book", "url": "/book", "variants": variants, "defaultImage": "javascript:unsafe"}, {"slug": "other", "url": "javascript:unsafe", "variants": variants}}
	ctx := &core.RenderContext{ProjectID: "p", Context: commerceport.WithCatalogSite(context.Background(), "site"), Collection: rows}
	v, err := BuildView(&Props{}, ctx)
	if err != nil || v.Scope != "p/site" || !strings.Contains(v.Items, "19.99") || strings.Contains(v.Items, "unsafe") || strings.Contains(v.Items, "hidden") || !strings.Contains(v.Items, `"color":"blue","size":"m"`) {
		t.Fatalf("%+v %v", v, err)
	}
	commerceport.SetCommerce(ctx, commerceport.CommerceSettings{CatalogMode: true})
	v, err = BuildView(&Props{}, ctx)
	if err != nil || strings.Contains(v.Items, "19.99") || !strings.Contains(v.Items, "book") {
		t.Fatalf("%+v %v", v, err)
	}
	rows[0]["variants"] = "bad"
	if _, err = BuildView(&Props{}, ctx); err == nil {
		t.Fatal("未拒绝损坏规格")
	}
}
func TestPlanPicks(t *testing.T) {
	for _, p := range []Props{{Mode: "bad"}, {Items: []Pick{{Slug: "a"}, {Slug: "a"}}}, {Items: []Pick{{Slug: "a", Options: "color=r&color=b"}}}, {Limit: 101}, {Mode: "detail", Items: []Pick{{Slug: "a"}, {Slug: "b"}}}} {
		if validateExtra(&p, "") == nil {
			t.Fatalf("%+v", p)
		}
	}
	p := Props{Mode: "group", Items: []Pick{{Slug: "a", Options: "color=b&size=m"}}}
	if err := validateExtra(&p, ""); err != nil {
		t.Fatal(err)
	}
	v, err := BuildView(&p, nil)
	if err != nil || v.Hub || !strings.Contains(v.Items, "size=m") {
		t.Fatalf("%+v %v", v, err)
	}
}
