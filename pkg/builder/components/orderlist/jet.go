package orderlist

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/optional"
)

type View struct {
	ShowOrderTracking, ShowReorder bool
	Lang                           string
	Title                          string
	ShowTitle                      bool
	ProjectID                      string
	ReadURL                        string
	DetailURL                      string
	ReturnableURL                  string
	ReturnsURL                     string
	Notice                         bool
	CartAction                     core.ResolvedAction
	HasCartAction                  bool
	LoginAction                    core.ResolvedAction
	HasLoginAction                 bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }
func BuildView(p *Props, projectID, lang string) View {
	v := View{Lang: lang, ShowOrderTracking: p.ShowOrderTracking, ShowReorder: p.ShowReorder, Title: effectiveTitle(p), ShowTitle: p.ShowTitle, ProjectID: strings.TrimSpace(projectID)}
	if v.ProjectID == "" {
		v.Notice = true
		return v
	}
	q := url.Values{"projectId": {v.ProjectID}, "limit": {strconv.Itoa(effectivePageSize(p))}}
	if strings.TrimSpace(lang) != "" {
		q.Set("lang", lang)
	}
	v.ReadURL = OrdersPath + "?" + q.Encode()
	q.Del("limit")
	v.DetailURL = OrdersPath + "/detail?" + q.Encode()
	v.ReturnableURL = OrdersPath + "/returnable?" + q.Encode()
	v.ReturnsURL = OrdersPath + "/returns?" + q.Encode()
	return v
}
func (v *View) ResolveActions(node *core.Node, ctx *core.RenderContext) error {
	if _, ok := node.Actions["cart"]; v.ShowReorder && ok {
		action, err := ctx.ResolveAction(node, "cart")
		if err != nil {
			return err
		}
		v.CartAction, v.HasCartAction = action, true
	}
	if _, ok := node.Actions["login"]; !ok {
		return nil
	}
	action, err := ctx.ResolveAction(node, "login")
	if err != nil {
		return err
	}
	v.LoginAction = action
	v.HasLoginAction = true
	return nil
}
func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Notice {
		return nil, nil
	}
	attrs = []string{"data-site-orders", "data-site-read", "data-site-view", "data-component-instance", "data-component-part", "data-write", "data-write-target", "data-write-swap", "data-write-result", "data-write-session", "data-write-status"}
	if v.ShowOrderTracking || v.ShowReorder {
		attrs = append(attrs, "data-order-tools", "data-read-target")
	}
	if v.HasLoginAction || v.HasCartAction && v.CartAction.URL == "" {
		attrs = append(attrs, "data-component-action")
	}
	return attrs, []string{"btn", "btn-primary", "btn-ghost", "form-input", "form-select", "form-textarea", "checkbox", "pagination-pages"}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	allowed := optional.Of(ctx)
	p.ShowOrderTracking = p.ShowOrderTracking && allowed.OrderTracking
	p.ShowReorder = p.ShowReorder && allowed.Reorder
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p, ctx.ProjectID, ctx.Lang)
	if err := view.ResolveActions(node, ctx); err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "orders_widget", NodeID: node.ID, Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
