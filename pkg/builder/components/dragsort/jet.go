package dragsort

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ItemView struct {
	Label string
	Value string
	Index int
	// ShowHandle 在每项上重复一份：Jet 不支持在 range 内取父作用域。
	ShowHandle bool
}

type View struct {
	Items      []ItemView
	Name       string
	ShowHandle bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-dragsort"}, nil
}

func BuildView(p *Props) View {
	items := make([]ItemView, 0, len(p.Items))
	for i, it := range p.Items {
		val := strings.TrimSpace(it.Value)
		if val == "" {
			val = strings.TrimSpace(it.Label)
		}
		items = append(items, ItemView{Label: strings.TrimSpace(it.Label), Value: val, Index: i, ShowHandle: p.ShowHandle})
	}
	return View{Items: items, Name: strings.TrimSpace(p.Name), ShowHandle: p.ShowHandle}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "dragsort", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
