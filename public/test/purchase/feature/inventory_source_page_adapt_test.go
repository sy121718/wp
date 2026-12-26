package feature

import (
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	purchaseenums "go_wp/internal/module/purchase/enums"
	"golang.org/x/net/html"
)

func TestSourcePageMultiDeviceContract(t *testing.T) {
	engine, f := newSourcePageEngine(t)
	if engine == nil {
		return
	}
	source := mustCreateSource(t, f, "MD_SRC", "多端适配货源", purchaseenums.SourceTypeInternal, nil, floatPtr(3.5))

	rec := httptestGet(engine, "/admin/inventory/sources?project="+f.projectID)
	if rec.Code != http.StatusOK {
		t.Fatalf("货源页应 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="stack source-page"`) {
		t.Fatalf("页面缺少多端适配的根类 source-page")
	}

	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	attr := func(n *html.Node, key string) string {
		for _, a := range n.Attr {
			if a.Key == key {
				return a.Val
			}
		}
		return ""
	}
	tables := 0
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "table" || !slices.Contains(strings.Fields(attr(n, "class")), "is-stacked") {
			continue
		}
		tables++
		if !slices.Contains(strings.Fields(attr(n.Parent, "class")), "table-wrap") || attr(n.Parent, "tabindex") != "0" {
			t.Fatal("货源表格应包在可聚焦的滚动容器里（table-wrap + tabindex=0）")
		}
	}
	if tables == 0 {
		t.Fatal("页面缺少货源表格")
	}

	tplRaw, terr := os.ReadFile(purchaseAdminTemplatePath("sources.html"))
	if terr != nil {
		t.Fatalf("读货源页模板失败: %v", terr)
	}
	if strings.Contains(string(tplRaw), "<script") {
		t.Fatalf("货源页模板不应引入自定义 JS（交互由原生表单完成）")
	}
	// 新建 / 编辑走右侧抽屉片段（路由仍是页面级的 /new 与 /edit），列表保留行内删除与批量删除。
	for _, want := range []string{
		`/admin/inventory/sources/new?`,
		`/admin/inventory/sources/edit?`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少入口 %s", want)
		}
	}
	foundDelete := false
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode || node.Data != "form" || attr(node, "id") != "src-del-"+source.ID {
			continue
		}
		u, err := url.ParseRequestURI(attr(node, "action"))
		if err != nil || u.IsAbs() || u.Path != "/admin/inventory/sources/delete" || u.Query().Get("project") != f.projectID || attr(node, "method") != "post" || attr(node, "data-write-target") != "result" {
			t.Fatalf("货源删除表单的提交地址、工程或结果区域错误 %v", node.Attr)
		}
		foundDelete = true
	}
	if !foundDelete {
		t.Fatal("货源页未渲染当前货源的删除表单")
	}
	// 抽屉化是任务书 1.1 的要求：列表页按钮以 data-drawer-open + data-drawer-src 拉片段，
	// 页面本身不再有左侧常驻表单。
	for _, want := range []string{
		`data-drawer-open`,
		`data-drawer-src="`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("货源列表缺少抽屉入口标记 %s", want)
		}
	}
	if strings.Contains(body, "taxonomy-split") {
		t.Fatalf("货源列表不该再有左侧常驻表单")
	}

	for _, want := range []string{"<input", "<select", "<button"} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少原生控件 %s", want)
		}
	}
	for _, path := range []string{
		"/admin/inventory/sources/new?project=" + f.projectID,
		"/admin/inventory/sources/edit?project=" + f.projectID + "&id=" + source.ID,
	} {
		drawer := httptestGet(engine, path)
		if drawer.Code != http.StatusOK {
			t.Fatalf("货源抽屉应 200，实际 %d", drawer.Code)
		}
		form, err := html.Parse(drawer.Body)
		if err != nil {
			t.Fatal(err)
		}
		configFields := 0
		for n := range form.Descendants() {
			if n.Type == html.ElementNode && n.Data == "textarea" && attr(n, "name") == "config" {
				configFields++
			}
		}
		if configFields != 1 {
			t.Fatalf("货源抽屉应有一个原生 config 文本域，实际 %d", configFields)
		}
	}

	raw, err := os.ReadFile(templateRoot() + "/static/css/purchase.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)
	if !strings.Contains(css, "max-width: 720px") || !strings.Contains(css, ".source-stats") {
		t.Fatal("采购页面缺少响应式样式")
	}
	if !strings.Contains(string(tplRaw), "is-fixed is-stacked") {
		t.Fatal("表格未启用公共堆叠样式")
	}
	if !strings.Contains(css, "width: min(100%, 220px)") {
		t.Fatalf("输入宽度应按 min(100%%, <设计宽度>) 收口，不能写死像素")
	}
}
