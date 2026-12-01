package bottomsheet

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Trigger   string
	Title     string
	Content   string
	HasTitle  bool
	CloseText string
	Overlay   bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 把增强脚本要读的属性登记进编译期特征表。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-bottom-sheet"}, nil
}

func BuildView(p *Props) View {
	trigger := strings.TrimSpace(p.Trigger)
	if trigger == "" {
		trigger = "打开面板"
	}
	title := strings.TrimSpace(p.Title)
	return View{
		Trigger: trigger, Title: title, HasTitle: title != "",
		Content: strings.TrimSpace(p.Content), CloseText: "关闭", Overlay: p.Overlay,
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
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "bottomsheet", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
