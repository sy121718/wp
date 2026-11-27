package builder

import (
	"regexp"
	"strings"
	"testing"
)

// 表格的 data-wb-field 只服务编辑器画布：预览产物带字段标记，静态发布产物不带。
// 除被剥掉的这一个属性外，两种口径的 HTML/CSS 必须逐字相同 —— 发布产物不能因为
// 编辑器需要定位文字而变形。
func TestTableEditorFieldMarkupOnlyInPreview(t *testing.T) {
	page := frontendPage(t, `[{"id":"tbl","type":"core.table","props":{"caption":"课程","headers":["甲","乙"],"rows":[["1","2"],["3","4"]],"striped":true,"bordered":true}}]`)
	set := frontendComponentSet(t)

	compile := func(mode CompileMode) *CompiledPage {
		t.Helper()
		compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(mode))
		if err != nil {
			t.Fatalf("%s 编译失败: %v", mode, err)
		}
		return compiled
	}
	preview := compile(CompileModePreview)
	publish := compile(CompileModePublish)

	for _, want := range []string{`data-wb-field="caption"`, `data-wb-field="header:1"`, `data-wb-field="cell:1:1"`} {
		if !strings.Contains(preview.HTML, want) {
			t.Errorf("预览产物缺少编辑器字段标记 %s：\n%s", want, preview.HTML)
		}
	}
	if strings.Contains(publish.HTML, "data-wb-field") {
		t.Errorf("发布产物不该带编辑器字段标记：\n%s", publish.HTML)
	}

	// 发布产物 = 预览产物剥掉编辑标记，逐字对比守其它字节不被顺带改动。
	if stripped := editorFieldAttr.ReplaceAllString(preview.HTML, ""); stripped != publish.HTML {
		t.Errorf("发布产物与预览产物除编辑标记外不一致：\n--- 预览剥标记 ---\n%s\n--- 发布 ---\n%s", stripped, publish.HTML)
	}
	// 整页 CSS 本身按口径不同（框架层预览样式），这里只比表格自己的规则：
	// 编辑标记是纯 HTML 属性，不能顺带改动 .sky-c-tbl 的样式产物。
	if got, want := selectorRules(preview.CSS, ".sky-c-tbl"), selectorRules(publish.CSS, ".sky-c-tbl"); got != want {
		t.Errorf("表格样式产物随口径变化：\n--- preview ---\n%s\n--- publish ---\n%s", got, want)
	}
}

// selectorRules 抽出含指定选择器的规则行，用于跨口径比对单个组件的样式产物。
func selectorRules(css, selector string) string {
	var b strings.Builder
	for _, line := range strings.Split(css, "\n") {
		if strings.Contains(line, selector) {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return b.String()
}

// 左侧表头（headerPosition=left）同样只在预览产物带编辑标记，且发布产物结构与预览一致。
func TestTableLeftHeaderMarkupOnlyInPreview(t *testing.T) {
	page := frontendPage(t, `[{"id":"tbl","type":"core.table","props":{"headerPosition":"left","headers":["姓名","分数"],"rows":[["阿青","90"]]}}]`)
	set := frontendComponentSet(t)

	compile := func(mode CompileMode) *CompiledPage {
		t.Helper()
		compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(mode))
		if err != nil {
			t.Fatalf("%s 编译失败: %v", mode, err)
		}
		return compiled
	}
	preview := compile(CompileModePreview)
	publish := compile(CompileModePublish)

	if !strings.Contains(preview.HTML, `<th scope="row" data-wb-field="cell:0:0"`) {
		t.Errorf("预览产物的行标题缺少编辑标记：\n%s", preview.HTML)
	}
	if strings.Contains(publish.HTML, "data-wb-field") {
		t.Errorf("发布产物带了编辑标记：\n%s", publish.HTML)
	}
	if !strings.Contains(publish.HTML, `<th scope="row">阿青</th>`) || strings.Contains(publish.HTML, "<thead>") {
		t.Errorf("left 模式的发布产物结构不对（应无 thead、首列为行标题）：\n%s", publish.HTML)
	}
	if stripped := editorFieldAttr.ReplaceAllString(preview.HTML, ""); stripped != publish.HTML {
		t.Errorf("发布产物与预览产物除编辑标记外不一致：\n--- 预览剥标记 ---\n%s\n--- 发布 ---\n%s", stripped, publish.HTML)
	}
}

var editorFieldAttr = regexp.MustCompile(` data-wb-field="[^"]*"`)
