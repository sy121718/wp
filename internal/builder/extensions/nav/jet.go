package nav

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"html/template"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type ItemView struct {
	Label       string
	URL         string
	Target      string
	HasChildren bool

	Current  bool
	Children []ItemView

	HasPanel bool

	PanelHTML template.HTML

	PanelFull bool
}

type View struct {
	Items          []ItemView
	MobileCollapse bool
	ToggleLabel    string

	Label string

	SubmenuToggleLabel string

	CloseLabel string

	ToggleIcon string

	ChevronIcon string
}

const (
	TextKeyLabel = "siteNavLabel"
)

const textFallbackLabel = "站点导航"

func (v *View) ApplyI18n(text func(key, fallback string) string) {
	if v == nil {
		return
	}
	if text == nil {
		v.Label = textFallbackLabel
		return
	}
	v.Label = text(TextKeyLabel, textFallbackLabel)
}

// BuildView 组织导航展示事实，开关身份由当前模板实例生成。
func BuildView(p *Props) View {

	label := p.ToggleLabel
	if label == "" {
		label = "菜单"
	}
	view := View{
		Items:              itemViews(p.Items),
		MobileCollapse:     p.MobileCollapse && p.Orientation != "vertical",
		ToggleLabel:        label,
		CloseLabel:         "关闭菜单",
		SubmenuToggleLabel: "子菜单",
	}
	if svg, ok := core.IconSVGClass("menu", "sky-nav-burger-icon"); ok {
		view.ToggleIcon = svg
	}
	if svg, ok := core.IconSVGClass("chevron-down", "sky-nav-chevron-icon"); ok {
		view.ChevronIcon = svg
	}
	return view
}

func ValidateItems(items []Item, nodeID string) error { return validateItems(items, nodeID, 0) }

func MarkCurrent(items []Item, currentPath string) {
	cur := normalizePath(currentPath)
	if cur == "" {
		return
	}
	for i := range items {
		if normalizePath(items[i].URL) == cur {
			items[i].Current = true
		}
		MarkCurrent(items[i].Children, currentPath)
	}
}

func normalizePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return "/"
	}
	p = strings.TrimRight(p, "/")
	if p == "" {
		return "/"
	}
	return p
}

func ItemsOf(items []core.NavigationItem) []Item {
	out := make([]Item, 0, len(items))
	for _, it := range items {
		out = append(out, Item{
			Label:        it.Label,
			URL:          it.URL,
			Target:       it.Target,
			Children:     ItemsOf(it.Children),
			PanelBlockID: it.PanelBlockID,
			PanelWidth:   it.PanelWidth,
		})
	}
	return out
}

func itemViews(items []Item) []ItemView {
	out := make([]ItemView, 0, len(items))
	for _, it := range items {
		out = append(out, ItemView{
			Label:       it.Label,
			URL:         it.URL,
			Target:      it.Target,
			HasChildren: len(it.Children) > 0,
			Current:     it.Current,
			Children:    itemViews(it.Children),
			HasPanel:    it.PanelHTML != "",
			PanelHTML:   it.PanelHTML,
			PanelFull:   it.PanelWidth == "full",
		})
	}
	return out
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if !v.MobileCollapse {
		return nil, nil
	}
	return []string{"data-nav-collapse"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if err := resolveNavMenu(node, &p, ctx); err != nil {
		return nil, err
	}

	MarkCurrent(p.Items, ctx.CurrentPath)

	if err := renderNavPanels(p.Items, ctx); err != nil {
		return nil, err
	}

	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "nav",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}

func resolveNavMenu(node *core.Node, p *Props, ctx *core.RenderContext) error {
	navID := strings.TrimSpace(p.Navigation)
	kind := strings.TrimSpace(p.Menu)
	if navID == "" && kind == "" {
		return nil
	}
	if ctx.Navigation == nil || strings.TrimSpace(ctx.ProjectID) == "" {
		return fmt.Errorf("节点 %s: 已绑定导航（位置 %q / 菜单项 %q），但构建期缺少导航解析器或工程 ID（装配未注入）",
			node.ID, kind, navID)
	}

	if navID != "" {
		items, err := ctx.Navigation.ResolveNavigation(ctx.ProjectID, navID)
		if err != nil {
			return fmt.Errorf("节点 %s: 菜单项 %q 解析失败: %w", node.ID, navID, err)
		}

		ctx.UseNavigation(navID)
		p.Items = ItemsOf(items)
		return ValidateItems(p.Items, node.ID)
	}
	items, err := ctx.Navigation.ResolveMenu(ctx.ProjectID, kind)
	if err != nil {
		return fmt.Errorf("节点 %s: 导航位置 %q 解析失败: %w", node.ID, kind, err)
	}

	ctx.UseMenu(kind)
	p.Items = ItemsOf(items)
	return ValidateItems(p.Items, node.ID)
}

func renderNavPanels(items []Item, ctx *core.RenderContext) error {
	// nav.jet 只输出顶级菜单项的面板，不预渲染没有展示出口的子项表单。
	for i := range items {
		blockID := strings.TrimSpace(items[i].PanelBlockID)
		if blockID == "" {
			continue
		}

		ctx.UseBlock(blockID)
		html, err := ctx.RenderPanel(blockID)
		if err != nil {
			return fmt.Errorf("菜单项 %q 的悬浮面板渲染失败: %w", items[i].Label, err)
		}
		items[i].PanelHTML = template.HTML(html)
	}
	return nil
}
