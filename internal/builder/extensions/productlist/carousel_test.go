package productlist

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

func TestCarouselPerView(t *testing.T) {
	raw := map[string]any{"layout": "carousel", "dataMode": "static", "titleField": "item.name", "columns": "5", "carouselPerView": map[string]float64{"desktop": 3.7, "tablet": 2.5, "mobile": 1.25}, "carouselGapTablet": "14px", "carouselGapMobile": "9px"}
	if err := Widget.Validate(nodeOf(t, raw), map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	p := decodePropsOf(t, raw)
	saved, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var actual Props
	if err = json.Unmarshal(saved, &actual); err != nil {
		t.Fatal(err)
	}
	if actual.CarouselPerView != (CarouselPerView{3.7, 2.5, 1.25}) || actual.CarouselGapTablet != "14px" || actual.CarouselGapMobile != "9px" {
		t.Fatal(string(saved))
	}
	css := listCSSFor(&actual)
	for _, s := range []string{"(3.7 - 1)", "(2.5 - 1)", "(1.25 - 1)", "--sky-product-gap: 14px", "--sky-product-gap: 9px", "scroll-snap-align: start"} {
		if !strings.Contains(css, s) {
			t.Errorf("缺失轮播配置 %s", s)
		}
	}
	for _, kind := range []string{LayoutGrid, LayoutPagedGrid, LayoutList} {
		actual.Layout = kind
		if listCSSFor(&actual) != listCSSFor(&Props{Layout: kind, DataMode: DataModeStatic, Columns: "5"}) {
			t.Errorf("%s 被轮播字段影响", kind)
		}
	}
	fallback := listCSSFor(&Props{Layout: LayoutCarousel, Columns: "5"})
	for _, s := range []string{"(5 - 1)", "min(78%, 280px)", "100% - var(--sky-product-gap)"} {
		if !strings.Contains(fallback, s) {
			t.Error(s)
		}
	}
	for _, n := range []float64{.9, -1, 12.1, math.Inf(1), math.NaN()} {
		if err := validateExtra(&Props{Layout: LayoutCarousel, TitleField: "item.name", CarouselPerView: CarouselPerView{Tablet: n}}, ""); err == nil {
			t.Errorf("错误接受 %v", n)
		}
	}
	for _, n := range []float64{1, 12} {
		if err := validateExtra(&Props{DataMode: DataModeStatic, TitleField: "item.name", Layout: LayoutCarousel, CarouselPerView: CarouselPerView{Mobile: n}}, ""); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPublishedProductCarouselBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置 GOWP_JET_BROWSER=1 运行离线发布交互验收")
	}
	items := make([]map[string]string, 8)
	for i := range items {
		items[i] = map[string]string{"title": "测试商品", "price": "10", "link": "/goods"}
	}
	n := nodeOf(t, map[string]any{"layout": "carousel", "dataMode": "static", "titleField": "item.name", "carouselPerView": map[string]float64{"desktop": 3.7, "tablet": 3, "mobile": 2}, "gap": "20px", "carouselGapTablet": "20px", "carouselGapMobile": "10px", "staticItems": items})
	doc, err := builder.RenderDocument(compileQuickView(t, n))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "carousel.html")
	if err = os.WriteFile(file, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/carousel.py", file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("商品轮播发布页 %v\n%s", err, out)
	} else {
		t.Log(string(out))
	}
}

func TestCarouselInspectorFields(t *testing.T) {
	schema, err := core.SchemaJSON(&Props{})
	if err != nil {
		t.Fatal(err)
	}
	for idx, s := range []string{`{"layout":"carousel"}`, `{"layout":"carousel","carouselPerView":{"desktop":3.7,"tablet":0,"mobile":1.4}}`} {
		sections, err := editor.BuildInspectorSections(t.Context(), editor.InspectorInput{Node: &editor.DocNode{ID: "list", Type: Type, Props: json.RawMessage(s)}, Schemas: map[string]json.RawMessage{Type: schema}})
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, sec := range sections {
			for _, field := range sec.Fields {
				if strings.HasPrefix(field.Key, "carouselPerView.") {
					found++
					want := ""
					if idx == 1 {
						want = map[string]string{"carouselPerView.desktop": "3.7", "carouselPerView.tablet": "0", "carouselPerView.mobile": "1.4"}[field.Key]
					}
					if field.UI != "number" || field.Min != 0 || field.Max != 12 || field.Value != want {
						t.Errorf("%s 数值检查器 %s 取值 %q，预期 %q", field.Key, field.UI, field.Value, want)
					}
				}
			}
		}
		if found != 3 {
			t.Fatalf("轮播每屏商品数检查器字段只有 %d 个", found)
		}
	}
}
