package templates

import (
	"fmt"
	"go_wp/pkg/pagination"
	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	pageviewui "go_wp/pkg/view/ui"
	"golang.org/x/net/html"
	"reflect"
	"strings"
	"testing"
)

// renderPropsPartial 用真实模板源渲染一个公共片段，入参是 props struct，取词走执行期 t。
func renderPropsPartial(t *testing.T, name string, data any) string {
	t.Helper()
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.GetTemplate(name)
	if err != nil {
		t.Fatalf("编译片段 %s 失败: %v", name, err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_ string, fallback string) string { return fallback })
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, data); err != nil {
		t.Fatalf("渲染片段 %s 失败: %v", name, err)
	}
	return buf.String()
}

func TestPaginationPropsFromFacts(t *testing.T) {
	p := pagination.NewPage(120, 3, 20)
	props := pageviewui.NewPagination(p, "/admin/x?page=3&limit=20")
	if !reflect.DeepEqual(props.Page, p) {
		t.Fatalf("构造器应原样搬运分页事实（不改档位、不派生），得到 %+v", props.Page)
	}
	if props.ReqPath != "/admin/x?page=3&limit=20" {
		t.Fatalf("ReqPath 应保留入参原值，得到 %q", props.ReqPath)
	}
	if !props.Present {
		t.Fatal("给了真实事实时 Present 应为真（模板据此保留旧 isset 守卫的空白边界）")
	}

	ptr := pageviewui.NewPagination(&p, "")
	if !reflect.DeepEqual(ptr.Page, p) {
		t.Fatalf("指针入参应解引用，得到 %+v", ptr.Page)
	}
}

func TestPaginationPropsCustomKeysAndFilters(t *testing.T) {
	p := pagination.NewPage(60, 2, 20)
	props := pageviewui.NewPagination(p, "/admin/mail?account_page=2&q=a&q=b&other_page=7", "account_page", "")
	html := renderPropsPartial(t, "admin/partials/pagination.html", props)
	if !strings.Contains(html, `href="/admin/mail?other_page=7&amp;q=a&amp;q=b&amp;account_page=3"`) || strings.Contains(html, "limit=") {
		t.Fatalf("未按模板参数保留筛选 %s", html)
	}
	for _, v := range []any{nil, (*pagination.Page)(nil), "not-a-page"} {
		if missing := pageviewui.NewPagination(v, "/admin/x"); missing.Present || !reflect.DeepEqual(missing.Page, pagination.Page{}) {
			t.Fatalf("无效分页 %v", missing)
		}
	}
}

func TestCatalogPaginationUsesSizeParameter(t *testing.T) {
	p := pagination.NewPage(120, 99, 20)
	props := pageviewui.NewPagination(p, "/admin/products?size=20&page=99", "page", "size")
	html := renderPropsPartial(t, "admin/partials/pagination.html", props)
	for _, want := range []string{
		"共 120 条，第 101-120 条",
		`<span class="pagination-btn is-active">6</span>`,
		`href="/admin/products?page=5&amp;size=20"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("目录分页缺少 %q：%s", want, html)
		}
	}
	if strings.Contains(html, "limit=") || strings.Contains(html, "size=20&amp;size=20") {
		t.Fatalf("目录分页不得带 limit 或重复 size：%s", html)
	}
	if strings.Contains(html, "1961") || strings.Contains(html, "-79") {
		t.Fatalf("越界页码必须被夹取，不能出现错误区间：%s", html)
	}
}

func TestPaginationPartialExecutesPropsStruct(t *testing.T) {
	p := pagination.NewPage(120, 3, 20)
	html := renderPropsPartial(t, "admin/partials/pagination.html", pageviewui.NewPagination(p, "/admin/x"))

	for _, want := range []string{
		`<nav class="pagination" aria-label="分页">`,
		`<div class="pagination-info">共 120 条，第 41-60 条</div>`,
		`<a class="pagination-btn" href="/admin/x?page=2&amp;limit=20">上一页</a>`,
		`<span class="pagination-btn is-active">3</span>`,
		`<a class="pagination-btn" href="/admin/x?page=4&amp;limit=20">下一页</a>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("片段输出缺少 %q\n%s", want, html)
		}
	}
}

func TestPaginationPartialBoundaries(t *testing.T) {
	cases := []struct {
		name string
		page pagination.Page
		want []string
		deny []string
	}{
		{
			name: "空集不渲染",
			page: pagination.NewPage(0, 1, 20),
			deny: []string{"<nav", "pagination-btn"},
		},
		{
			name: "单页不渲染",
			page: pagination.NewPage(20, 1, 20),
			deny: []string{"<nav", "pagination-btn"},
		},
		{
			name: "首页：上一页禁用、下一页可达",
			page: pagination.NewPage(120, 1, 20),
			want: []string{
				`<span class="pagination-btn is-disabled">上一页</span>`,
				`<span class="pagination-btn is-active">1</span>`,
				`<a class="pagination-btn" href="/x?page=2&amp;limit=20">下一页</a>`,
			},
		},
		{
			name: "末页：下一页禁用、上一页可达",
			page: pagination.NewPage(120, 6, 20),
			want: []string{
				`<a class="pagination-btn" href="/x?page=5&amp;limit=20">上一页</a>`,
				`<span class="pagination-btn is-active">6</span>`,
				`<span class="pagination-btn is-disabled">下一页</span>`,
			},
			deny: []string{`href="/x?page=7`},
		},
		{
			name: "中段有省略号槽",
			page: pagination.NewPage(999, 20, 20),
			want: []string{`<span class="pagination-btn is-disabled">…</span>`},
		},
		{
			name: "页码超上界夹到末页",
			page: pagination.NewPage(120, 99, 20),
			want: []string{`<span class="pagination-btn is-active">6</span>`, `共 120 条，第 101-120 条`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html := renderPropsPartial(t, "admin/partials/pagination.html", pageviewui.NewPagination(tc.page, "/x"))
			for _, want := range tc.want {
				if !strings.Contains(html, want) {
					t.Fatalf("缺少 %q\n%s", want, html)
				}
			}
			for _, deny := range tc.deny {
				if strings.Contains(html, deny) {
					t.Fatalf("不该出现 %q\n%s", deny, html)
				}
			}
		})
	}
}

func TestBadgePartialExecutesPropsStruct(t *testing.T) {
	html := renderPropsPartial(t, "admin/partials/badge.html", pageviewui.NewBadge("warning", "库存读取失败"))
	if want := `<span class="badge badge-warning">库存读取失败</span>`; !strings.Contains(html, want) {
		t.Fatalf("徽标输出应为 %q，实际 %q", want, html)
	}

	// 文案含 HTML 特殊字符时由模板统一转义（片段不拼 HTML）。
	escaped := renderPropsPartial(t, "admin/partials/badge.html", pageviewui.NewBadge("mute", `a & b <c>`))
	if !strings.Contains(escaped, `a &amp; b &lt;c&gt;`) {
		t.Fatalf("徽标文案应被转义，实际 %q", escaped)
	}
}

func TestBadgePartialDoesNotTranslate(t *testing.T) {
	// 片段不取词：执行期 t 被换成一个「一旦调用就失败」的闭包，渲染仍必须成功，
	// 且 label 原样上屏 —— 证明片段只是输出已取好词的文本。
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.GetTemplate("admin/partials/badge.html")
	if err != nil {
		t.Fatalf("编译片段失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(key, fallback string) string {
		panic("badge 片段不应调用取词函数，key=" + key)
	})
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, pageviewui.NewBadge("success", "已启用")); err != nil {
		t.Fatalf("渲染失败（片段不该取词）: %v", err)
	}
	if got := buf.String(); !strings.Contains(got, "已启用") || strings.Contains(got, "启用") && strings.Contains(got, "success") == false {
		t.Fatalf("label 应原样上屏，得到 %q", got)
	}
}

func TestBadgeShortTagRendersAndEscapes(t *testing.T) {
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.Parse("badge_short_tag_test", `{{badge("mute", .)}}`)
	if err != nil {
		t.Fatalf("解析短标签失败: %v", err)
	}
	var buf strings.Builder
	if err := tpl.Execute(&buf, jet.VarMap{}, `a & b <c>`); err != nil {
		t.Fatalf("执行短标签失败: %v", err)
	}
	want := `<span class="badge badge-mute">a &amp; b &lt;c&gt;</span>`
	if got := strings.TrimSpace(buf.String()); got != want {
		t.Fatalf("badge 短标签输出不符:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestTaskBadgeShortTagRendersAllStatuses(t *testing.T) {
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.Parse("task_badge_short_tag_test", `{{taskBadge(.Status)}}`)
	if err != nil {
		t.Fatalf("解析 taskBadge 短标签失败: %v", err)
	}
	cases := []struct {
		status string
		tone   string
		want   string
	}{
		{"queued", "mute", "KEY:trfCrawlQueued"},
		{"running", "info", "KEY:trfRunning"},
		{"completed", "success", "KEY:trfDone"},
		{"partial", "warning", "KEY:trfPartial"},
		{"cancelled", "mute", "KEY:trfCanceled"},
		{"failed", "danger", "KEY:trfFailed"},
	}
	for _, tc := range cases {
		vars := jet.VarMap{}
		vars.Set("t", func(key, fallback string) string { return "KEY:" + key })
		var buf strings.Builder
		if err := tpl.Execute(&buf, vars, struct{ Status string }{Status: tc.status}); err != nil {
			t.Fatalf("status=%s 执行失败: %v", tc.status, err)
		}
		got := strings.TrimSpace(buf.String())
		want := `<span class="badge badge-` + tc.tone + `">` + tc.want + `</span>`
		if got != want {
			t.Errorf("status=%s:\ngot:  %q\nwant: %q", tc.status, got, want)
		}
	}
}

func TestAIJobBadgeShortTag(t *testing.T) {
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.Parse("ai_job_badge_short_tag_test", `{{aiJobBadge(.State)}}`)
	if err != nil {
		t.Fatalf("解析 aiJobBadge 短标签失败: %v", err)
	}
	cases := []struct {
		state string
		tone  string
		want  string
	}{
		{"ready", "info", "KEY:aiJobReady"},
		{"running", "info", "KEY:aiJobRunning"},
		{"paused", "warning", "KEY:aiJobPaused"},
		{"succeeded", "success", "KEY:aiJobSucceeded"},
		{"failed", "danger", "KEY:aiJobFailed"},
		{"cancelled", "mute", "KEY:aiJobCancelled"},
	}
	for _, tc := range cases {
		vars := jet.VarMap{}
		vars.Set("t", func(key, fallback string) string { return "KEY:" + key })
		var buf strings.Builder
		if err := tpl.Execute(&buf, vars, struct{ State string }{State: tc.state}); err != nil {
			t.Fatalf("state=%s 执行失败: %v", tc.state, err)
		}
		got := strings.TrimSpace(buf.String())
		want := `<span class="badge badge-` + tc.tone + `">` + tc.want + `</span>`
		if got != want {
			t.Errorf("state=%s:\ngot:  %q\nwant: %q", tc.state, got, want)
		}
	}
}

func TestSeverityBadgeShortTag(t *testing.T) {
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.Parse("severity_badge_short_tag_test", `{{severityBadge(.Severity)}}`)
	if err != nil {
		t.Fatalf("解析 severityBadge 短标签失败: %v", err)
	}
	cases := []struct {
		severity string
		tone     string
		want     string
	}{
		{"high", "danger", "KEY:trfSevHigh"},
		{"medium", "warning", "KEY:trfSevMedium"},
		{"low", "mute", "KEY:trfSevLow"},
	}
	for _, tc := range cases {
		vars := jet.VarMap{}
		vars.Set("t", func(key, fallback string) string { return "KEY:" + key })
		var buf strings.Builder
		if err := tpl.Execute(&buf, vars, struct{ Severity string }{Severity: tc.severity}); err != nil {
			t.Fatalf("severity=%s 执行失败: %v", tc.severity, err)
		}
		got := strings.TrimSpace(buf.String())
		want := `<span class="badge badge-` + tc.tone + `">` + tc.want + `</span>`
		if got != want {
			t.Errorf("severity=%s:\ngot:  %q\nwant: %q", tc.severity, got, want)
		}
	}
}

// TestPaginationBadgeThroughRealPages 走真实后台页面（同一份模板源、同一份全局函数），
// 证明两个片段在真实调用点（struct props，不是手工 map）下确实渲染出分页条与徽标。
func TestPaginationBadgeThroughRealPages(t *testing.T) {
	tr := func(key, fallback string) string { return fallback }
	set := newAdminTitleSet(t)

	data := adminTitleData(tr, titleLangZh)
	data["NavItems"] = []any{}
	data["NavCurrentPath"] = "/admin/ai/audit"
	data["req_path"] = "/admin/ai/audit?page=2&status=ok"
	data["Filter"] = map[string]any{"Tool": "search", "Status": "ok", "Session": int64(0), "From": "", "To": ""}
	data["TotalText"] = "45"
	data["Rows"] = []any{
		map[string]any{
			"CreateTime": "2026-11-18 10:00", "ToolName": "search", "SessionID": int64(7),
			"Status": "ok", "LatencyMs": 12, "ResultLen": 100, "Truncated": false,
			"ArgumentsSummary": "{}", "ResultSummary": "{}",
		},
		map[string]any{
			"CreateTime": "2026-11-18 10:01", "ToolName": "fetch", "SessionID": int64(7),
			"Status": "failed", "LatencyMs": 40, "ResultLen": 5, "Truncated": true,
			"ArgumentsSummary": "{}", "ResultSummary": "{}",
		},
	}
	data["Pagination"] = pagination.NewPage(45, 2, 20)

	out, err := render(t, set, "admin/ai/audit.html", data, titleScope(tr, titleLangZh))
	if err != nil {
		t.Fatalf("审计页渲染失败: %v", err)
	}
	for _, want := range []string{
		`<nav class="pagination"`,
		`共 45 条，第 21-40 条`,
		`<span class="pagination-btn is-active">2</span>`,
		`<span class="badge badge-success">成功</span>`,
		`<span class="badge badge-warning">已剪枝</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("审计页（真实调用点）缺少 %q", want)
		}
	}
}

// 全局短标签的空态 / 分页 / CSRF 入口：走真实复合模板源，验证 Go 委托 Jet 片段
// 后仍按请求取词、按 Jet 转义，且与 include 片段产物同形。
func TestEmptyStateShortTagThroughRealLoader(t *testing.T) {
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.Parse("empty_state_short_tag_probe", `{{emptyState("空 & <态", "/admin/new", "新建")}}`)
	if err != nil {
		t.Fatalf("解析空态短标签失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_ string, fallback string) string { return fallback })
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, nil); err != nil {
		t.Fatalf("执行空态短标签失败: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		`<div class="empty-state" role="status">`,
		`空 &amp; &lt;态`,
		`<a class="btn" href="/admin/new">新建</a>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("空态短标签缺少 %q：\n%s", want, out)
		}
	}
}

func TestPagerBarShortTagThroughRealLoader(t *testing.T) {
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.Parse("pager_bar_short_tag_probe", `{{pagerBar(.Pagination, .["req_path"])}}`)
	if err != nil {
		t.Fatalf("解析分页短标签失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_ string, fallback string) string { return fallback })
	var buf strings.Builder
	page := pagination.NewPage(45, 2, 20)
	if err := tpl.Execute(&buf, vars, map[string]any{
		"Pagination": page, "req_path": "/admin/ai/audit?page=2",
	}); err != nil {
		t.Fatalf("执行分页短标签失败: %v", err)
	}
	out := buf.String()
	for _, want := range []string{`<nav class="pagination"`, "共 45 条", `href="/admin/ai/audit?page=3&amp;limit=20"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("分页短标签缺少 %q：\n%s", want, out)
		}
	}

	buf.Reset()
	if err := tpl.Execute(&buf, vars, map[string]any{}); err != nil {
		t.Fatalf("缺分页事实时执行失败: %v", err)
	}
	if strings.TrimSpace(buf.String()) != "" {
		t.Fatalf("缺分页事实时不应输出：%q", buf.String())
	}
}

func TestCSRFShortTagThroughRealLoader(t *testing.T) {
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.Parse("csrf_short_tag_probe", `{{csrfField()}}`)
	if err != nil {
		t.Fatalf("解析 CSRF 短标签失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_ string, fallback string) string { return fallback })
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, map[string]any{"csrf_token": `a"b<c`}); err != nil {
		t.Fatalf("执行 CSRF 短标签失败: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `name="csrf_token"`) || strings.Contains(out, `value="a"b`) || strings.Contains(out, "<c") {
		t.Fatalf("CSRF 短标签未按隐藏域渲染或未转义：%q", out)
	}
}

// 新建成功片段：共享 created_link 片段经真实模板源渲染，状态句/链接/文案都由 Jet 出。
func TestCreatedLinkShortTagThroughRealLoader(t *testing.T) {
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.Parse("created_link_short_tag_probe",
		`{{createdLink("块「甲」已创建", "/workbench?block=b1", "立即打开编辑", "data-block-created-link")}}`)
	if err != nil {
		t.Fatalf("解析 createdLink 短标签失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_ string, fallback string) string { return fallback })
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, nil); err != nil {
		t.Fatalf("执行 createdLink 短标签失败: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		`<p role="status">块「甲」已创建`,
		`<a data-block-created-link href="/workbench?block=b1">立即打开编辑</a>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("createdLink 产物缺少 %q：\n%s", want, out)
		}
	}
}

func TestNativeListSlotsAndPaginationRender(t *testing.T) {
	set := newAdminTestSet()
	tpl, err := set.Parse("admin/native-list-probe.html", `
<section x-list-filter><form method="get" id="filter"></form></section>
<section x-list-card :title=".Title">
 <template x-slot="actions"><button id="action">{{.Title}}</button></template>
 <template x-slot="toolbar"><button id="tool"></button></template>
 <table x-table class="data-table">
  <template x-slot="head"><th id="heading">{{.Title}}</th></template>
  <tr><td id="row">正文</td></tr>
 </table>
 <nav x-pagination :page=".Pagination" :path='.Path' page-param="itemPage" limit-param=""></nav>
 <template x-slot="footer"><button id="end"></button></template>
</section>
<section x-list-card><div x-empty><p id="empty">{{.Title}}</p></div></section>
<dialog x-modal id="example" title="确认">
 <template x-slot="header"><span id="header"></span></template>
 <p id="body"></p>
 <template x-slot="footer"><span id="note"></span></template>
 <template x-slot="foot"><button id="close"></button></template>
</dialog>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, groupDRenderScope().VarMap(), map[string]any{"Title": "<标题>", "Pagination": pagination.NewPage(45, 2, 20), "Path": "/admin/mail?q=a&itemPage=2"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, forbidden := range []string{"x-list-", "x-slot", "<template", "x-empty", "x-pagination", "<标题>", "limit="} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("渲染结果泄漏 %q：\n%s", forbidden, got)
		}
	}
	for _, part := range []string{
		`id="action"`, `id="tool"`, `id="heading"`,
		`id="end"`, `id="note"`, `id="close"`,
		`<nav class="pagination"`, `<div class="empty-state" role="status">`,
	} {
		if strings.Count(got, part) != 1 {
			t.Fatalf("应只输出一次 %q：\n%s", part, got)
		}
	}
	rest := got
	for _, part := range []string{
		`<section class="card filter-card">`, `id="filter"`, `</section>`,
		`<section class="card list-card">`, `class="list-card-actions"`, `id="action">&lt;标题&gt;`,
		`id="tool"`, `class="list-card-tools"`, `</header>`,
		`<thead>`, `id="heading">&lt;标题&gt;`, `</thead>`,
		`<tbody>`, `id="row"`, `</table>`,
		`<nav class="pagination"`, `q=a&amp;itemPage=3"`, `</nav>`,
		`<footer`, `id="end"`, `</footer>`,
		`</section>`, `<section class="card list-card">`, `class="empty-state"`,
		`id="empty">&lt;标题&gt;`, `</section>`, `data-slot="dialog-header"`,
		`id="header"`, `data-slot="dialog-body"`, `id="body"`,
		`data-slot="dialog-footer"`, `id="note"`, `id="close"`,
		`</footer>`,
	} {
		var found bool
		_, rest, found = strings.Cut(rest, part)
		if !found {
			t.Fatalf("列表或弹窗插槽位置错误，未依次找到 %q：\n%s", part, got)
		}
	}
}

func TestNativeTableEmptyRowsRender(t *testing.T) {
	set := newAdminTestSet()
	for _, row := range []string{
		`<tr x-empty-row :title=".Title"></tr>`,
		`<tr><td x-empty-cell><strong>{{.Title}}</strong></td></tr>`,
	} {
		tpl, err := set.Parse("admin/empty-row-probe.html", `
<table x-table :selectable=".Selectable" :actions=".Actions">
    <template x-slot="head">
        <th colspan="2">名称与状态</th>
        <th x-if=".Extra">分类</th>
        {{range _, name := .Fields}}<th>{{name}}</th>{{end}}
    </template>`+row+`</table>`)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			selectable, actions, extra bool
			fields                     []string
			cols                       string
		}{
			{false, false, false, nil, "2"},
			{true, false, true, nil, "4"},
			{false, true, false, []string{"<th>", "日期"}, "5"},
			{true, true, true, []string{"金额"}, "6"},
		} {
			var out strings.Builder
			if err := tpl.Execute(&out, groupDRenderScope().VarMap(), map[string]any{
				"Selectable": tc.selectable, "Actions": tc.actions, "Extra": tc.extra, "Fields": tc.fields, "Title": "<空>",
			}); err != nil {
				t.Fatal(err)
			}
			_, rest, ok := strings.Cut(out.String(), "<tbody>")
			body, _, closed := strings.Cut(rest, "</tbody>")
			if !ok || !closed || strings.Count(body, "<tr") != 1 || strings.Count(body, "</tr>") != 1 || strings.Count(body, "<td") != 1 || strings.Count(body, "</td>") != 1 ||
				!strings.Contains(body, `<tr><td colspan="`+tc.cols+`"`) || !strings.Contains(body, "</td></tr>") || !strings.Contains(body, "&lt;空&gt;") ||
				strings.Contains(body, "x-empty") || strings.Contains(body, "<strong>") != strings.Contains(row, "x-empty-cell") {
				t.Fatalf("%s 期望 %s 列，空态结构错误：%s", row, tc.cols, out.String())
			}
		}
	}
}

// 同一模板并发渲染四种授权组合。表级权限决定列，行级资格仅决定格内控件。
func TestNativeTableColumnPermissions(t *testing.T) {
	tpl, err := newAdminTestSet().Parse("admin/table-permissions.html", `
<form id="bulk"></form>
<table x-table :selectable="canSelect()" :actions="canAct()" t:actions-label="mlCampsColActs|操作">
    <template x-slot="head"><th>名称</th></template>
    <tr>
        <td x-row-check-for value="first" form="bulk"></td>
        <td>普通</td>
        <td x-row-actions><button>{{actionBody()}}</button></td>
    </tr>
    <tr>
        <td x-row-check value="second" :selectable="false"></td>
        <td>内置</td>
        <td x-row-actions><button x-if="false">不可用</button></td>
    </tr>
</table>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		selectable, actions       bool
		width, nameIndex, buttons int
	}{
		{false, false, 1, 0, 0},
		{true, false, 2, 1, 0},
		{false, true, 2, 0, 1},
		{true, true, 3, 1, 1},
	} {
		t.Run(fmt.Sprintf("多选%t_操作%t", tc.selectable, tc.actions), func(t *testing.T) {
			t.Parallel()
			var selects, actions, labels, calls int
			vars := groupDRenderScope().VarMap()
			vars.Set("canSelect", func() bool { selects++; return tc.selectable })
			vars.Set("canAct", func() bool { actions++; return tc.actions })
			vars.Set("actionBody", func() string { calls++; return "<编辑>" })
			vars.Set("t", func(key, fallback string) string {
				if key == "mlCampsColActs" {
					labels++
					return `<可选 "操作">`
				}
				return fallback
			})
			var out strings.Builder
			if err := tpl.Execute(&out, vars, nil); err != nil {
				t.Fatal(err)
			}
			if selects != 1 || actions != 1 || labels != tc.buttons || calls != tc.buttons {
				t.Fatalf("表级条件各执行一次，操作标题和内容按授权执行，实际 %d/%d/%d/%d：%s", selects, actions, labels, calls, out.String())
			}
			doc, err := html.Parse(strings.NewReader(out.String()))
			if err != nil {
				t.Fatal(err)
			}
			rows := peAll(doc, func(n *html.Node) bool { return peEl(n, "tr") })
			if len(rows) != 3 {
				t.Fatalf("表头和数据行数量错误：%s", out.String())
			}
			for i, r := range rows {
				cells := peKids(r)
				if len(cells) != tc.width || strings.TrimSpace(peText(cells[tc.nameIndex])) != []string{"名称", "普通", "内置"}[i] {
					t.Fatalf("第 %d 行列错位：%s", i, out.String())
				}
				if tc.selectable && !peClass(cells[0], "col-check") || tc.actions && !peClass(cells[tc.width-1], "col-actions") {
					t.Fatalf("可选列未对齐：%s", out.String())
				}
				if i > 0 && tc.actions && peAttr(cells[tc.width-1], "data-label") != `<可选 "操作">` {
					t.Fatalf("操作格标签未复用转义后的表头：%s", out.String())
				}
			}
			all := peAll(doc, func(n *html.Node) bool { return peHasAttr(n, "data-check-all") })
			items := peAll(doc, func(n *html.Node) bool { return peHasAttr(n, "data-check-item") })
			if len(all) != tc.nameIndex || len(items) != tc.nameIndex || tc.selectable &&
				(peAttr(items[0], "name") != "ids" || peAttr(items[0], "form") != "bulk" || peAttr(items[0], "value") != "first") {
				t.Fatalf("全选或外部表单关联错误：%s", out.String())
			}
			buttons := peAll(doc, func(n *html.Node) bool { return peEl(n, "button") })
			if len(buttons) != tc.buttons || tc.actions && (peText(buttons[0]) != "<编辑>" || strings.TrimSpace(peText(peKids(rows[0])[tc.width-1])) != `<可选 "操作">`) {
				t.Fatalf("操作列标题、正文或行级可用性错误：%s", out.String())
			}
		})
	}
}

func TestNativeTableNestedScopes(t *testing.T) {
	tpl, err := newAdminTestSet().Parse("admin/table-nested.html", `
<table x-table actions selectable>
    <template x-slot="head"><th>外层</th></template>
    <tr>
        <td x-row-check value="outer"></td>
        <td>
            <table x-table>
                <template x-slot="head"><th>甲</th><th>乙</th></template>
                <tr x-empty-row title="内层空"></tr>
            </table>
            <table>
                <tr><td x-row-check value="plain"></td><td>普通表格</td></tr>
                <tr x-empty-row :cols="4" title="独立空态"></tr>
            </table>
        </td>
        <td x-row-actions><button>外层按钮</button></td>
    </tr>
    <tr><td x-empty-cell>外层提示</td></tr>
</table>
<table x-table>
    <template x-slot="head"><th>相邻表</th></template>
    <tr x-empty-row title="相邻表空"></tr>
</table>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, groupDRenderScope().VarMap(), nil); err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(strings.NewReader(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	widths := peAll(doc, func(n *html.Node) bool { return peEl(n, "td") && peHasAttr(n, "colspan") })
	if len(widths) != 4 || peAttr(widths[0], "colspan") != "2" || peAttr(widths[1], "colspan") != "4" ||
		peAttr(widths[2], "colspan") != "3" || peAttr(widths[3], "colspan") != "1" ||
		strings.Count(out.String(), "外层按钮") != 1 || strings.Count(out.String(), "data-check-all") != 1 || strings.Count(out.String(), "data-check-item") != 1 {
		t.Fatalf("嵌套或相邻表格污染了布局：%s", out.String())
	}
}
