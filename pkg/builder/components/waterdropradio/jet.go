package waterdropradio

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type OptionView struct {
	Label  string
	Value  string
	Index  int
	Active bool
	Name   string
}

type View struct {
	Options     []OptionView
	ActiveIndex int
}

// DeclareFeatures 把增强脚本要读的属性登记进编译期特征表。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-waterdrop"}, nil
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	ai := activeIndexOf(p)
	name := strings.TrimSpace(p.Name)
	opts := make([]OptionView, 0, len(p.Options))
	for i, op := range p.Options {
		label := strings.TrimSpace(op.Label)
		val := strings.TrimSpace(op.Value)
		if val == "" {
			val = label
		}
		opts = append(opts, OptionView{Label: label, Value: val, Index: i, Active: i == ai, Name: name})
	}
	return View{Options: opts, ActiveIndex: ai}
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
	return &core.NodeView{Type: Type, Template: "waterdropradio", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
