package builder

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// 通用画廊组件的图集字段来源：手填 items 仍留着，渲染时换成当前实体字段。
func TestGalleryComponentsReadEntityMediaField(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	content := stubPropResolver{"product.images": `["https://cdn.test/a.jpg","https://cdn.test/b.jpg"]`}
	for _, kind := range []string{"core.imagecarousel", "core.arcgallery"} {
		t.Run(kind, func(t *testing.T) {
			page := &Page{
				Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
				Root: []*core.Node{{
					ID:    "media",
					Type:  kind,
					Props: json.RawMessage(`{"itemsField":"product.images","items":[{"url":"https://cdn.test/placeholder.jpg"}]}`),
				}},
			}
			compiled, err := Compile(page, WithComponentSet(set), WithContentResolver(content))
			if err != nil {
				t.Fatalf("Compile 失败: %v", err)
			}
			for _, want := range []string{"https://cdn.test/a.jpg", "https://cdn.test/b.jpg"} {
				if !strings.Contains(compiled.HTML, want) {
					t.Fatalf("%s 应渲染图集字段里的 %q:\n%s", kind, want, compiled.HTML)
				}
			}
			if strings.Contains(compiled.HTML, "placeholder.jpg") {
				t.Fatalf("%s 填了图集字段后不应再用手填占位:\n%s", kind, compiled.HTML)
			}
		})
	}
}
