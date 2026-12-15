package builder

import (
	"fmt"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// CompileNodeFragment 只编译一个目标节点子树，返回该节点 HTML 片段与它贡献的增量 CSS。
// 画布局部刷新借此只替换单个节点，不再整页重编译。
func CompileNodeFragment(nodeJSON []byte, opts ...CompileOption) (html, css string, err error) {
	var node core.Node
	if err = json.Unmarshal(nodeJSON, &node); err != nil {
		return "", "", fmt.Errorf("节点片段解析失败: %w", err)
	}
	if node.ID == "" {
		return "", "", fmt.Errorf("节点片段缺少节点 id")
	}
	page := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull, MainLandmark: false}},
		Root:     []*core.Node{&node},
	}
	all := append(append([]CompileOption(nil), opts...), WithNodeStyles())
	compiled, err := Compile(page, all...)
	if err != nil {
		return "", "", err
	}
	return compiled.HTML, compiled.NodeStyles[node.ID], nil
}
