package numberstepper

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Value string
	Min   string
	Max   string
	Step  string
	Name  string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	return View{
		Value: strconv.Itoa(p.Value),
		Min:   strconv.Itoa(p.Min),
		Max:   strconv.Itoa(p.Max),
		Step:  strconv.Itoa(stepOf(p)),
		Name:  strings.TrimSpace(p.Name),
	}
}

// DeclareFeatures 登记增强脚本读取的属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-number-stepper", "data-value", "data-min", "data-max", "data-step"}, nil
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
	return &core.NodeView{Type: Type, Template: "numberstepper", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
