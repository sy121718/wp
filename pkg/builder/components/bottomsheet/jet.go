package bottomsheet

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Trigger    string
	HasTrigger bool
	ModalID    string
	Title      string
	Content    string
	HasTitle   bool
	CloseText  string
	Overlay    bool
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
	closeText := strings.TrimSpace(p.CloseText)
	if closeText == "" {
		closeText = "关闭"
	}
	title := strings.TrimSpace(p.Title)
	return View{
		Trigger:    trigger,
		HasTrigger: !p.HideTrigger,
		ModalID:    strings.TrimSpace(p.ModalID),
		Title:      title,
		HasTitle:   title != "",
		Content:    strings.TrimSpace(p.Content),
		CloseText:  closeText,
		Overlay:    p.Overlay,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	children, err := ctx.BuildChildren(node.Children)
	if err != nil {
		return nil, err
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	if !ctx.PrimaryCopy() && view.ModalID != "" {
		view.ModalID = ctx.DOMID(view.ModalID)
	}
	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type: Type, Template: "bottomsheet", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, Children: children, V: view,
	}, nil
}
