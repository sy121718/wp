package main

import (
	"go/types"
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
			"// View 与 go_wp/pkg/web.Ctx.View 同形：第三个参数是 any。\n" +
			"func View(c any, tpl string, data any) {}\n",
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
			"\trender.View(c, ordersTemplate, data)\n" +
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
		Renders:  map[string]renderShape{"fixture/render.View": {TplArg: 1, DataArg: 2}},
		Roots:    roots,
	}
}

// TestCheckPageFieldsAcceptsExistingField 覆盖「DTO 字段存在 → 通过」方向。
func TestCheckPageFieldsAcceptsExistingField(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"orders.html": "<p>{{ .basePath }}</p>{{ .Orders }}",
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
		"orders.html": "<p>{{ .basePath }}</p>\n<p>{{ .MissingField }}</p>",
	})
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 1 {
		t.Fatalf("应报 1 条告警，实际 %d：%v", len(report.Warnings), report.Warnings)
	}
	warning := report.Warnings[0]
	for _, want := range []string{"orders.html:2", "MissingField", "page.OrdersData", "basePath"} {
		if !strings.Contains(warning, want) {
			t.Fatalf("告警缺少 %q：%s", want, warning)
		}
	}
}

func TestCheckPageFieldsResolvesRelativeImportFromSecondRoot(t *testing.T) {
	dir, roots := writeFixtureModule(t, nil)
	shared := filepath.Join(dir, "editor")
	if err := os.Mkdir(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shared, "orders.html"), []byte(`{{import "rows.html"}}{{.basePath}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	opt := fixtureOptions(dir, append(roots, shared))
	issues, err := reportPageFields(opt)
	if err != nil || len(issues) != 1 || !strings.Contains(issues[0], "rows.html") {
		t.Fatalf("缺失引用应导致字段检查失败：issues=%v err=%v", issues, err)
	}
	if err := os.WriteFile(filepath.Join(shared, "rows.html"), []byte(`{{block rows()}}行{{end}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := checkPageFields(opt)
	if err != nil {
		t.Fatal(err)
	}
	if report.ParseSkipped != 0 || report.CheckedFields != 1 || len(report.Warnings) != 0 {
		t.Fatalf("次级根的相对引用应正常解析并检查页面字段：%+v", report)
	}
}

func TestReportPageFieldsReturnsBlockingIssues(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"orders.html": "{{ .MissingField }}",
	})
	issues, err := reportPageFields(fixtureOptions(dir, roots))
	if err != nil || len(issues) != 1 || !strings.Contains(issues[0], "MissingField") {
		t.Fatalf("字段缺失必须进入阻断清单：issues=%v err=%v", issues, err)
	}
}

func TestReportPageFieldsReturnsLoadFailure(t *testing.T) {
	dir, roots := writeFixtureModule(t, nil)
	opt := fixtureOptions(dir, roots)
	opt.Patterns = []string{"./missing"}
	if _, err := reportPageFields(opt); err == nil {
		t.Fatal("类型加载失败必须向上传递")
	}
}

// TestCheckPageFieldsHonoursViewTag 覆盖 view tag 改名：模板键是 basePath，
// MapOf 用 tag 覆盖原字段名。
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

// TestCheckPageFieldsSkipsRangeBody 覆盖 range 块内引用：元素为标量，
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
		"orders.html": "{{ extends \"layout.html\" }}\n{{ block body(drawer=true) }}\n{{ .MissingInBlock }}\n{{ end }}",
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
	var refs []fieldRef
	walkTemplateNode(tpl.Root, dotState{keys: map[string]types.Type{}}, &refs)
	skipped := 0
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		if ref.keys == nil {
			skipped++
			continue
		}
		names = append(names, strings.Join(ref.Ident, "."))
	}
	if strings.Join(names, ",") != "Flag,Inner,Items" {
		t.Fatalf("顶层引用不符：%v", names)
	}
	if skipped != 1 {
		t.Fatalf("range 块内应计 1 处未校验，实际 %d", skipped)
	}
}

// TestCheckPageFieldsKeepsDotOnVariableRange 锁定引擎语义：`{{range _, v := …}}`
// 带变量时 dot 不变（pkg/view/engine/eval.go 里 `if valVarSlot < 0 { st.context = … }`），
// 块内 `.字段` 仍按外层数据校验，元素只能通过变量访问。
func TestCheckPageFieldsKeepsDotOnVariableRange(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"lines.html": "{{ range _, v := .Lines }}{{ .Map }}{{ v.Name }}{{ end }}",
	})
	addLinesFixture(t, dir)
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	// .Map 只在根 DTO 上（LinesData），元素 Line 上没有：dot 若被换成元素就会误报。
	if len(report.Warnings) != 0 {
		t.Fatalf("带变量的 range 不应改写 dot，实际告警：%v", report.Warnings)
	}
	if report.CheckedFields != 3 {
		t.Fatalf("应校验 3 处（.Lines/.Map/v.Name），实际 %d", report.CheckedFields)
	}
}

// writeExtraFile 往夹具模块里补一个源文件（用来加 range 用的 DTO 与渲染调用点）。
func writeExtraFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// addLinesFixture 加一组「range 元素是结构体」的 DTO 与调用点：
// 覆盖切片元素、映射值域、嵌套 range，以及 `i, v := …` 的循环变量。
func addLinesFixture(t *testing.T, dir string) {
	t.Helper()
	writeExtraFile(t, dir, "page/lines.go", "package page\n\nimport \"fixture/render\"\n\n"+
		"type Line struct {\n\tName string\n}\n\n"+
		"type Group struct {\n\tTitle    string\n\tChildren []Line\n}\n\n"+
		"type LinesData struct {\n\tLines  []Line\n\tGroups []Group\n\tMap    map[string]Line\n\tItems  []any\n\tAny    any\n}\n\n"+
		"const linesTemplate = \"lines.html\"\n\n"+
		"func HandleLines(c any) {\n\tvar data LinesData\n\trender.View(c, linesTemplate, data)\n}\n")
}

// TestCheckPageFieldsChecksRangeElementFields 覆盖 range 元素类型推断成功方向：
// 块内字段按元素类型校验并计入「字段校验」，嵌套 range 递归适用，
// `i, v := …` 的 v 绑定元素类型、映射取值按 value 类型校验。
func TestCheckPageFieldsChecksRangeElementFields(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"lines.html": "{{ range .Lines }}{{ .Name }}{{ end }}" +
			"{{ range .Groups }}{{ .Title }}{{ range .Children }}{{ .Name }}{{ end }}{{ end }}" +
			"{{ range i, v := .Lines }}{{ i }}{{ v.Name }}{{ end }}" +
			"{{ range .Map }}{{ .Name }}{{ end }}",
	})
	addLinesFixture(t, dir)
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("元素字段都存在，不应告警：%v", report.Warnings)
	}
	// 4 个 range 表达式 + 块内 6 处元素字段（.Name/.Title/.Children/.Name/v.Name/.Name）。
	if report.CheckedFields != 10 {
		t.Fatalf("应校验 10 处，实际 %d", report.CheckedFields)
	}
	if report.SkippedFields != 0 {
		t.Fatalf("元素类型可推断时不应有未校验，实际 %d", report.SkippedFields)
	}
}

// TestCheckPageFieldsFlagsMissingElementField 证明块内字段真的在校验：
// 元素类型上没有的字段必须报出，且告警指名元素类型（不是根 DTO）。
func TestCheckPageFieldsFlagsMissingElementField(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"lines.html": "{{ range .Lines }}\n{{ .NoSuchField }}{{ end }}",
	})
	addLinesFixture(t, dir)
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 1 {
		t.Fatalf("应报 1 条告警，实际 %d：%v", len(report.Warnings), report.Warnings)
	}
	for _, want := range []string{"lines.html:2", "NoSuchField", "page.Line", "Name"} {
		if !strings.Contains(report.Warnings[0], want) {
			t.Fatalf("告警缺少 %q：%s", want, report.Warnings[0])
		}
	}
}

// TestCheckPageFieldsDegradesUninferableRangeElement 覆盖推断失败方向：
// 元素是 any（[]any 与 any 集合）时保持原来「整块计未校验」，既不猜也不告警。
func TestCheckPageFieldsDegradesUninferableRangeElement(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"lines.html": "{{ range .Items }}{{ .Nope }}{{ end }}" +
			"{{ range .Any }}{{ .Also }}{{ end }}",
	})
	addLinesFixture(t, dir)
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("推断不出元素类型时不应告警：%v", report.Warnings)
	}
	if report.SkippedFields != 2 {
		t.Fatalf("块内 2 处引用应降级为未校验，实际 %d", report.SkippedFields)
	}
	if report.CheckedFields != 2 {
		t.Fatalf("两个 range 表达式应计 2 处校验，实际 %d", report.CheckedFields)
	}
}

func TestCheckPageFieldsWalksNestedURLExpressions(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"orders.html": `{{ safeURL(sprintf("/%s", (.MissingInCall))) }}
{{ safeURL(.basePath == "" ? .MissingInBranch : .basePath) }}`,
	})
	report, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if len(report.Warnings) != 2 || report.CheckedFields != 4 {
		t.Fatalf("嵌套调用与条件实参必须参与校验：%+v", report)
	}
	for _, field := range []string{"MissingInCall", "MissingInBranch"} {
		if !strings.Contains(strings.Join(report.Warnings, "\n"), field) {
			t.Fatalf("缺少字段告警 %s：%v", field, report.Warnings)
		}
	}
}

func TestRespondChecksBoundTemplateFields(t *testing.T) {
	report, err := checkGroupedRespond(t, `
	r := p.AdminPages
	r.GET("/list", h.Detail).Page().Name("admin.list")
	r.GET("/form", h.Reply).Fragment().Name("admin.form")
	r.GET("/edit", h.Other).Fragment("edit.html")
	`, map[string]string{
		"admin/list.html": "{{.MissingList}}",
		"form.html":       "{* @route GET /admin/form *}\n{{.MissingForm}}",
		"edit.html":       "{{.MissingEdit}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.MappedTemplates != 3 || len(report.Warnings) != 3 {
		t.Fatalf("未识别三种视图绑定的缺失字段 %+v", report)
	}
}

func TestPageFieldProjectionAndUnknownChains(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{"orders.html": `{{.basePath}} {{.BasePath}} {{.Row.BasePath}} {{.Row.basePath}}
{{.Value.Unknown}} {{.CurrentUser.Name}} {{range .Rows}}{{.CurrentUser}}{{end}}`})
	src := "package page\ntype Row struct { BasePath string `view:\"basePath\"` }\ntype OrdersData struct { Row Row; Rows []Row; Value any; BasePath string `view:\"basePath\"` }"
	if err := os.WriteFile(filepath.Join(dir, "page/data.go"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 3 || r.CheckedFields != 6 || r.SkippedFields != 2 {
		t.Fatalf("根按投影、嵌套按原字段、未知链单独统计：%+v", r)
	}
}

func TestJetAliasAndRangeScopes(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{"orders.html": "", "lines.html": `
 {{range i := .Lines}}{{.Name}}{{.Map}}{{end}}
 {{row := .Lines[0]}}{{row.Name}}{{row.BadAlias}}
 {{range _, row := .Any}}{{row.Unknown}}{{end}}
 {{row.BadAfterRange}}{{.MissingBase[0].Unknown}}
 {{if g := .Groups[0]; g.Title}}{{g.BadIf}}{{end}}`})
	addLinesFixture(t, dir)
	r, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatal(err)
	}
	w := strings.Join(r.Warnings, "\n")
	for _, key := range []string{".Map", ".BadAlias", ".BadAfterRange", ".MissingBase", ".BadIf"} {
		if !strings.Contains(w, key) {
			t.Fatalf("缺少 %s: %+v", key, r)
		}
	}
	if len(r.Warnings) != 5 || r.SkippedFields != 2 {
		t.Fatalf("变量遮蔽或下标类型不符：%+v", r)
	}
}

func TestJetStatementExpressions(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{"orders.html": `
 {{block item(x=.BadDefault)}}{{end}}
 {{yield item(x=.BadArg)}}
 {{include "part.html" .BadInclude}}
 {{try}}{{.BadTry}}{{catch err}}{{.BadCatch}}{{end}}`, "part.html": "ok"})
	r, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil || len(r.Warnings) != 5 || r.ParseSkipped != 0 {
		t.Fatalf("语句表达式漏检：%+v %v", r, err)
	}
}

func TestConditionalAliasReassignment(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{"orders.html": "", "lines.html": `
 {{item := .Lines[0]}}
 {{if .Any}}{{item = .Groups[0]}}{{end}}
 {{item.Title}}`})
	addLinesFixture(t, dir)
	r, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil || len(r.Warnings) != 0 || r.SkippedFields != 1 {
		t.Fatalf("分支可能改变变量类型，应按未知处理：%+v %v", r, err)
	}
}
