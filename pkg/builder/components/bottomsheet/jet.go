package bottomsheet

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Trigger string
	Title   string
	Content string
	HasTitle bool
	CloseText string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	trigger := strings.TrimSpace(p.Trigger)
	if trigger == "" {
		trigger = "打开面板"
	}
	title := strings.TrimSpace(p.Title)
	return View{
		Trigger: trigger, Title: title, HasTitle: title != "",
		Content: strings.TrimSpace(p.Content), CloseText: "关闭",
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
	return &core.NodeView{Type: Type, Template: "bottomsheet", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
