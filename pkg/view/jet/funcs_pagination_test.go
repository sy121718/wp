package jet

import (
	"fmt"
	"go_wp/pkg/pagination"
	"net/url"

	"strings"
	"testing"
)

func TestPaginationGlobalsAreRegisteredByInjectGlobals(t *testing.T) {
	set := memSet(t, map[string]string{"probe/probe.html": "x"})
	injectGlobals(set)
	for _, name := range []string{"sprintf", "queryArgs", "queryURL", "withQuery", "paginationProps"} {
		if _, ok := set.LookupGlobal(name); !ok {
			t.Fatalf("全局 %q 未被 injectGlobals 注册 —— 模板里会渲染成函数地址而不是调用结果", name)
		}
	}
}

func TestQueryURLEscapesValuesLikeURLValues(t *testing.T) {
	for _, v := range []any{"&", "#", "%", "=", "+", "?", "a b", "汉 字", "~/!*'()", "", "page=1&x=2"} {
		got := queryURL("/admin/x", "q", v)
		want := "/admin/x?" + url.Values{"q": {stringify(v)}}.Encode()
		if got != want {
			t.Fatalf("值 %q：queryURL = %q，url.Values 口径 = %q", v, got, want)
		}
		if strings.Contains(got, "&amp;") {
			t.Fatalf("值 %q：Go 侧不得预转义（Jet 渲染时才转义一次），实际 %q", v, got)
		}
	}
}

func TestQueryURLSeparatorOrderAndDuplicates(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"有效筛选与重复参数", queryURL("/x?k=1", map[string]string{"q": " A&B", "k": "2"}, "k", 3), "/x?k=1&k=2&q=+A%26B&k=3"},
		{"空筛选", queryURL("/x", map[string]string{}, "k", 3), "/x?k=3"},
		{"空 base 回空串", queryURL("", "page", 1), ""},
		{"全空白 base 回空串", queryURL("   ", "page", 1), ""},
		{"无查询串用 ?", queryURL("/admin/x", "page", 2), "/admin/x?page=2"},
		{"已有查询串用 &", queryURL("/admin/x?status=1", "page", 2), "/admin/x?status=1&page=2"},
		{"现行链接形态逐字不变", queryURL("/admin/x", "page", 2, "limit", 20), "/admin/x?page=2&limit=20"},
		{"顺序按调用顺序、不排序", queryURL("/admin/x", "b", 1, "a", 2), "/admin/x?b=1&a=2"},
		{"同名键不去重", queryURL("/admin/x", "b", 1, "b", 2), "/admin/x?b=1&b=2"},
		{"base 已含同名参数时原样追加", queryURL("/admin/x?page=1", "page", 2), "/admin/x?page=1&page=2"},
		{"孤键忽略", queryURL("/admin/x", "page"), "/admin/x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("得到 %q，期望 %q", tc.got, tc.want)
			}
		})
	}
}

func TestQueryURLFragment(t *testing.T) {
	for _, test := range []struct{ base, want string }{
		{"/a#panel?x", "/a?q=A%23B#panel?x"},
		{"/a?x=1#panel", "/a?x=1&q=A%23B#panel"},
		{"/a?#panel", "/a?q=A%23B#panel"},
		{"/a?x=1&#panel", "/a?x=1&q=A%23B#panel"},
	} {
		if got := queryURL(test.base, "q", "A#B"); got != test.want {
			t.Errorf("%q 得到 %q，应为 %q", test.base, got, test.want)
		}
	}
}

func TestWithQueryInTemplate(t *testing.T) {
	for _, test := range []struct{ base, query, want string }{
		{"/a#panel", "", "/a#panel"},
		{"", "q=x", ""},
		{"/a?x=1#panel", "x=2&x=A%26B&k=%23", "/a?x=1&amp;x=2&amp;x=A%26B&amp;k=%23#panel"},
		{"javascript:alert(1)", "q=x", "#"},
		{"//host/", "", "#"},
		{"/a", "q=x#bad", "#"},
		{"/a", "q=%GG", "#"},
		{"/a", "q=x\nInjected=1", "#"},
		{"/a", "q=\" onload=alert(1)", "#"},
	} {
		out, err := p0plusRenderData(t, `<a :href='withQuery(.Base, .Query)'>x</a>`, map[string]any{"Base": test.base, "Query": test.query})
		if err != nil || out != `<a href="`+test.want+`">x</a>` {
			t.Errorf("%q + %q 得到 %q, %v", test.base, test.query, out, err)
		}
	}
}

func TestQueryURLPanicsOnNonStringKey(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("非字符串键必须 panic")
		}
		if !strings.Contains(strings.ToLower(fmt.Sprint(r)), "queryurl") {
			t.Fatalf("panic 里应指明函数名，实际: %v", r)
		}
	}()
	_ = queryURL("/admin/x", 1, "v")
}

func TestQueryURLRendersEscapedExactlyOnce(t *testing.T) {
	out, err := p0plusRenderData(t,
		`<a href="{{queryURL("/admin/mail", "page", 2, "limit", 20)}}">x</a>|{{queryURL("/admin/mail", "page", 2, "limit", 20)}}`, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Contains(out, "&amp;amp;") {
		t.Fatalf("出现双重转义（Go 侧预转义 + Jet 再转义）: %q", out)
	}
	if !strings.Contains(out, `href="/admin/mail?page=2&amp;limit=20"`) {
		t.Fatalf("属性位应恰好转义一次，实际: %q", out)
	}
	if !strings.Contains(out, "|/admin/mail?page=2&amp;limit=20") {
		t.Fatalf("文本位也应恰好转义一次，实际: %q", out)
	}
}

func TestSprintfFillsPositionalPlaceholders(t *testing.T) {
	if got, want := sprintf("共 %s 条，第 %s-%s 条", int64(120), 21, 40), "共 120 条，第 21-40 条"; got != want {
		t.Fatalf("Go 侧填充得到 %q，期望 %q", got, want)
	}

	out, err := p0plusRenderData(t,
		`{{pg := .["Pagination"]}}{{sprintf(t("pagerPageInfo", "共 %s 条，第 %s-%s 条"), pg.Total, pg.Start, pg.End)}}`,
		map[string]any{
			"Pagination": pagination.NewPage(120, 2, 20),
		})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if out != "共 120 条，第 21-40 条" {
		t.Fatalf("真实形态填充得到 %q", out)
	}

	out, err = p0plusRenderData(t, `{{sprintf("共 %s 条", 120)}}`, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if out != "共 120 条" || strings.Contains(out, "%!") {
		t.Fatalf("模板字面量应填成「共 120 条」，实际 %q", out)
	}
}

func TestSprintfHazardPredicate(t *testing.T) {
	if got := sprintf("共 %s 条，第 %s-%s 条", 1); !strings.Contains(got, "%!") {
		t.Fatalf("参数不足应留下 %%! 痕迹，实际 %q", got)
	}
	if got := sprintf("共 %s 条", 1, 2); !strings.Contains(got, "%!") {
		t.Fatalf("参数多余应留下 %%! 痕迹，实际 %q", got)
	}
	if got := sprintf(""); got != "" {
		t.Fatalf("空 pattern 应回空串，实际 %q", got)
	}
	if got := sprintf("共 %s 条", nil); got != "共  条" {
		t.Fatalf("nil 值应走 stringify 成空串，实际 %q", got)
	}
}

func TestNoPagingCalculationInJet(t *testing.T) {
	set := memSet(t, map[string]string{"probe/probe.html": "x"})
	injectGlobals(set)
	for _, name := range []string{"pageNumbers", "pager", "catalogPaginationProps"} {
		if _, ok := set.LookupGlobal(name); ok {
			t.Fatalf("Jet 不再派生分页 %s", name)
		}
	}
}

func TestQueryArgsReuseInTemplate(t *testing.T) {
	out, err := p0plusRenderData(t, `{{args := queryArgs("project", .Project, "orderId", .ID)}}
<a :href='queryURL("/a?x=1#part", args, "project", "B+")'>A</a>
<a :href='queryURL("/b", args)'>B</a>
<a :href='queryURL(.Bad, args)'>C</a>`, map[string]any{"Project": "A &/#", "ID": int64(42), "Bad": "javascript:alert(1)"})
	want := `<a href="/a?x=1&amp;project=A+%26%2F%23&amp;orderId=42&amp;project=B%2B#part">A</a>
<a href="/b?project=A+%26%2F%23&amp;orderId=42">B</a>
<a href="#">C</a>`
	if err != nil || strings.TrimSpace(out) != want {
		t.Fatalf("参数复用得到 %q %v", out, err)
	}
	for _, args := range []string{`"key"`, `1, "v"`, `.Map`} {
		if _, err := p0plusRenderData(t, `{{queryURL("/a", queryArgs(`+args+`))}}`, map[string]any{"Map": map[string]string{"x": "1"}}); err == nil {
			t.Errorf("应拒绝 %s", args)
		}
	}
}
