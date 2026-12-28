package mailhttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func readMailTemplate(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "templates", "admin", "mail", name))
	if err != nil {
		t.Fatalf("读模板 %s 失败：%v", name, err)
	}
	return string(raw)
}

// 分群条件不能再退化成裸 JSON 文本域：抽屉里必须是构建器 + 提交载体 + 原始 JSON 兜底。
func TestSegmentDrawerHasConditionBuilder(t *testing.T) {
	src := readMailTemplate(t, "drawers/mail_segment_form.html")
	for _, want := range []string{
		// data-drawer-fragment 由 <form x-drawer>（展开自 drawer_shell）产出，抽屉文件本身不重复写。
		`<form x-drawer`,
		"data-seg-builder",
		"data-seg-tree",
		"data-seg-json",
		`name="condition_json"`,
		"data-seg-submit",
		"data-seg-add-leaf",
		"data-seg-add-group",
		"data-seg-labels",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("抽屉缺 %q", want)
		}
	}
	// 条件字段只有 hidden 载体提交，文本域是 data-seg-json（不进表单，避免提交两份）。
	if strings.Contains(src, `name="condition_json" rows=`) {
		t.Error("文本域不该再直接以 condition_json 提交")
	}
}

// 列表页：新建/编辑都走抽屉，行内表单移出表格（HTML 不允许 form 嵌在 td 里）。
// 同时用真实 Jet 渲染核对新建/编辑 URL、按钮正文、授权与无权结果，以及无嵌套表单。
func TestSegmentListUsesDrawersAndTableOutsideForms(t *testing.T) {
	src := readMailTemplate(t, "mail_segments.html")
	if !strings.Contains(src, `route("admin.mail.segmentsNew")`) ||
		!strings.Contains(src, `route("admin.mail.segmentsForm", "id", sg.ID)`) {
		t.Error("抽屉入口应指到分群新建 / 编辑片段路由")
	}
	if strings.Contains(src, `id="mail-seg-form"`) {
		t.Error("页面内不该再有常驻新建表单")
	}
	_, table, opened := strings.Cut(src, "<table x-table")
	table, _, closed := strings.Cut(table, "</table>")
	_, head, hasHead := strings.Cut(table, `<template x-slot="head">`)
	_, tbody, headClosed := strings.Cut(head, "</template>")
	if !opened || !closed || !hasHead || !headClosed || !strings.Contains(tbody, "<tr") {
		t.Fatal("分群列表应在 table x-table 内用 template x-slot=head 声明表头并保留表格行")
	}
	if strings.Contains(tbody, "<form") {
		t.Error("表单不能出现在表格行区间里：解析器会提前闭合表格")
	}
	if !strings.Contains(src, `form="seg-del-{{sg.ID}}"`) {
		t.Error("删除按钮要用 form=<id> 关联表外的隐藏表单")
	}

	renderSegments := func(canSave, canDelete bool) string {
		t.Helper()
		r := web.New(nil)
		r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
		r.Use(func(c *web.Ctx) { viewjet.AttachScope(c); c.Next() })
		r.GET("/admin/mail/segments", func(c *web.Ctx) {}).Name("admin.mail.segments")
		r.GET("/admin/mail/segments/new", func(c *web.Ctx) {}).Name("admin.mail.segmentsNew")
		r.GET("/admin/mail/segments/form", func(c *web.Ctx) {}).Name("admin.mail.segmentsForm")
		old, strict := viewjet.RoutePort()
		defer viewjet.SetRoutePort(old, strict)
		viewjet.SetRoutePort(r.URL, false)

		r.GET("/__probe__", func(c *web.Ctx) {
			c.HTML(http.StatusOK, "admin/mail/mail_segments.html", map[string]any{
				"lang":          "zh-CN",
				"t":             templates.TranslateFunc("zh-CN"),
				"langs":         templates.LanguageOptions("zh-CN"),
				"lang_redirect": "/admin/mail/segments",
				"req_path":      "/admin/mail/segments",
				"csrf_token":    "tok-seg",
				"canAccess": func(path string, method ...string) bool {
					if path == "/admin/mail/segment/save" || strings.HasPrefix(path, "/admin/mail/segments/new") || strings.HasPrefix(path, "/admin/mail/segments/form") {
						return canSave
					}
					if path == "/admin/mail/segment/delete" {
						return canDelete
					}
					return false
				},
				"resource": func(u, m string) *pageview.Resource {
					if m == "GET" && canSave && (u == "/admin/mail/segments/new" || strings.HasPrefix(u, "/admin/mail/segments/form")) {
						return &pageview.Resource{URL: u, Title: u}
					}
					return nil
				},
				"Items": []map[string]any{
					{"ID": "s1", "Name": "VIP 客户", "MemberCount": 12},
				},
			})
		})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/__probe__", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("渲染 mail_segments.html 失败: status=%d body=%s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	assertNoNestedForms := func(t *testing.T, html string) {
		t.Helper()
		_, body, ok := strings.Cut(html, "<table")
		if ok {
			if tbl, _, closed := strings.Cut(body, "</table>"); closed && strings.Contains(tbl, "<form") {
				t.Errorf("渲染后的表格内部不得出现 <form>:\n%s", tbl)
			}
		}
	}

	btnRe := regexp.MustCompile(`(?s)<button\b([^>]*)>(.*?)</button>`)
	hasDrawerBtn := func(html, wantSrc, wantText string) bool {
		for _, m := range btnRe.FindAllStringSubmatch(html, -1) {
			if strings.Contains(m[1], "data-drawer-open") &&
				strings.Contains(m[1], `data-drawer-src="`+wantSrc+`"`) &&
				strings.Contains(m[2], wantText) {
				return true
			}
		}
		return false
	}

	// 全权限：新建/编辑抽屉 URL 与按钮正文、删除外置表单、CSRF、无表格内嵌表单。
	full := renderSegments(true, true)
	assertNoNestedForms(t, full)
	if !hasDrawerBtn(full, "/admin/mail/segments/new", "新建分群") {
		t.Errorf("全权限渲染缺少新建分群抽屉按钮或 URL 错误")
	}
	if !hasDrawerBtn(full, "/admin/mail/segments/form?id=s1", "编辑") {
		t.Errorf("全权限渲染缺少编辑分群抽屉按钮或 URL 错误")
	}
	if !strings.Contains(full, `form="seg-del-s1"`) || !strings.Contains(full, `id="seg-del-s1"`) ||
		!strings.Contains(full, `data-write-target="#seg-write-result"`) || !strings.Contains(full, `name="csrf_token"`) {
		t.Errorf("全权限渲染缺少完整的外置删除表单关联或 CSRF")
	}
	formRe := regexp.MustCompile(`(?s)<form\b[^>]*id="seg-del-s1"[^>]*>(.*?)</form>`)
	if fm := formRe.FindStringSubmatch(full); fm == nil || strings.Contains(fm[1], "data-write-status") || strings.Contains(fm[1], "data-write-result") {
		t.Errorf("seg-del-s1 不应在表单内注入 result/status 节点抢占外置 #seg-write-result")
	}

	// 仅保存权限：可见新建/编辑抽屉入口，不可见删除按钮或批量删除表单。
	saveOnly := renderSegments(true, false)
	assertNoNestedForms(t, saveOnly)
	if !hasDrawerBtn(saveOnly, "/admin/mail/segments/new", "新建分群") || !hasDrawerBtn(saveOnly, "/admin/mail/segments/form?id=s1", "编辑") {
		t.Error("仅保存权限下应渲染新建与编辑抽屉按钮")
	}
	if strings.Contains(saveOnly, "seg-del-s1") || strings.Contains(saveOnly, "/admin/mail/segments/bulk-delete") {
		t.Error("仅保存权限下不得渲染删除或批量删除入口")
	}

	// 仅删除权限：不可见新建/编辑抽屉入口，可见删除按钮与外置表单。
	delOnly := renderSegments(false, true)
	assertNoNestedForms(t, delOnly)
	if strings.Contains(delOnly, "/admin/mail/segments/new") || strings.Contains(delOnly, "/admin/mail/segments/form") {
		t.Error("仅删除权限下不得渲染新建或编辑抽屉入口")
	}
	if !strings.Contains(delOnly, `form="seg-del-s1"`) || !strings.Contains(delOnly, `id="seg-del-s1"`) {
		t.Error("仅删除权限下应渲染外置删除按钮与表单")
	}

	// 无权只读：新建、编辑、删除及批量入口全部不可见。
	none := renderSegments(false, false)
	assertNoNestedForms(t, none)
	for _, forbidden := range []string{"/admin/mail/segments/new", "/admin/mail/segments/form", "seg-del-s1", "/admin/mail/segments/bulk-delete"} {
		if strings.Contains(none, forbidden) {
			t.Errorf("无权限下不得渲染 %q", forbidden)
		}
	}
}
