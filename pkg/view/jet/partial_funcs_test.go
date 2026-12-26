package jet

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"

	"go_wp/pkg/pagination"
	"go_wp/pkg/view/ui"
)

// 全局短标签的空态 / 分页 / CSRF 三个入口。
//
// 断言走真实片段源（从 ui.TemplatesFS 读出后装进内存 loader），
// 与生产同一条「Go 委托固定 Jet 片段」的路径；Go 侧只搬事实、不拼 HTML。

func realPartialSource(t *testing.T, name string) string {
	t.Helper()
	src, err := fs.ReadFile(ui.TemplatesFS(), name)
	if err != nil {
		t.Fatalf("读取公共片段 %s 失败: %v", name, err)
	}
	return string(src)
}

func shortTagSet(t *testing.T, page string) *jet.Set {
	t.Helper()
	set := memHTMLSet(t, map[string]string{
		emptyStatePartialPath:                   realPartialSource(t, emptyStatePartialPath),
		"admin/partials/empty_state_shell.html": realPartialSource(t, "admin/partials/empty_state_shell.html"),
		csrfFieldPartialPath:                    realPartialSource(t, csrfFieldPartialPath),
		"admin/partials/pagination.html":        realPartialSource(t, "admin/partials/pagination.html"),
		"admin/partials/pager_control.html":     realPartialSource(t, "admin/partials/pager_control.html"),
		createdLinkPartialPath:                  realPartialSource(t, createdLinkPartialPath),
		statSparkPartialPath:                    realPartialSource(t, statSparkPartialPath),
		"probe/page.html":                       page,
	})
	set.AddGlobal("t", TranslateFunc("zh-CN"))
	return set
}

func executeShortTag(t *testing.T, set *jet.Set, data any) string {
	t.Helper()
	tpl, err := set.GetTemplate("probe/page.html")
	if err != nil {
		t.Fatalf("编译探针模板失败: %v", err)
	}
	var buf strings.Builder
	if err := tpl.Execute(&buf, jet.VarMap{}, data); err != nil {
		t.Fatalf("执行短标签失败: %v", err)
	}
	return buf.String()
}

func TestEmptyStateShortTag(t *testing.T) {
	out := executeShortTag(t, shortTagSet(t, `{{emptyState("没有数据")}}`), nil)
	if !strings.Contains(out, `<div class="empty-state" role="status">`) ||
		!strings.Contains(out, `<p class="empty-title">没有数据</p>`) {
		t.Fatalf("空态短标签产物不符：%q", out)
	}
	if strings.Contains(out, "empty-actions") {
		t.Fatalf("未给动作时不应渲染空态动作：%q", out)
	}

	out = executeShortTag(t, shortTagSet(t, `{{emptyState("没有数据", "/admin/new", "新建")}}`), nil)
	for _, want := range []string{`href="/admin/new"`, `<a class="btn" href="/admin/new">新建</a>`} {
		if !strings.Contains(out, want) {
			t.Fatalf("带动作的空态缺少 %q：%q", want, out)
		}
	}
}

func TestEmptyStateShortTagEscapes(t *testing.T) {
	out := executeShortTag(t, shortTagSet(t, `{{emptyState(.)}}`), `a & b <c>`)
	if strings.Contains(out, "<c>") || strings.Contains(out, "a & b") {
		t.Fatalf("空态标题未转义：%q", out)
	}
	if !strings.Contains(out, "a &amp; b &lt;c&gt;") {
		t.Fatalf("空态标题应转义输出：%q", out)
	}
}

func TestCSRFShortTagRendersFromContext(t *testing.T) {
	out := executeShortTag(t, shortTagSet(t, `{{csrfField()}}`), map[string]any{"csrf_token": "tok-1"})
	want := `<input type="hidden" name="csrf_token" value="tok-1">`
	if strings.TrimSpace(out) != want {
		t.Fatalf("CSRF 短标签产物 %q，期望 %q", out, want)
	}

	out = executeShortTag(t, shortTagSet(t, `{{csrfField()}}`), map[string]any{})
	if !strings.Contains(out, `value=""`) {
		t.Fatalf("缺 csrf_token 时应渲染空 value：%q", out)
	}

	out = executeShortTag(t, shortTagSet(t, `{{csrfField()}}`), map[string]any{"csrf_token": `a"b<c`})
	if strings.Contains(out, `value="a"b`) || strings.Contains(out, "<c") {
		t.Fatalf("CSRF token 未转义：%q", out)
	}

	// struct 上下文下经 VarMap 兜底读取 csrf_token（例如 include 局部片段时）.
	set := shortTagSet(t, `{{csrfField()}}`)
	tpl, err := set.GetTemplate("probe/page.html")
	if err != nil {
		t.Fatal(err)
	}
	vars := make(jet.VarMap)
	vars.Set("csrf_token", "varmap-tok")
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vars, struct{ Name string }{Name: "slot"}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(buf.String()) != `<input type="hidden" name="csrf_token" value="varmap-tok">` {
		t.Fatalf("VarMap 兜底渲染异常：%q", buf.String())
	}
}

func TestPaginationDirective(t *testing.T) {
	page := pagination.NewPage(120, 5, 20)
	out := executeShortTag(t, shortTagSet(t, `<nav x-pagination :page=".Pagination" :path='.["req_path"]'></nav>`), map[string]any{
		"Pagination": page,
		"req_path":   "/admin/x?page=5",
	})
	for _, want := range []string{
		`<nav class="pagination"`,
		`共 120 条`,
		`href="/admin/x?page=4&amp;limit=20"`,
		`href="/admin/x?page=6&amp;limit=20"`,
		`<span class="pagination-btn is-active">5</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("分页指令产物缺少 %q：\n%s", want, out)
		}
	}
}

func TestPaginationDirectiveMissingFactRendersNothing(t *testing.T) {
	out := executeShortTag(t, shortTagSet(t, `<nav x-pagination :page='(.Pagination ?? nil)' :path='(.["req_path"] ?? "")'></nav>`), map[string]any{})
	if strings.TrimSpace(out) != "" {
		t.Fatalf("没有分页事实时不应输出任何字节：%q", out)
	}
}

func TestCreatedLinkShortTag(t *testing.T) {
	out := executeShortTag(t, shortTagSet(t,
		`{{createdLink("商品 A 已创建", "/admin/products/edit?product=p1", "编辑")}}`), nil)
	for _, want := range []string{
		`<p role="status">商品 A 已创建`,
		`<a data-created-link href="/admin/products/edit?product=p1">编辑</a>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("createdLink 产物缺少 %q：%q", want, out)
		}
	}

	// 迁移存量页面：第四个参数保留原有 data 钩子，表单选择器不必改。
	out = executeShortTag(t, shortTagSet(t,
		`{{createdLink("块已创建", "/workbench?block=b1", "打开", "data-block-created-link")}}`), nil)
	if !strings.Contains(out, `data-block-created-link`) || strings.Contains(out, `data-created-link="`) {
		t.Fatalf("自定义 data 钩子未生效：%q", out)
	}

	// 第四个参数只接受 data-* 小写 kebab；非法属性名回退默认钩子，不能拼进标签。
	out = executeShortTag(t, shortTagSet(t,
		`{{createdLink("x", "/y", "打开", "onmouseover")}}`), nil)
	if strings.Contains(out, "onmouseover") || !strings.Contains(out, "data-created-link") {
		t.Fatalf("非法 data 钩子未回退默认值：%q", out)
	}

	// 链接与文案都必须是 Jet 转义后的安全输出。
	out = executeShortTag(t, shortTagSet(t, `{{createdLink("标题 <x>", "/x?a=1&b=2", "编辑")}}`), nil)
	if strings.Contains(out, "<x>") || strings.Contains(out, `href="/x?a=1&b=2"`) {
		t.Fatalf("createdLink 未按 HTML 转义：%q", out)
	}
	if !strings.Contains(out, "标题 &lt;x&gt;") || !strings.Contains(out, "/x?a=1&amp;b=2") {
		t.Fatalf("createdLink 转义产物不符：%q", out)
	}
}

func TestStatSparkShortTag(t *testing.T) {
	type pt struct {
		NetSales int64
		Orders   int
	}
	out := executeShortTag(t, shortTagSet(t, `{{statSpark(.Series, "NetSales", "c2")}}`), map[string]any{
		"Series": []pt{{NetSales: 100}, {NetSales: 250}, {NetSales: 180}},
	})
	for _, want := range []string{`class="stat-spark"`, `data-wb-sparkline`, `data-tone="c2"`, `data-points="100,250,180"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("statSpark 结构体切片产物缺少 %q：%q", want, out)
		}
	}

	// 指针切片（含 nil）与非法 tone 回退 c1。
	out = executeShortTag(t, shortTagSet(t, `{{statSpark(.Series, "Orders", "red")}}`), map[string]any{
		"Series": []*pt{{Orders: 3}, nil, {Orders: 7}},
	})
	if !strings.Contains(out, `data-tone="c1"`) || !strings.Contains(out, `data-points="3,7"`) {
		t.Fatalf("statSpark 指针切片/非法 tone 回退异常：%q", out)
	}

	// 数值切片（int64 / float64）。
	out = executeShortTag(t, shortTagSet(t, `{{statSpark(.Nums, "", "c5")}}`), map[string]any{
		"Nums": []float64{12.5, 18.25, 15},
	})
	if !strings.Contains(out, `data-tone="c5"`) || !strings.Contains(out, `data-points="12.5,18.25,15"`) {
		t.Fatalf("statSpark 数值切片产物异常：%q", out)
	}

	// 不足 2 点与缺键安静返回空输出。
	for _, tc := range []map[string]any{
		{},
		{"Series": []pt{{NetSales: 10}}},
	} {
		out = executeShortTag(t, shortTagSet(t, `{{statSpark(.Series, "NetSales", "c1")}}`), tc)
		if strings.TrimSpace(out) != "" {
			t.Fatalf("statSpark 点数不足或缺键应输出空，实际：%q", out)
		}
	}
}

func TestCSRFFieldNestedContext(t *testing.T) {
	for _, tag := range []string{`{{import "/admin/partials/csrf_field.html"}}{{yield csrfField()}}`, `{{csrfField()}}`} {
		set := memSet(t, map[string]string{
			csrfFieldPartialPath: realPartialSource(t, csrfFieldPartialPath),
			"page.html":          `{{include "./form.html" .Selected}}`,
			"form.html":          tag,
		})
		tpl, err := set.GetTemplate("page.html")
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name     string
			token    any
			selected any
			escaped  string
		}{
			{"嵌套结构体", `a"b<c&`, struct{}{}, `a&#34;b&lt;c&amp;`},
			{"缺少令牌", nil, struct{}{}, ""},
			{"空请求令牌优先", "", map[string]any{"csrf_token": "nested"}, ""},
			{"请求令牌优先", "second", map[string]any{"csrf_token": "nested"}, "second"},
		} {
			data := map[string]any{"Selected": tc.selected}
			if tc.token != nil {
				data["csrf_token"] = tc.token
			}
			var buf strings.Builder
			if err := tpl.Execute(&buf, attachRequestVars(nil, data), data); err != nil {
				t.Errorf("%s %s: %v", tag, tc.name, err)
				continue
			}
			want := `<input type="hidden" name="csrf_token" value="` + tc.escaped + `">`
			if got := strings.TrimSpace(buf.String()); got != want {
				t.Errorf("%s %s: 得到 %q，期望 %q", tag, tc.name, got, want)
			}
		}
	}
}

func TestStatSparkOptionalSeries(t *testing.T) {
	set := shortTagSet(t, `{{statSpark(.Series.Rows, "", "c1")}}`)
	type series struct{ Rows []int }
	for _, data := range []any{map[string]any{}, map[string]any{"Series": (*series)(nil)}} {
		if out := executeShortTag(t, set, data); out != "" {
			t.Errorf("缺少序列时得到 %q", out)
		}
	}
	tpl, err := set.GetTemplate("probe/page.html")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, map[string]any{"Series": struct{}{}}); err == nil || !strings.Contains(err.Error(), "Rows") {
		t.Errorf("应报告结构体字段错误，得到 %v", err)
	}
}
