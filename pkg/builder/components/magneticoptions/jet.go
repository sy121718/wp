package magneticoptions

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type ItemView struct {
	Label   string
	Value   string
	IconSVG string
	HasIcon bool
	Index   int
	Active  bool
}

type View struct {
	Items []ItemView
	Name  string
	Tilt  bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性（data-magnetic-options 总在模板输出；
// 倾靠开关 data-magnetic-tilt 只在开启时出现，故不单独登记）。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-magnetic-options"}, nil
}

func BuildView(p *Props) View {
	ai := activeIndex(p)
	items := make([]ItemView, 0, len(p.Items))
	for i, it := range p.Items {
		icon := strings.TrimSpace(it.Icon)
		svg, ok := core.IconSVG(icon)
		val := strings.TrimSpace(it.Value)
		if val == "" {
			val = strings.TrimSpace(it.Label)
		}
		items = append(items, ItemView{
			Label: strings.TrimSpace(it.Label), Value: val,
			IconSVG: svg, HasIcon: ok, Index: i, Active: i == ai,
		})
	}
	return View{Items: items, Name: strings.TrimSpace(p.Name), Tilt: p.Tilt}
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
	return &core.NodeView{Type: Type, Template: "magneticoptions", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
