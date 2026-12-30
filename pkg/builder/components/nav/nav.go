package nav

import (
	_ "embed"
	"fmt"
	"html/template"
	"strings"
	"unicode/utf8"

	"go_wp/pkg/builder/core"
)

const Type = "core.nav"

//go:embed assets/enhance.js
var navEnhanceJS string

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("nav", navTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initNavMenus", "skyInitThemeToggle"},
		Feats:  []string{"data-nav-collapse", "data-sky-theme-toggle", "data-nav-scrollspy", "data-nav-inline", "data-nav-submenu"},
		Source: navEnhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"items": []any{
				map[string]any{
					"label": "首页",
					"url":   "/",
				},
				map[string]any{
					"label": "产品",
					"url":   "/shop",
					"children": []any{
						map[string]any{
							"label": "一次性",
							"url":   "/shop/disposable",
						},
						map[string]any{
							"label": "换弹",
							"url":   "/shop/pods",
						},
					},
				},
				map[string]any{
					"label": "关于我们",
					"url":   "/about",
				},
			},
			"orientation":    "horizontal",
			"gap":            "24px",
			"color":          "var(--sky-c-text, #3B3C40)",
			"hoverColor":     "var(--sky-c-primary, #D93425)",
			"itemPadding":    "8px 0",
			"mobileCollapse": true,
			"mobileMode":     "floating",
		},
		DisplayName: "导航菜单",
		Hint:        "站点菜单（支持二级）",
	}
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label    string `json:"label,omitempty" l10n:"plain"`
	URL      string `json:"url,omitempty" l10n:"-"`
	Target   string `json:"target,omitempty" l10n:"-"`
	Children []Item `json:"children,omitempty"`

	PanelKey string `json:"panelKey,omitempty" l10n:"-"`

	PanelBlockID string `json:"panelBlockId,omitempty" l10n:"-"`

	PanelWidth string `json:"panelWidth,omitempty" l10n:"-"`

	PanelHTML template.HTML `json:"-" l10n:"-"`

	Current bool `json:"-"`
}

type Props struct {
	Menu string `json:"menu,omitempty" ct:"select,=自定义菜单,header=页眉导航（桌面）,header_mobile=页眉导航（移动端）,footer=页脚导航（桌面）,footer_mobile=页脚导航（移动端）,sec=content,label=导航位置" l10n:"-"`

	Navigation string `json:"navigation,omitempty" ct:"entityref,navigation,label=具体菜单项" l10n:"-"`

	Items  []Item  `json:"items,omitempty"`
	Panels []Panel `json:"panels,omitempty"`

	Orientation string                `json:"orientation,omitempty" ct:"select,horizontal=水平,vertical=垂直,sec=style,label=排列方向" l10n:"-"`
	Gap         core.ResponsiveString `json:"gap,omitempty" ct:"rsize,maxlen=20,sec=style,label=项间距" l10n:"-"`
	Align       core.ResponsiveString `json:"align,omitempty" ct:"rselect,=默认,left=靠左,center=居中,right=靠右,sec=style,label=整体对齐" l10n:"-"`

	Color       string                `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=文字色" l10n:"-"`
	HoverColor  string                `json:"hoverColor,omitempty" ct:"color,maxlen=200,sec=style,label=悬停文字色" l10n:"-"`
	ActiveColor string                `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=当前项颜色" l10n:"-"`
	FontSize    core.ResponsiveString `json:"fontSize,omitempty" ct:"rsize,maxlen=20,sec=style,label=字号" l10n:"-"`
	FontWeight  string                `json:"fontWeight,omitempty" ct:"select,400=常规,500=中等,600=半粗,700=粗体,sec=style,label=字重" l10n:"-"`
	ItemPadding core.ResponsiveString `json:"itemPadding,omitempty" ct:"rsize,maxlen=20,sec=style,label=项内距" l10n:"-"`

	SubmenuBg    string `json:"submenuBg,omitempty" ct:"color,maxlen=200,sec=style,label=子菜单底色" l10n:"-"`
	SubmenuWidth string `json:"submenuWidth,omitempty" ct:"dimension,maxlen=20,sec=style,label=子菜单最小宽度" l10n:"-"`

	MobileCollapse bool   `json:"mobileCollapse,omitempty" ct:"bool,sec=style,label=移动端折叠为汉堡菜单"`
	CollapseAt     string `json:"collapseAt,omitempty" ct:"select,mobile=仅手机 (≤767px),tablet=平板与手机 (≤1024px),default=mobile,sec=style,label=折叠断点,showif=mobileCollapse:true" l10n:"-"`
	MobileMode     string `json:"mobileMode,omitempty" ct:"select,inline=原地内联展开,floating=悬浮下拉菜单,drawer-left=左侧全高抽屉,drawer=右侧全高抽屉,default=floating,sec=style,label=移动端展开形态,showif=mobileCollapse:true" l10n:"-"`
	ToggleLabel    string `json:"toggleLabel,omitempty" ct:"safe,maxlen=20,sec=style,label=折叠按钮文字" l10n:"-"`

	CtaLastItem bool `json:"ctaLastItem,omitempty" ct:"bool,sec=style,label=末项渲染为行动按钮"`

	ShowThemeToggle bool   `json:"showThemeToggle,omitempty" ct:"bool,sec=style,label=显示亮暗主题切换按钮"`
	ScrollSpy       bool   `json:"scrollSpy,omitempty" ct:"bool,sec=style,label=锚点滚动高亮"`
	ActiveStyle     string `json:"activeStyle,omitempty" ct:"select,=仅文字变色,pill=胶囊高亮,default=,sec=style,label=当前项形态" l10n:"-"`
	CtaBg           string `json:"ctaBg,omitempty" ct:"color,maxlen=200,sec=style,label=末项按钮底色,showif=ctaLastItem:true" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	if err := c.ValidateSelf(node, ids); err != nil {
		return err
	}
	return core.ValidateChildren(node, ids)
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 解析失败: %w", node.ID, derr)
	}
	if err = validateItems(p.Items, node.ID, 0); err != nil {
		return err
	}
	if _, err = panelIndexes(node, &p); err != nil {
		return err
	}
	if err = validateResponsiveProps(&p, node.ID); err != nil {
		return err
	}
	if err = core.ValidateAdvanced(core.AdvancedOf(&p), node.ID, ids); err != nil {
		return err
	}
	return core.ValidateSpec(&p, node.ID)
}

func validateResponsiveProps(p *Props, nodeID string) error {
	for _, item := range []struct {
		name string
		val  core.ResponsiveString
	}{
		{"gap", p.Gap},
		{"fontSize", p.FontSize},
		{"itemPadding", p.ItemPadding},
	} {
		for _, v := range item.val.Values() {
			if v == "" {
				continue
			}
			if utf8.RuneCountInString(v) > 20 {
				return fmt.Errorf("节点 %s: 字段 %s 超长（上限 20 字符）", nodeID, item.name)
			}
			if !core.IsSafeCSSValue(v) {
				return fmt.Errorf("节点 %s: 字段 %s 值非法: %q", nodeID, item.name, v)
			}
		}
	}
	for _, v := range p.Align.Values() {
		switch v {
		case "", "left", "center", "right":
		default:
			return fmt.Errorf("节点 %s: 字段 align 值 %q 不在选项内（有效值: left/center/right）", nodeID, v)
		}
	}
	return nil
}

func validateItems(items []Item, nodeID string, depth int) (err error) {
	if len(items) == 0 {
		return nil
	}
	if depth > 1 {
		return fmt.Errorf("节点 %s: 菜单最多支持两级", nodeID)
	}
	if len(items) > 50 {
		return fmt.Errorf("节点 %s: 菜单项过多（上限 50）", nodeID)
	}
	for i, it := range items {
		if depth > 0 && it.PanelKey != "" {
			return fmt.Errorf("节点 %s: 内嵌面板只能关联一级菜单项", nodeID)
		}
		label := strings.TrimSpace(it.Label)
		if label == "" {
			return fmt.Errorf("节点 %s: 第 %d 个菜单项缺少文字", nodeID, i+1)
		}
		if len([]rune(label)) > 60 {
			return fmt.Errorf("节点 %s: 第 %d 个菜单项文字过长", nodeID, i+1)
		}
		if u := strings.TrimSpace(it.URL); u != "" {
			if len(u) > 300 || !core.IsSafeURL(u) {
				return fmt.Errorf("节点 %s: 第 %d 个菜单项链接非法: %q", nodeID, i+1, u)
			}
		}
		if it.Target != "" && it.Target != "self" && it.Target != "blank" {
			return fmt.Errorf("节点 %s: 第 %d 个菜单项打开方式非法: %q", nodeID, i+1, it.Target)
		}
		if err = validateItems(it.Children, nodeID, depth+1); err != nil {
			return err
		}
	}
	return nil
}

//go:embed nav.css
var navCSS string

// 旧菜单有意把全局块内的导航改为简化列表。原生子树需要独立的导航断点、样式与交互。
// :where 不增加父级规则权重，作用域在 CSS 模板解释时替换，所有实例共用一份源码。
const ownNav = " :not(:where(& .sky-nav-panel *))"

var inlineNavCSS = strings.ReplaceAll(navCSS, "& .sky-nav-", "&"+ownNav+".sky-nav-")

var alignJustifyMap = map[string]string{
	"left":   "flex-start",
	"center": "center",
	"right":  "flex-end",
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	submenuBg := p.SubmenuBg
	if submenuBg == "" {
		submenuBg = "var(--sky-c-surface, #fff)"
	}
	justify := alignJustifyMap[p.Align.Desktop]

	ctaBg := p.CtaBg
	if ctaBg == "" {
		ctaBg = "var(--sky-c-primary, #2563eb)"
	}
	collapsePx := "767"
	if p.CollapseAt == "tablet" {
		collapsePx = "1024"
	}
	mobileCollapse := p.MobileCollapse && p.Orientation != "vertical"
	isDrawerLeft := mobileCollapse && p.MobileMode == "drawer-left"
	isDrawerRight := mobileCollapse && p.MobileMode == "drawer"
	inline := len(p.Panels) > 0
	source, scope := navCSS, sel+" "
	if inline {
		source, scope = inlineNavCSS, sel+strings.ReplaceAll(ownNav, "&", sel)
	}
	var widths []map[string]string
	for _, item := range p.Items {
		if panelKeyPattern.MatchString(item.PanelKey) && customPanelWidth(item.PanelWidth) {
			widths = append(widths, map[string]string{"key": item.PanelKey, "width": item.PanelWidth})
		}
	}
	vars := map[string]string{
		"inlinePanels":      core.BoolVar(inline),
		"legacyPanelScope":  core.BoolVar(!inline),
		"showThemeToggle":   core.BoolVar(p.ShowThemeToggle),
		"vertical":          core.BoolVar(p.Orientation == "vertical"),
		"horizontal":        core.BoolVar(p.Orientation != "vertical"),
		"gap":               p.Gap.Desktop,
		"justify":           justify,
		"color":             p.Color,
		"fontSize":          p.FontSize.Desktop,
		"fontWeight":        p.FontWeight,
		"itemPadding":       p.ItemPadding.Desktop,
		"hoverColor":        p.HoverColor,
		"activeColor":       p.ActiveColor,
		"submenuBg":         submenuBg,
		"submenuWidth":      p.SubmenuWidth,
		"collapse_px":       collapsePx,
		"mobileCollapse":    core.BoolVar(mobileCollapse),
		"noCollapseMob":     core.BoolVar(!mobileCollapse),
		"mobileFloating":    core.BoolVar(mobileCollapse && p.MobileMode == "floating"),
		"mobileDrawer":      core.BoolVar(isDrawerLeft || isDrawerRight),
		"mobileDrawerLeft":  core.BoolVar(isDrawerLeft),
		"mobileDrawerRight": core.BoolVar(isDrawerRight),
		"ctaLast":           core.BoolVar(p.CtaLastItem),
		"ctaBg":             ctaBg,
		"scrollSpy":         core.BoolVar(p.ScrollSpy),
		"activePill":        core.BoolVar(p.ActiveStyle == "pill"),
	}
	if err := core.ApplyComponentCSSTmplLists(b, sel, source, vars, map[string][]map[string]string{"panelWidths": widths}); err != nil {
		core.ReportCSSCompileFailure("nav", err)
	}
	for _, dev := range []struct {
		bp string
		fn func(core.ResponsiveString) string
	}{
		{core.BreakpointTablet, func(r core.ResponsiveString) string { return r.Tablet }},
		{core.BreakpointMobile, func(r core.ResponsiveString) string { return r.Mobile }},
	} {
		var listDecls []string
		if v := dev.fn(p.Gap); v != "" {
			listDecls = append(listDecls, "gap: "+v)
		}
		if v := alignJustifyMap[dev.fn(p.Align)]; v != "" {
			listDecls = append(listDecls, "justify-content: "+v)
		}
		if len(listDecls) > 0 {
			b.AddLocal(dev.bp, scope+".sky-nav-list", listDecls)
		}
		var linkDecls []string
		if v := dev.fn(p.FontSize); v != "" {
			linkDecls = append(linkDecls, "font-size: "+v)
		}
		if v := dev.fn(p.ItemPadding); v != "" {
			linkDecls = append(linkDecls, "padding: "+v)
		}
		if len(linkDecls) > 0 {
			b.AddLocal(dev.bp, scope+".sky-nav-item > a", linkDecls)
		}
	}
	if mobileCollapse && !inline {
		bp := core.BreakpointMobile
		if collapsePx == "1024" {
			bp = core.BreakpointTablet
		}
		b.AddLocal(bp, sel+" .sky-nav-panel .sky-section", []string{
			"padding-left: 0", "padding-right: 0", "padding-top: 6px", "padding-bottom: 6px",
			"max-width: 100%", "min-width: 0",
		})
	}
}

//go:embed nav.html
var navTemplate string
