package feature

import (
	"net/http"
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
	mustCreateSource(t, f, "MD_SRC", "多端适配货源", purchaseenums.SourceTypeInternal, nil, floatPtr(3.5))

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
		if n.Type != html.ElementNode || n.Data != "table" || !slices.Contains(strings.Fields(attr(n, "class")), "source-page-table") {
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
		`data-write-target="result" action='/admin/inventory/sources/delete?`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少入口 %s", want)
		}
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

	for _, want := range []string{"<input", "<select", "<textarea", "<button"} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少原生控件 %s", want)
		}
	}

	raw, err := os.ReadFile("../../../../pkg/view/ui/assets/css/theme.css")
	if err != nil {
		t.Fatalf("读样式表失败: %v", err)
	}
	css := string(raw)

	for _, want := range []string{
		".source-page-table",
		".source-stats",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("样式表缺少货源页规则 %s", want)
		}
	}

	idx := strings.Index(css, "手机：交叉表改堆叠块")
	if idx < 0 {
		t.Fatalf("样式表缺少货源页窄屏适配段的说明")
	}
	block := css[idx:]
	if len(block) > 700 {
		block = block[:700]
	}
	if !strings.Contains(block, "max-width: 720px") || !strings.Contains(block, ".source-page-table thead { display: none; }") {
		t.Fatalf("窄屏断点缺少货源页交叉表的堆叠规则：%s", block)
	}

	if !strings.Contains(css, "width: min(100%, 220px)") {
		t.Fatalf("输入宽度应按 min(100%%, <设计宽度>) 收口，不能写死像素")
	}
}
