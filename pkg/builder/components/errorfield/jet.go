package errorfield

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
	Error       string
	ShowError   bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	t := strings.TrimSpace(p.InputType)
	switch t {
	case "email", "password", "tel", "url", "text":
	default:
		t = "text"
	}
	return View{
		Label: strings.TrimSpace(p.Label), Placeholder: strings.TrimSpace(p.Placeholder),
		Name: strings.TrimSpace(p.Name), InputType: t,
		Error: strings.TrimSpace(p.Error), ShowError: p.ShowError,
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
	return &core.NodeView{Type: Type, Template: "errorfield", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
