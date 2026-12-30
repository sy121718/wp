package productlist

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestCatalogFilterPositionAndCollapse(t *testing.T) {
	for _, position := range []string{"left", "right", "top"} {
		for _, state := range []string{"", "open", "closed"} {
			kv := map[string]any{"layout": LayoutPagedGrid, "filterPosition": position, "filterCollapse": state, "collectionSource": collectionSourceProduct, "titleField": "item.name"}
			if err := Widget.Validate(nodeOf(t, kv), map[string]bool{}); err != nil {
				t.Fatal(err)
			}
			raw := renderProductList(t, buildViewOf(t, itemsColl(), kv, ""))
			if !strings.Contains(raw, `data-filter-position="`+position+`"`) || strings.Count(raw, `class="sky-product-list-filters"`) != 1 || !strings.Contains(raw, "data-catalog-reset") || !strings.Contains(raw, "data-catalog-search-form") {
				t.Fatalf("位置 %s 默认状态 %s 的筛选区或搜索工具不完整", position, state)
			}
			sizes := map[string]bool{"all": state == "open"}
			if state == "" {
				sizes = map[string]bool{"wide": true, "narrow": false}
			}
			if strings.Count(raw, `role="switch"`) != len(sizes) {
				t.Fatalf("状态 %s 开关数量错误", state)
			}
			for size, expanded := range sizes {
				_, rest, ok := strings.Cut(raw, `data-panel-size="`+size+`"`)
				label, _, _ := strings.Cut(rest, "</label>")
				if !ok || !strings.Contains(label, `type="checkbox" role="switch"`) || strings.Contains(label, "checked") != expanded {
					t.Fatalf("状态 %q, %s 开关应展开 %v：%s", state, size, expanded, label)
				}
			}
		}
	}
	var b core.CSSBuckets
	compileCSS("products", &Props{Layout: LayoutPagedGrid, CollectionSource: collectionSourceProduct}, &b)
	css := b.LayeredCSS()
	for _, size := range []string{"all", "wide", "narrow"} {
		rule := listRuleText(t, css, `[data-panel-size="`+size+`"] input:not(:checked)) + .sky-product-list-layout`)
		for _, property := range []string{"--panel-size: 0px", "--panel-row: 0fr", "--panel-gap: 0px", "--panel-visibility: hidden"} {
			if !strings.Contains(rule, property) {
				t.Errorf("%s 收起时缺少 %s", size, property)
			}
		}
	}
	for _, token := range []string{
		`[data-filter-position="right"]`, `[data-filter-position="top"]`,
		`@container (width >= 48rem)`, `@container (width < 48rem)`,
		`.sky-product-list-filter-toggle:has(input:focus-visible)`, `.sky-product-list-search:focus-within`,
		`flex-basis var(--catalog-ease)`, `grid-template-rows var(--catalog-ease)`,
	} {
		if !strings.Contains(css, token) {
			t.Errorf("缺少响应式筛选规则 %s", token)
		}
	}
}

func TestCatalogColumnsDeviceContract(t *testing.T) {
	for n := 1; n <= 12; n++ {
		value := strconv.Itoa(n)
		props := map[string]any{"layout": LayoutPagedGrid, "columns": value, "columnsTablet": value, "columnsMobile": value, "collectionSource": collectionSourceProduct, "titleField": "item.name"}
		if err := Widget.Validate(nodeOf(t, props), map[string]bool{}); err != nil {
			t.Fatalf("%s 列校验失败 %v", value, err)
		}
		p := decodePropsOf(t, props)
		var b core.CSSBuckets
		compileCSS("products", &p, &b)
		css := b.LayeredCSS()
		count := 3
		if n == 1 {
			count++
		} // 列表视图还会覆盖为单列。
		if strings.Count(css, "--catalog-author-columns: "+value+";") != 3 || strings.Count(css, "--sky-stagger-columns: "+value+";") != count || strings.Contains(css, "@container (width < 26rem)") {
			t.Fatalf("三端列数未独立生效 %s", value)
		}
		want := "repeat(" + value + ", minmax(0, 1fr))"
		if n == 1 {
			want = "1fr"
		}
		for _, rule := range []string{"@media (max-width: 1024px) {", "@media (max-width: 767px) {"} {
			if !strings.Contains(listRuleText(t, css, rule), "grid-template-columns: "+want+";") {
				t.Errorf("%s 缺少 %s", rule, want)
			}
		}
	}
	for _, key := range []string{"columns", "columnsTablet", "columnsMobile", "filterPosition", "filterCollapse"} {
		if err := Widget.Validate(nodeOf(t, map[string]any{"collectionSource": collectionSourceProduct, "titleField": "item.name", key: "13"}), map[string]bool{}); err == nil {
			t.Errorf("越界参数 %s 未拒绝", key)
		}
	}
	css := listCSSFor(&Props{Columns: "9", ColumnsMobile: "2"})
	if strings.Count(css, "--catalog-author-columns:") != 2 || !strings.Contains(css, "--catalog-author-columns: 9;") || !strings.Contains(css, "--catalog-author-columns: 2;") {
		t.Fatal("平板未继承桌面或手机被覆盖")
	}
}

func TestCatalogColumnActionsPreserveResponsiveDefaults(t *testing.T) {
	kv := map[string]any{"layout": LayoutPagedGrid, "columns": "12", "columnsTablet": "7", "columnsMobile": "1", "toolbar": "search,columns", "filterBrandId": pickB}
	v := buildViewOf(t, itemsColl(), kv, "")
	if len(v.ColumnOptions) != 7 || !strings.Contains(v.PushQuery, "columns=12") {
		t.Fatalf("列数或目录默认参数缺失 %+v", v.ColumnOptions)
	}
	for _, key := range []string{"list", "1", "2", "3", "4", "7", "12"} {
		found := false
		for _, opt := range v.ColumnOptions {
			if opt.Label != key {
				continue
			}
			q, _ := url.ParseQuery(opt.ActionQuery)
			if key == "list" {
				found = q.Get("layout") == LayoutList
			} else {
				found = q.Get("layout") == LayoutGrid && q.Get("columns") == key
			}
			if opt.Active != (key == "12") {
				t.Fatalf("活动列数错误 %+v", opt)
			}
		}
		if !found {
			t.Errorf("缺少访客切换 %s", key)
		}
	}
	for _, field := range v.FormFields {
		if field.Name == "layout" || field.Name == "columns" {
			t.Fatalf("普通表单不应把作者列数强制应用到所有断点 %+v", field)
		}
	}
	if strings.Contains(v.SearchClearHref, "columns=") || strings.Contains(v.SearchClearHref, "layout=") || !strings.Contains(v.SearchClearHref, "brandId=") {
		t.Fatal("清除搜索应保留筛选，不应覆盖列数")
	}
	kv["layout"] = LayoutList
	if list := buildViewOf(t, itemsColl(), kv, ""); !list.ColumnOptions[0].Active {
		t.Fatal("列表视图应选中列表")
	}
	kv["layout"] = LayoutCarousel
	if c := buildViewOf(t, itemsColl(), kv, ""); c.ShowColumns || len(c.ColumnOptions) != 0 {
		t.Fatal("轮播不应显示网格列数切换")
	}
}

func TestCatalogStaggerColumnsNeverEmitAuto(t *testing.T) {
	for _, layout := range []string{LayoutGrid, LayoutList, LayoutCarousel} {
		css := listCSSFor(&Props{Layout: layout, Columns: "auto", ColumnsTablet: "auto", ColumnsMobile: "auto"})
		if strings.Contains(css, "--sky-stagger-columns: auto") || !strings.Contains(css, "--sky-stagger-columns: 1;") {
			t.Fatal("自动列数与单行布局应跳过逐列延迟", css)
		}
	}
}
