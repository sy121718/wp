package taginput

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type TagView struct {
	Label string
}

type View struct {
	Tags        []TagView
	Placeholder string
	Name        string
	RemoveLabel string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-tag-input"}, nil
}

func BuildView(p *Props) View {
	tags := make([]TagView, 0, len(p.Tags))
	for _, t := range p.Tags {
		tags = append(tags, TagView{Label: strings.TrimSpace(t.Label)})
	}
	ph := strings.TrimSpace(p.Placeholder)
	if ph == "" {
		ph = "输入后回车"
	}
	return View{Tags: tags, Placeholder: ph, Name: strings.TrimSpace(p.Name), RemoveLabel: "移除"}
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
	return &core.NodeView{Type: Type, Template: "taginput", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
