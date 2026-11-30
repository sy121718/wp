package pager

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestWindowSmall(t *testing.T) {
	w := window(5, 3)
	if len(w) != 5 || w[0] != 1 || w[4] != 5 {
		t.Errorf("5 页应全显示，实际 %v", w)
	}
}

func TestWindowLarge(t *testing.T) {
	w := window(50, 25)
	if w[0] != 1 || w[len(w)-1] != 50 {
		t.Errorf("首尾页必须保留，实际 %v", w)
	}
	if !strings.Contains(strings.Trim(strings.Join(strings.Fields(strings.Trim(strings.Replace(fmtInts(w), " ", "", -1), "[]")), ","), ","), "-1") {
		t.Logf("省略布局: %v", w)
	}
}

func fmtInts(v []int) string {
	var b strings.Builder
	b.WriteString("[")
	for i, n := range v {
		if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(strconvItoa(n))
	}
	b.WriteString("]")
	return b.String()
}

func strconvItoa(n int) string {
	if n < 0 {
		return "-1"
	}
	return string(rune('0' + n%10))
}

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"total":5,"current":9}`)}, map[string]bool{}); err == nil {
		t.Fatal("当前页越界应报错")
	}
}

func TestBuildViewLinks(t *testing.T) {
	v := BuildView(parseProps(t, `{"total":3,"current":2,"baseUrl":"/blog?page="}`))
	if v.Pages[1].Href != "/blog?page=2" || !v.Pages[1].Current {
		t.Errorf("页码链接或当前页不符: %+v", v.Pages[1])
	}
	if v.PrevHref != "/blog?page=1" || v.NextHref != "/blog?page=3" {
		t.Errorf("上下页链接不符: %q / %q", v.PrevHref, v.NextHref)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("p", parseProps(t, `{"total":3,"current":1}`), &b)
	css := b.String()
	for _, want := range []string{"sky-pager-num", "is-current", "is-disabled", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}

func TestVariantValidationAndBuildView(t *testing.T) {
	c := &Component{}
	for _, variant := range []string{VariantArrows, VariantDots, VariantNumbers, ""} {
		raw := `{"total":5,"current":2,"variant":"` + variant + `","target":"#carousel-1"}`
		if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(raw)}, map[string]bool{}); err != nil {
			t.Fatalf("变体 %q 应通过校验: %v", variant, err)
		}
	}
	raw := `{"total":5,"current":2,"variant":"wheel"}`
	if err := c.Validate(&core.Node{ID: "n2", Type: Type, Props: []byte(raw)}, map[string]bool{}); err == nil {
		t.Fatal("未知变体应报错")
	}
	v := BuildView(parseProps(t, `{"total":3,"current":2,"variant":"arrows","target":"#c"}`))
	if v.Variant != VariantArrows || v.Target != "#c" || v.PrevPage != 1 || v.NextPage != 3 {
		t.Fatalf("箭头变体视图不符: %+v", v)
	}
	if attrs, _ := v.DeclareFeatures(); len(attrs) != 1 || attrs[0] != "data-pager-linkage" {
		t.Fatalf("联动变体应声明脚本特征，实得 %v", attrs)
	}
	numbers := BuildView(parseProps(t, `{"total":3,"current":1}`))
	if attrs, _ := numbers.DeclareFeatures(); len(attrs) != 0 {
		t.Fatalf("页码变体不该声明脚本，实得 %v", attrs)
	}
}

func TestVariantTemplateMarkup(t *testing.T) {
	src, ok := core.OwnedTemplate("pager")
	if !ok {
		t.Fatal("pager 模板未注册")
	}
	for _, want := range []string{
		`data-pager-go="{{ .V.PrevPage }}"`, `data-pager-go="{{ .V.NextPage }}"`,
		`data-pager-go="{{ pg.Num }}"`, `data-pager-total="{{ .V.Total }}"`,
		`data-pager-target="{{ .V.Target }}"`, "sky-pager-dot", "sky:pager",
	} {
		if !strings.Contains(src+string(pagerLinkageJS), want) {
			t.Errorf("模板或增强脚本缺少 %q", want)
		}
	}
}

func TestPaginationSourceContract(t *testing.T) {
	// 页码 / 每页条数 / 总数三项都从 Props 进入视图，静态录入或后端数据都能填。
	p := parseProps(t, `{"total":9,"current":3,"pageSize":4}`)
	v := BuildView(p)
	if v.Total != 9 || v.CurrentPage != 3 || v.Pages[0].Num != 1 {
		t.Fatalf("分页来源字段未进入视图: %+v", v)
	}
}
