package builder

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
)

// TestNodeStylesCarvePerRootCSS 校验 WithNodeStyles 只收该根节点新增的规则。
//
// 画布用 <style data-node-style="<nodeID>"> 管节点样式：抽多了会让一个节点的改动
// 污染另一个节点，抽少了局部刷新会掉样式。
func TestNodeStylesCarvePerRootCSS(t *testing.T) {
	pages := nodeCacheTestPages(t)
	page := pages[0]

	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("装配组件模板失败: %v", err)
	}

	plain, err := Compile(page, WithComponentSet(set))
	if err != nil {
		t.Fatalf("普通编译失败: %v", err)
	}
	if plain.NodeStyles != nil {
		t.Fatal("未开启 WithNodeStyles 时不应产出 NodeStyles")
	}

	withStyles, err := Compile(page, WithComponentSet(set), WithNodeStyles())
	if err != nil {
		t.Fatalf("节点样式编译失败: %v", err)
	}
	if len(withStyles.NodeStyles) == 0 {
		t.Fatal("应至少为一个根节点产出样式")
	}
	for id, css := range withStyles.NodeStyles {
		if strings.TrimSpace(css) == "" {
			t.Fatalf("节点 %s 产出了空样式，应当直接缺席", id)
		}
	}
	// 抽取只是同一批规则的另一种组织方式：节点样式拼起来必须覆盖整页 CSS 的关键内容。
	var joined strings.Builder
	for _, css := range withStyles.NodeStyles {
		joined.WriteString(css)
	}
	for _, want := range []string{core.NodeClass("h1"), core.NodeClass("t1")} {
		if !strings.Contains(joined.String(), want) {
			t.Fatalf("节点样式缺少 %q:\n%s", want, joined.String())
		}
		if !strings.Contains(withStyles.CSS, want) {
			t.Fatalf("整页 CSS 缺少 %q", want)
		}
	}
	// 预览文档要为每个有样式的节点输出可单独删除的 <style data-node-style>。
	doc, err := RenderDocument(withStyles)
	if err != nil {
		t.Fatalf("渲染预览文档失败: %v", err)
	}
	for id := range withStyles.NodeStyles {
		if !strings.Contains(doc, `data-node-style="`+id+`"`) {
			t.Fatalf("预览文档缺少节点 %s 的样式块", id)
		}
	}
	if strings.Contains(doc, `data-node-style=""`) {
		t.Fatal("节点样式块的 data-node-style 不应为空")
	}

	// 不跨节点串味：h1 的样式块里不能出现 t1 的选择器。
	if css, ok := withStyles.NodeStyles["h1"]; ok && strings.Contains(css, core.NodeClass("t1")) {
		t.Fatalf("h1 的节点样式混入了 t1 的选择器:\n%s", css)
	}
}
