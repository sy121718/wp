package floatlabel

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Label       string
	Placeholder string
	Name        string
	InputType   string
	Required    bool
	// PlaceholderIsSpace 让 :placeholder-shown 生效：占位必须非空才能判断「已填值」。
	PlaceholderIsSpace bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	t := strings.TrimSpace(p.InputType)
	switch t {
	case "email", "password", "tel", "url", "search", "text":
	default:
		t = "text"
	}
	ph := strings.TrimSpace(p.Placeholder)
	return View{
		Label: strings.TrimSpace(p.Label), Placeholder: ph,
		Name: strings.TrimSpace(p.Name), InputType: t, Required: p.Required,
		// 没有占位时给一个空格：否则 :placeholder-shown 永远不成立，标签不会浮起。
		PlaceholderIsSpace: ph == "",
	}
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
	return &core.NodeView{Type: Type, Template: "floatlabel", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
