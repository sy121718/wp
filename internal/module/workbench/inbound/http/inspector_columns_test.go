package workbenchhttp

import (
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

// 真实组件声明决定可见性、数字边界和 JSON 写入类型，隐藏的字段保留在面板中供模式切换。
func TestInspectorColumnFields(t *testing.T) {
	schemas, err := builder.ComponentSchemas()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		typ, props, counts, gap string
		numeric, perView        bool
	}{
		{"productList", `{}`, "columns:1-12 columnsTablet:1-12 columnsMobile:1-12", "gap", false, false},
		{"productList", `{"layout":"list","columns":"3"}`, "", "gap", false, false},
		{"productList", `{"layout":"carousel","columns":"auto"}`, "columns:1-12", "gap", false, true},
		{"articleList", `{"display":"grid"}`, "columns:2-6 columnsTablet:1-3 columnsMobile:1-2", "cardGap", false, false},
		{"articleList", `{"display":"list"}`, "", "cardGap", false, false},
		{"articleList", `{"display":"carousel"}`, "perViewDesktop:1-4 perViewTablet:1-4 perViewMobile:1-4", "gap", true, true},
		{"multicard", `{}`, "columns:1-6 columnsTablet:1-6 columnsMobile:1-6", "gap", true, false},
		{"pricingtoggle", `{}`, "columns:1-4", "", true, false},
		{"gallery", `{"mode":"grid"}`, "grid.columns.desktop:1-8 grid.columns.tablet:1-8 grid.columns.mobile:1-8", "grid.columnGap", true, false},
		{"imagecarousel", `{}`, "perView.desktop:1-6 perView.tablet:1-6 perView.mobile:1-6", "", true, true},
		{"infoboxcarousel", `{}`, "perView:1-4 perViewTablet:1-4 perViewMobile:1-2", "gap", true, true},
		{"infoboxcarousel", `{"displayMode":"grid"}`, "perView:1-4 perViewTablet:1-4 perViewMobile:1-2", "gap", true, false},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			n := &editor.DocNode{ID: "one", Type: "core." + tc.typ, Props: json.RawMessage(tc.props)}
			sections, err := editor.BuildInspectorSections(t.Context(), editor.InspectorInput{Node: n, Schemas: schemas})
			if err != nil {
				t.Fatal(err)
			}
			var visible []string
			var foundGap bool
			for _, s := range sections {
				for _, f := range s.Fields {
					if f.CondHidden {
						continue
					}
					if f.Key == tc.gap && s.Key == "layout" {
						foundGap = true
					}
					if f.UI != "columns" {
						continue
					}
					if s.Key != "layout" || f.Numeric != tc.numeric || f.PerView != tc.perView || foundGap {
						t.Errorf("%s 分组=%s 数字=%v 每屏=%v 间距在前=%v", f.Key, s.Key, f.Numeric, f.PerView, foundGap)
					}
					visible = append(visible, f.Key+":"+strconv.Itoa(f.Min)+"-"+strconv.Itoa(f.Max))
				}
			}
			if got := strings.Join(visible, " "); got != tc.counts {
				t.Errorf("可见数量字段=%q，需要 %q", got, tc.counts)
			}
			if tc.gap != "" && !foundGap {
				t.Errorf("布局缺少间距 %q", tc.gap)
			}
		})
	}
}
