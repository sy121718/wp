package userforms

import (
	"fmt"
	"go_wp/pkg/builder/core"
	"strings"
)

type View struct {
	Mode                   string
	Title                  string
	Description            string
	AutoTitle              bool
	ShowTitle              bool
	Next                   string
	AuthenticatedAction    core.ResolvedAction
	HasAuthenticatedAction bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }
func BuildView(p *Props, _, _ string) View {
	title := effectiveTitle(p)
	return View{Mode: effectiveMode(p), Title: title, Description: p.Description, AutoTitle: title == "", ShowTitle: p.ShowTitle, Next: p.Next}
}

// DeclareFeatures 登记账号表单实际输出的交互特征，供发布时按需装配资产。
func (v View) DeclareFeatures() (attrs, classes []string) {
	attrs = []string{
		"data-component-instance", "data-component-part", "data-user-form", "data-site-read", "data-site-view", "data-read-target", "data-read-src", "data-read-swap",
		"data-user-flow", "data-user-result", "data-write", "data-write-session", "data-write-status",
		"data-write-target", "data-write-swap", "data-write-result",
	}
	if v.HasAuthenticatedAction {
		attrs = append(attrs, "data-component-action")
	}
	return attrs, []string{"form-input", "form-select", "form-textarea", "btn", "btn-primary", "btn-ghost", "checkbox"}
}

func (v *View) ResolveActions(node *core.Node, ctx *core.RenderContext) error {
	if _, ok := node.Actions["authenticated"]; !ok {
		return nil
	}
	action, err := ctx.ResolveAction(node, "authenticated")
	if err != nil {
		return err
	}
	v.AuthenticatedAction, v.HasAuthenticatedAction = action, true
	return nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p, ctx.ProjectID, ctx.Lang)
	if err := view.ResolveActions(node, ctx); err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}

	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "user_forms_widget",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
