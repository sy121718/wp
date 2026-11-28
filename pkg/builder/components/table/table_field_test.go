package table

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/builder/core"
	jetpkg "go_wp/pkg/view/jet"
)

// fieldRenderCtx 与 core.NodeView 的取值形状一致：模板读 .Classes 与 .V。
type fieldRenderCtx struct {
	Classes string
	NodeID  string
	V       View
}

// renderTemplateSource 用原生 Jet 渲染一段模板源码（不依赖应用专用全局函数），
// 与真实构建走同一条解析路径；name 是模板名，data 是渲染数据。
func renderTemplateSource(t *testing.T, src, name string, data any) string {
	t.Helper()
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{name + ".jet": {Data: []byte(src)}})
	if err != nil {
		t.Fatalf("装配组件加载器失败: %v", err)
	}
	tpl, err := jet.NewSet(loader).GetTemplate(name + ".jet")
	if err != nil {
		t.Fatalf("解析 %s 模板失败: %v", name, err)
	}
	var buf strings.Builder
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	if err := tpl.Execute(&buf, vars, data); err != nil {
		t.Fatalf("渲染 %s 模板失败: %v", name, err)
	}
	return buf.String()
}

func renderTableTemplate(t *testing.T, p *Props) string {
	t.Helper()
	src, ok := core.OwnedTemplate("table")
	if !ok {
		t.Fatal("table 模板未注册")
	}
	// 编辑器画布走预览编译，只有预览口径才输出 data-wb-field（发布产物不带编辑标记，见 jet.go 的 nodeViewOf）。
	view := BuildView(p)
	view.Editable = true
	return renderTemplateSource(t, src, "table", fieldRenderCtx{Classes: "sky-c-t1", NodeID: "t1", V: view})
}

// TestTableTemplateMarksEditableFields 守画布就地编辑的标记契约。
//
// 用户报告：表格的文字内容只能在左侧面板里改，画布上点不进去。根因不是画布手势，
// 而是表格产物里没有任何「这块文字属于哪个字段」的信息 —— 桥接层只能看到一堆 th/td。
// 判据：标题/表头/单元格各自带上 data-wb-field，值是父窗口可直接落进 node.props 的
// 字段路径（caption / header:i / cell:r:c），且与渲染顺序逐个对齐。
func TestTableTemplateMarksEditableFields(t *testing.T) {
	html := renderTableTemplate(t, &Props{
		Caption: "数据表格",
		Headers: []string{"列一", "列二"},
		Rows:    [][]string{{"A", "B"}, {"C", "D"}},
	})

	want := "<div class=\"sky-c-t1\" role=\"region\" tabindex=\"0\" aria-label=\"数据表格\"><table>" +
		"<caption data-wb-field=\"caption\">数据表格</caption>" +
		"<thead><tr>" +
		"<th scope=\"col\" data-wb-field=\"header:0\">列一</th>" +
		"<th scope=\"col\" data-wb-field=\"header:1\">列二</th>" +
		"</tr></thead><tbody>" +
		"<tr><td data-wb-field=\"cell:0:0\">A</td><td data-wb-field=\"cell:0:1\">B</td></tr>" +
		"<tr><td data-wb-field=\"cell:1:0\">C</td><td data-wb-field=\"cell:1:1\">D</td></tr>" +
		"</tbody></table></div>"
	// 模板文件末尾带一个换行（产物里是尾随空白的唯一来源），比较前去掉。
	if got := strings.TrimRight(html, "\n"); got != want {
		t.Fatalf("表格产物与字段标记契约不一致：\n得到: %s\n预期: %s", got, want)
	}
}

// TestTableTemplateFieldPathsAreAligned 逐个格子校验字段路径：只断言「有属性」会漏掉
// 行列下标写错（例如行号列号互换），而那会让画布改错格子。
func TestTableTemplateFieldPathsAreAligned(t *testing.T) {
	rows := [][]string{{"a", "b", "c"}, {"d", "e", "f"}}
	html := renderTableTemplate(t, &Props{Headers: []string{"1", "2", "3"}, Rows: rows})

	cellPaths := regexp.MustCompile("data-wb-field=\"(cell:[0-9]+:[0-9]+)\"").FindAllStringSubmatch(html, -1)
	if len(cellPaths) != len(rows)*len(rows[0]) {
		t.Fatalf("单元格字段标记数量 %d，预期 %d", len(cellPaths), len(rows)*len(rows[0]))
	}
	i := 0
	for ri := range rows {
		for ci := range rows[ri] {
			if got, want := cellPaths[i][1], fmt.Sprintf("cell:%d:%d", ri, ci); got != want {
				t.Fatalf("第 %d 行第 %d 列的字段路径是 %q，预期 %q", ri+1, ci+1, got, want)
			}
			i++
		}
	}
	for ci := 0; ci < 3; ci++ {
		if want := fmt.Sprintf("data-wb-field=\"header:%d\"", ci); !strings.Contains(html, want) {
			t.Fatalf("缺少表头字段标记 %s", want)
		}
	}
}

// TestTableTemplateEmptyCellsStayEditable 空格子必须仍然可点：字段标记挂在 td 上，
// 不依赖文字内容，但一旦挪到内层包裹就会失效。
func TestTableTemplateEmptyCellsStayEditable(t *testing.T) {
	html := renderTableTemplate(t, &Props{Headers: []string{"列一", "列二"}, Rows: [][]string{{"", ""}}})
	if want := "<td data-wb-field=\"cell:0:0\"></td><td data-wb-field=\"cell:0:1\"></td>"; !strings.Contains(html, want) {
		t.Fatalf("空单元格缺少字段标记：%s", html)
	}
}

// TestTableTemplateWithoutCaptionOrHeader 无标题/无表头时不产出空标记：
// 画布上不存在的元素不该留下可点的字段路径。
func TestTableTemplateWithoutCaptionOrHeader(t *testing.T) {
	html := renderTableTemplate(t, &Props{Rows: [][]string{{"只有内容"}}})
	if strings.Contains(html, "data-wb-field=\"caption\"") {
		t.Errorf("没有标题时不该有 caption 标记：%s", html)
	}
	if strings.Contains(html, "header:") {
		t.Errorf("没有表头时不该有表头标记：%s", html)
	}
	if !strings.Contains(html, "data-wb-field=\"cell:0:0\"") {
		t.Errorf("数据行仍要可编辑：%s", html)
	}
}
