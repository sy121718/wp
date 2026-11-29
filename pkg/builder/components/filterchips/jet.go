package filterchips

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ItemView struct {
	Label  string
	Value  string
	Active bool
}

type View struct {
	Items    []ItemView
	Name     string
	Multiple bool
	// Selected 是当前选中项的值，模板按它输出同名隐藏 input（Jet 不支持跨层取父作用域）。
	Selected []string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-filter-chips"}, nil
}

func BuildView(p *Props) View {
	items := make([]ItemView, 0, len(p.Items))
	for _, it := range p.Items {
		val := strings.TrimSpace(it.Value)
		if val == "" {
			val = strings.TrimSpace(it.Label)
		}
		items = append(items, ItemView{Label: strings.TrimSpace(it.Label), Value: val, Active: it.Active})
	}
	var selected []string
	for _, it := range items {
		if it.Active {
			selected = append(selected, it.Value)
		}
	}
	return View{Items: items, Name: strings.TrimSpace(p.Name), Multiple: p.Multiple, Selected: selected}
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
	return &core.NodeView{Type: Type, Template: "filterchips", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
