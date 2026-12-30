package productgallery

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	return s[field], nil
}

func TestBuildViewStaticDefaults(t *testing.T) {
	v, err := BuildView(&Props{
		DataMode:       ModeStatic,
		ThumbPos:       ThumbBottom,
		EnableZoom:     true,
		EnableLightbox: true,
		BadgeText:      "热销",
		DemoImages: []DemoImageItem{
			{URL: "/a.jpg", Alt: "图A"},
			{URL: "/b.jpg", Alt: "图B"},
		},
	}, nil)
	if err != nil {
		t.Fatalf("BuildView(static): %v", err)
	}
	if !v.HasImages || !v.ShowThumbs || len(v.Images) != 2 || v.Main.URL != "/a.jpg" {
		t.Fatalf("静态画廊构建异常: %+v", v)
	}
}

func TestBuildViewCurrentProduct(t *testing.T) {
	if _, err := BuildView(&Props{DataMode: ModeCurrent}, nil); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("当前商品缺少上下文应返回 ErrIncompleteNode，实际 %v", err)
	}
	content := stubContent{
		"product.name":         "X1 音响",
		"product.defaultImage": "https://img.test/main.jpg",
		"product.images":       `[{"url":"https://img.test/detail.jpg","alt":"细节"}]`,
	}
	v, err := BuildView(&Props{DataMode: ModeCurrent, ThumbPos: ThumbLeft}, content)
	if err != nil {
		t.Fatalf("BuildView(current): %v", err)
	}
	if !v.HasImages || len(v.Images) != 2 || v.ThumbPos != ThumbLeft {
		t.Fatalf("当前商品画廊异常: %+v", v)
	}
}

func TestCompileCSSLeftLayoutAndMobileFallback(t *testing.T) {
	var b core.CSSBuckets
	CompileCSS("g1", &Props{ThumbPos: ThumbLeft, AccentColor: "#e11d48"}, &b)
	css := b.String()
	for _, want := range []string{".sky-c-g1:where(:has(> .sky-pg-thumbs.is-left))", ".sky-pg-wall.is-grid2 .sky-pg-wall-item:only-child", "grid-template-columns:", "#e11d48", ".sky-pg-thumbs.is-left"} {
		if !strings.Contains(css, want) {
			t.Fatalf("样式缺失 %q\n%s", want, css)
		}
	}
}

func TestProductGalleryTemplateWrapsDataPgURLsWithSafeURL(t *testing.T) {
	for _, want := range []string{
		`data-pg-wall-open="{{ safeURL((img.URL)) }}"`,
		`data-pg-src="{{ safeURL((img.URL)) }}"`,
	} {
		if !strings.Contains(galleryTemplate, want) {
			t.Fatalf("图集模板缺少 safeURL 包裹的属性 %q", want)
		}
	}
	for _, raw := range []string{`data-pg-wall-open="{{ img.URL }}"`, `data-pg-src="{{ img.URL }}"`} {
		if strings.Contains(galleryTemplate, raw) {
			t.Fatalf("图集模板仍有未过滤的数据属性 %q", raw)
		}
	}
}
