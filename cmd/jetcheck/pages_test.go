package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
)

// writeFixtureModule 造一个最小 Go 模块 + 模板目录。
//
// 不依赖真实模板与真实 DTO：夹具里的渲染入口签名与真实入口同形（data 是 any），
// 判定逻辑只关心「第几个实参是模板名、第几个是 data」，与具体业务无关。
func writeFixtureModule(t *testing.T, templates map[string]string) (dir string, roots []string) {
	t.Helper()
	dir = t.TempDir()
	tplDir := filepath.Join(dir, "templates")
	files := map[string]string{
		"go.mod": "module fixture\n\ngo 1.27.0\n",
		"render/render.go": "package render\n\n" +
			"// RenderPage 与 go_wp/pkg/view.RenderPage 同形：第三个参数是 any。\n" +
			"func RenderPage(c any, tpl string, data any) {}\n",
		"page/data.go": "package page\n\n" +
			"type OrdersData struct {\n" +
			"\tBasePath string `view:\"basePath\"`\n" +
			"\tOrders   []string\n" +
			"}\n",
		"page/handler.go": "package page\n\nimport \"fixture/render\"\n\n" +
			"// 模板名是包级常量、data 是局部结构体：与真实控制器同形。\n" +
			"const ordersTemplate = \"orders.html\"\n\n" +
			"func Handle(c any) {\n" +
			"\tvar data OrdersData\n" +
			"\trender.RenderPage(c, ordersTemplate, data)\n" +
			"}\n",
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	for name, content := range templates {
		path := filepath.Join(tplDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir, []string{tplDir}
}

// fixtureOptions 组装夹具的检查配置（只认夹具自己的渲染入口）。
func fixtureOptions(dir string, roots []string) pageCheckOptions {
	return pageCheckOptions{
		Dir:      dir,
		Patterns: []string{"./..."},
		Renders:  map[string]renderShape{"fixture/render.RenderPage": {TplArg: 1, DataArg: 2}},
		Roots:    roots,
	}
}

// TestCheckPageFieldsAcceptsExistingField 覆盖「DTO 字段存在 → 通过」方向。
func TestCheckPageFieldsAcceptsExistingField(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"orders.html": "<p>{{ .BasePath }}</p>{{ .Orders }}",
	})
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("不应有告警，实际：%v", report.Warnings)
	}
	if report.MappedTemplates != 1 || report.CheckedFields != 2 {
		t.Fatalf("映射/校验计数不符：映射 %d，校验 %d", report.MappedTemplates, report.CheckedFields)
	}
}

// TestCheckPageFieldsFlagsMissingField 覆盖「字段不存在 → 报出模板路径与字段名」方向。
func TestCheckPageFieldsFlagsMissingField(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"orders.html": "<p>{{ .BasePath }}</p>\n<p>{{ .MissingField }}</p>",
	})
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 1 {
		t.Fatalf("应报 1 条告警，实际 %d：%v", len(report.Warnings), report.Warnings)
	}
	warning := report.Warnings[0]
	for _, want := range []string{"orders.html:2", "MissingField", "page.OrdersData", "BasePath"} {
		if !strings.Contains(warning, want) {
			t.Fatalf("告警缺少 %q：%s", want, warning)
		}
	}
}

// TestCheckPageFieldsHonoursViewTag 覆盖 view tag 改名：模板键是 basePath，
// 字段名是 BasePath，两者必须都能命中（MapOf 用 tag 覆盖键名）。
func TestCheckPageFieldsHonoursViewTag(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"orders.html": "{{ .basePath }}",
	})
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("view tag 键不应报错：%v", report.Warnings)
	}
}

// TestCheckPageFieldsSkipsRangeBody 覆盖 range 块内引用：本轮不做元素类型推断，
// 块内的 .Nope 必须计为未校验而不是告警。
func TestCheckPageFieldsSkipsRangeBody(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"orders.html": "{{ range .Orders }}{{ .Nope }}{{ end }}",
	})
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("range 块内不应告警：%v", report.Warnings)
	}
	if report.SkippedFields != 1 {
		t.Fatalf("range 块内引用应计 1 处未校验，实际 %d", report.SkippedFields)
	}
	if report.CheckedFields != 1 {
		t.Fatalf("range 的表达式应计 1 处校验，实际 %d", report.CheckedFields)
	}
}

// TestCheckPageFieldsWalksBlockBody 覆盖 extends + block 结构：
// 页面体在 BlockNode 里而不是 Root 的直接子节点，不下探等于整页没查。
func TestCheckPageFieldsWalksBlockBody(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"layout.html": "<html>{{ yield body() }}</html>",
		"orders.html": "{{ extends \"layout.html\" }}\n{{ block body() }}\n{{ .MissingInBlock }}\n{{ end }}",
	})
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "MissingInBlock") {
		t.Fatalf("block 体内的缺失字段应被报出，实际：%v", report.Warnings)
	}
}

// TestCollectRootFieldsOnParsedTemplate 直接对引擎 AST 断言层级语义：
// if 不改变 dot、range 块体改变 dot。
func TestCollectRootFieldsOnParsedTemplate(t *testing.T) {
	set := jet.NewSet(jet.NewOSFileSystemLoader(t.TempDir()), jet.WithSafeWriter(nil), jet.InDevelopmentMode())
	tpl, err := set.Parse("t.html", "{{if .Flag}}{{.Inner}}{{end}}{{range .Items}}{{.Title}}{{end}}")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	refs, skipped := collectRootFields(tpl.Root)
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		names = append(names, strings.Join(ref.Ident, "."))
	}
	if strings.Join(names, ",") != "Flag,Inner,Items" {
		t.Fatalf("顶层引用不符：%v", names)
	}
	if skipped != 1 {
		t.Fatalf("range 块内应计 1 处未校验，实际 %d", skipped)
	}
}
