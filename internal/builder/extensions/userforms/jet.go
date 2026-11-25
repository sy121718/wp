package userforms

import (
	"fmt"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"strings"
)

type ModeTitle struct {
	Mode  string
	Title string
}

type PreviewLabel struct{ State, Text string }

type View struct {
	Titles                 []ModeTitle
	Mode                   string
	Title                  string
	Description            string
	AutoTitle              bool
	ShowTitle              bool
	Next                   string
	Labels                 Labels
	ScriptHint             string
	RetryText              string
	TitleKeys              map[string]string
	PreviewLabels          []PreviewLabel
	AuthenticatedAction    core.ResolvedAction
	HasAuthenticatedAction bool
	customTitle            bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }
func BuildView(p *Props, _, _ string) View {
	customTitle := p.Title != "" && p.Title != formSpecs[effectiveMode(p)].title
	v := View{Mode: effectiveMode(p), Title: effectiveTitle(p), Description: p.Description, AutoTitle: !customTitle, ShowTitle: p.ShowTitle, Next: p.Next, customTitle: customTitle, TitleKeys: map[string]string{}}
	v.ApplyI18n(nil)
	return v
}

// DeclareFeatures 登记账号表单实际输出的交互特征，供发布时按需装配资产。
func (v View) DeclareFeatures() (attrs, classes []string) {
	attrs = []string{
		"data-component-instance", "data-component-part", "data-user-form", "data-site-read", "data-site-view",
		"data-user-flow", "data-user-result", "data-write", "data-write-session", "data-write-status",
		"hx-post", "hx-target", "hx-swap", "hx-sync", "hx-disable",
	}
	if v.HasAuthenticatedAction {
		attrs = append(attrs, "data-component-action")
	}
	return attrs, nil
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
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes, customID := core.AdvancedClasses(node, &p, ctx)
	CompileCSS(node.ID, &p, ctx.CSS)
	view := BuildView(&p, ctx.ProjectID, ctx.Lang)
	if err := view.ResolveActions(node, ctx); err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}

	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "user_forms_widget",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		CustomID: customID,
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
