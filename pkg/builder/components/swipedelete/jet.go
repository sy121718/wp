package swipedelete

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ItemView struct {
	Label string
	Value string
	// DeleteText 每行重复一份：Jet 不支持在 range 内取父作用域。
	DeleteText string
}

type View struct {
	Items      []ItemView
	DeleteText string
	Label      string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-swipe-delete"}, nil
}

func BuildView(p *Props) View {
	items := make([]ItemView, 0, len(p.Items))
	for _, it := range p.Items {
		val := strings.TrimSpace(it.Value)
		if val == "" {
			val = strings.TrimSpace(it.Label)
		}
		items = append(items, ItemView{Label: strings.TrimSpace(it.Label), Value: val})
	}
	del := strings.TrimSpace(p.DeleteText)
	if del == "" {
		del = "删除"
	}
	for i := range items {
		items[i].DeleteText = del
	}
	return View{Items: items, DeleteText: del, Label: "可左滑删除的列表"}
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
	return &core.NodeView{Type: Type, Template: "swipedelete", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
