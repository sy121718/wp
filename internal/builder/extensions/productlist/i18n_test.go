package productlist

import (
	"strings"
	"testing"

	"go_wp/public/lang"
)

// 模板取词契约：内置界面文案写在模板的 t 或 t:attr 里，Go 侧不再持有成品句。
func TestProductListTemplateLabelsUseT(t *testing.T) {
	tpl := productlistTemplate
	for _, want := range []string{
		`t("sitePrdsFilters", "筛选")`,
		`t("sitePrdsRating", "评分")`,
		`t("sitePrdsPrice", "价格")`,
		`t("sitePrdsApply", "应用价格")`,
		`t("sitePrdsSort", "排序")`,
		`t("sitePrdsPgSize", "每页")`,
		`t("sitePrdsView", "视图")`,
		`t("sitePrdsOnSale", "在售")`,
		`t:aria-label="sitePrdsPager|分页"`,
		`t("sitePrdsPrev", "上一页")`,
		`t("sitePrdsNext", "下一页")`,
		`t("sitePrdsNew", "新品")`,
		`t("sitePrdsCurPage", "第 %s 页")`,
		`t("plEmpty", "暂无商品")`,
		`t("plAll", "全部商品")`,
	} {
		if !strings.Contains(tpl, want) {
			t.Errorf("模板缺少取词 %s", want)
		}
	}
	for _, stale := range []string{".V.Labels.", ".V.PageText"} {
		if strings.Contains(tpl, stale) {
			t.Errorf("模板不应再输出 Go 侧文案字段 %s", stale)
		}
	}
}

func TestProductListDefaultsAreAuthorValuesOnly(t *testing.T) {
	if got := effectiveEmptyText(&Props{}); got != "" {
		t.Fatalf("空态默认文案应由模板兜底，Go 应返回空，实际 %q", got)
	}
	if got := effectiveListPageLinkText(&Props{}); got != "" {
		t.Fatalf("列表页链接默认文案应由模板兜底，Go 应返回空，实际 %q", got)
	}
}

func TestProductListPagerAccessibleLabel(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	view := buildViewOf(t, &fakePager{Total: 2}, map[string]any{"layout": LayoutPagedGrid, "pageSize": 1, "page": 1}, "")
	for _, code := range []string{"zh-CN", "en-US"} {
		label, ok := seed.Lookup(code, "sitePrdsPager")
		if !ok || label.Value == "" {
			t.Fatalf("%s 缺少分页词条", code)
		}
		markup := renderTranslatedProductList(t, view, func(key, fallback string) string {
			if entry, ok := seed.Lookup(code, key); ok {
				return entry.Value
			}
			return fallback
		})
		_, rest, ok := strings.Cut(markup, "<nav data-catalog-pager")
		nav, _, _ := strings.Cut(rest, ">")
		if !ok || !strings.Contains(nav, `aria-label="`+label.Value+`"`) {
			t.Errorf("%s 商品分页缺少读屏标签：%s", code, nav)
		}
	}
}
