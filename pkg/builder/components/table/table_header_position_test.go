package table

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 渲染助手：preview 表示编辑器口径（带 data-wb-field），publish 表示访客产物（不带）。
func renderWithEditable(t *testing.T, p *Props, editable bool) string {
	t.Helper()
	view := BuildView(p)
	view.Editable = editable
	src, ok := core.OwnedTemplate("table")
	if !ok {
		t.Fatal("table 模板未注册")
	}
	return renderTemplateSource(t, src, "table", fieldRenderCtx{Classes: "sky-c-t1", NodeID: "t1", V: view})
}

func headerTableProps(position string) *Props {
	return &Props{
		Headers:        []string{"姓名", "分数"},
		Rows:           [][]string{{"阿青", "90"}, {"阿赤", "80"}},
		HeaderPosition: position,
	}
}

// TestTableHeaderPositionModes 守表头位置的四种形态：
// top（默认）列头在上、left 首列成行标题且无 thead、both 两者都有、none 都无。
func TestTableHeaderPositionModes(t *testing.T) {
	cases := []struct {
		name  string
		props *Props
		want  string
	}{
		{
			name:  "top 默认（空值等价 top）",
			props: headerTableProps(""),
			want:  `<div class="sky-c-t1" role="region" tabindex="0" aria-label="表格"><table><thead><tr><th scope="col" data-wb-field="header:0">姓名</th><th scope="col" data-wb-field="header:1">分数</th></tr></thead><tbody><tr><td data-wb-field="cell:0:0">阿青</td><td data-wb-field="cell:0:1">90</td></tr><tr><td data-wb-field="cell:1:0">阿赤</td><td data-wb-field="cell:1:1">80</td></tr></tbody></table></div>`,
		},
		{
			name:  "left 首列成行标题、不输出 thead",
			props: headerTableProps(headerLeft),
			want:  `<div class="sky-c-t1" role="region" tabindex="0" aria-label="表格"><table><tbody><tr><th scope="row" data-wb-field="cell:0:0">阿青</th><td data-wb-field="cell:0:1">90</td></tr><tr><th scope="row" data-wb-field="cell:1:0">阿赤</th><td data-wb-field="cell:1:1">80</td></tr></tbody></table></div>`,
		},
		{
			name:  "both 列头 + 行标题",
			props: headerTableProps(headerBoth),
			want:  `<div class="sky-c-t1" role="region" tabindex="0" aria-label="表格"><table><thead><tr><th scope="col" data-wb-field="header:0">姓名</th><th scope="col" data-wb-field="header:1">分数</th></tr></thead><tbody><tr><th scope="row" data-wb-field="cell:0:0">阿青</th><td data-wb-field="cell:0:1">90</td></tr><tr><th scope="row" data-wb-field="cell:1:0">阿赤</th><td data-wb-field="cell:1:1">80</td></tr></tbody></table></div>`,
		},
		{
			name:  "none 无任何表头",
			props: headerTableProps(headerNone),
			want:  `<div class="sky-c-t1" role="region" tabindex="0" aria-label="表格"><table><tbody><tr><td data-wb-field="cell:0:0">阿青</td><td data-wb-field="cell:0:1">90</td></tr><tr><td data-wb-field="cell:1:0">阿赤</td><td data-wb-field="cell:1:1">80</td></tr></tbody></table></div>`,
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			// 模板文件末尾带换行，逐字比对的只有标记本身。
			if got := strings.TrimRight(renderWithEditable(t, c.props, true), "\n"); got != c.want {
				t.Errorf("HTML 与预期不一致：\n得到: %q\n预期: %q", got, c.want)
			}
		})
	}
}

// TestTableHeaderLeftRowScope 单独守结构语义：行标题必须是 th[scope=row]，
// 否则读屏与样式选择器都分不出「这是标题」还是「普通单元格」。
func TestTableHeaderLeftRowScope(t *testing.T) {
	for _, position := range []string{headerLeft, headerBoth} {
		position := position
		t.Run(position, func(t *testing.T) {
			html := renderWithEditable(t, headerTableProps(position), false)
			if n := strings.Count(html, `<th scope="row"`); n != 2 {
				t.Errorf("行标题数量 %d，预期 2：\n%s", n, html)
			}
			if strings.Contains(html, `<td>阿青`) || strings.Contains(html, `<td>阿赤`) {
				t.Errorf("首列仍在 td 里：\n%s", html)
			}
			if position == headerLeft && strings.Contains(html, "<thead>") {
				t.Errorf("left 模式不该输出 thead：\n%s", html)
			}
			if position == headerBoth && !strings.Contains(html, "<thead>") {
				t.Errorf("both 模式必须保留 thead：\n%s", html)
			}
		})
	}
}

// TestTableHeaderLeftPublishHasNoEditorMarkup 守编辑器标记只在预览产物出现，
// 行标题也一样：访客拿到的 HTML 不该带 data-wb-field。
func TestTableHeaderLeftPublishHasNoEditorMarkup(t *testing.T) {
	for _, position := range []string{"", headerLeft, headerBoth, headerNone} {
		position := position
		t.Run("pos="+position, func(t *testing.T) {
			props := headerTableProps(position)
			if !strings.Contains(renderWithEditable(t, props, true), "data-wb-field") {
				t.Errorf("预览产物缺少编辑标记")
			}
			if published := renderWithEditable(t, props, false); strings.Contains(published, "data-wb-field") {
				t.Errorf("发布产物带了编辑标记：\n%s", published)
			}
		})
	}
}

// TestTableHeaderLeftEmptyRowTitle 空行标题：渲染空 th，不报错也不 panic。
func TestTableHeaderLeftEmptyRowTitle(t *testing.T) {
	props := &Props{
		Headers:        []string{"姓名", "分数"},
		Rows:           [][]string{{"", "90"}},
		HeaderPosition: headerLeft,
	}
	html := renderWithEditable(t, props, true)
	if !strings.Contains(html, `<th scope="row" data-wb-field="cell:0:0"></th>`) {
		t.Errorf("空行标题应渲染成空 th：\n%s", html)
	}
}

// TestTableHeaderLeftCSS 守样式产物：行标题规则只在 left/both 产出，
// 且作者调过 th* 时同一套值也作用到行标题上。
func TestTableHeaderLeftCSS(t *testing.T) {
	render := func(p *Props) string {
		b := core.NewCSSBuckets()
		compileCSS("t1", p, b)
		return b.String()
	}

	plain := render(&Props{Headers: []string{"a"}, Rows: [][]string{{"1"}}})
	if strings.Contains(plain, "th[scope=row]") {
		t.Errorf("未设左侧表头时不该产出 row 标题规则：\n%s", plain)
	}

	left := render(&Props{Headers: []string{"a"}, Rows: [][]string{{"1"}}, HeaderPosition: headerLeft})
	if !strings.Contains(left, `th[scope="row"]`) {
		t.Errorf("left 模式缺少行标题规则：\n%s", left)
	}

	styled := render(&Props{
		Headers: []string{"a"}, Rows: [][]string{{"1"}}, HeaderPosition: headerLeft,
		ThBg: "#111", ThColor: "#fff", ThFontWeight: "700", RowHeight: "40px",
	})
	for _, want := range []string{"background: #111", "color: #fff", "font-weight: 700", "height: 40px"} {
		if !strings.Contains(styled, want) {
			t.Errorf("行标题样式缺少 %q（th* 与 rowHeight 要一起作用到行标题）：\n%s", want, styled)
		}
	}
}

// TestTableHeaderPositionRejectsUnknown 非法取值必须在校验层拦下。
func TestTableHeaderPositionRejectsUnknown(t *testing.T) {
	if err := validateExtra(&Props{Headers: []string{"a"}, Rows: [][]string{{"1"}}, HeaderPosition: "bottom"}, "n1"); err == nil {
		t.Fatal("非法表头位置未报错")
	}
	for _, ok := range []string{"", headerTop, headerLeft, headerBoth, headerNone} {
		if err := validateExtra(&Props{Headers: []string{"a"}, Rows: [][]string{{"1"}}, HeaderPosition: ok}, "n1"); err != nil {
			t.Errorf("合法取值 %q 被判非法: %v", ok, err)
		}
	}
}

func TestTableScrollRegionName(t *testing.T) {
	for _, caption := range []string{"", "交付清单"} {
		p := headerTableProps(headerTop)
		p.Caption = caption
		html := renderWithEditable(t, p, false)
		name := caption
		if name == "" {
			name = "表格"
		}
		if !strings.Contains(html, `role="region" tabindex="0" aria-label="`+name+`"><table>`) {
			t.Fatalf("滚动区缺少键盘入口或名称: %s", html)
		}
	}
}
