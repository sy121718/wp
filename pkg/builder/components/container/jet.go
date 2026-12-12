package container

import (
	"html"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	Tag string

	Attrs string

	ShapeTop string

	ShapeBottom string

	BgLayers    []core.BgLayer
	NeedsBgInit bool

	DrawerTriggerID string
	CloseLabel      string
	IsDrawer        bool
	DrawerSide      string
	DrawerOverlay   bool
	LinkHref        string
	LinkBlank       bool
	LinkLabel       string
	FeatureAttrs    []string
}

// BuildView 提供布局事实与资产标记；抽屉的 DOM 契约由模板声明。
func BuildView(p *Props) View {
	var attrs strings.Builder

	if p.StyleEx.GroupParent {
		attrs.WriteString(` data-sky-group="true"`)
	}
	if p.HideOnScroll {
		attrs.WriteString(` data-header-hide-scroll="1"`)
	}
	if ct := firstNonEmpty(p.Interaction.CursorText, p.Advanced.Interaction.CursorText); ct != "" {
		attrs.WriteString(` data-cursor-text="`)
		attrs.WriteString(html.EscapeString(ct))
		attrs.WriteString(`"`)
	}

	for _, kv := range p.StyleEx.Attributes {
		attrs.WriteString(" ")
		attrs.WriteString(kv.Key)
		attrs.WriteString(`="`)
		attrs.WriteString(html.EscapeString(kv.Value))
		attrs.WriteString(`"`)
	}

	v := View{Tag: p.Tag}
	cssImage := bgUsesCSSImage(p)
	interval := strconv.Itoa(slideInterval(p.Visual.BgSlideInterval))
	for _, d := range bgDevices {
		// 平板/手机与桌面签名相同的素材由桌面图层承担，不重复渲染。
		if d.Key != "desktop" && !bgDeviceHasLayer(p, d.Key) {
			continue
		}
		switch bgTypeEffective(p, d.Key) {
		case "image":
			if cssImage {
				continue
			}
			v.BgLayers = append(v.BgLayers, core.BgLayer{
				Device: d.Key, Kind: "image", Image: respPick(p.Visual.BgImage, d.Key),
			})
		case "slides":
			slides := respSlidesPick(p.Visual.BgSlides, d.Key)
			if len(slides) == 0 {
				continue
			}
			v.BgLayers = append(v.BgLayers, core.BgLayer{
				Device: d.Key, Kind: "slides", Slides: slides, Interval: interval,
			})
			v.NeedsBgInit = true
		case "video":
			video := respPick(p.Visual.BgVideo, d.Key)
			if video == "" {
				continue
			}
			v.BgLayers = append(v.BgLayers, core.BgLayer{
				Device: d.Key, Kind: "video", Video: video,
				Poster: respPick(p.Visual.BgVideoPoster, d.Key),
			})
			v.NeedsBgInit = true
		}
	}
	if v.NeedsBgInit {
		attrs.WriteString(` data-bg-layers`)
	}
	v.Attrs = attrs.String()

	if p.StyleEx.GroupParent {
		v.FeatureAttrs = append(v.FeatureAttrs, "data-sky-group")
	}
	if firstNonEmpty(p.Interaction.CursorText, p.Advanced.Interaction.CursorText) != "" {
		v.FeatureAttrs = append(v.FeatureAttrs, "data-cursor-text")
	}
	if v.NeedsBgInit {
		v.FeatureAttrs = append(v.FeatureAttrs, "data-bg-layers")
	}
	v.FeatureAttrs = append(v.FeatureAttrs, featureAttrKeys(p.StyleEx.Attributes)...)
	if p.Drawer.Enabled {
		v.FeatureAttrs = append(v.FeatureAttrs, "data-modal", "data-modal-close", "data-drawer-side")
		if p.Drawer.Overlay {
			v.FeatureAttrs = append(v.FeatureAttrs, "data-drawer-overlay")
		}
	}
	if p.StyleEx.ShapeDivider != "" {
		svg := shapeDividers[p.StyleEx.ShapeDivider]
		if p.StyleEx.ShapeDividerPosition == "top" {
			v.ShapeTop = svg
		} else {
			v.ShapeBottom = svg
		}
	}
	return v
}

func featureAttrKeys(kvs []AttributeKV) []string {
	var out []string
	for _, kv := range kvs {
		key := strings.ToLower(strings.TrimSpace(kv.Key))
		if strings.HasPrefix(key, "data-") || strings.HasPrefix(key, "hx-") {
			out = append(out, key)
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return v.FeatureAttrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeNodeProps[Props](node)
	if err != nil {
		return nil, err
	}

	isChrome := p.Tag == "header" || p.Tag == "footer" || p.Drawer.Enabled || containsOverlayOrChrome(node.Children)
	if !isChrome {
		ctx.ApplyScrollReveal(&p.Interaction)
	}

	// 容器已有入场/滚动动效且未显式要求子节点强制继承时，阻断向子孙递归套娃
	// （避免父×子×孙多层 opacity 相乘与数百条并发 view() 合成层爆炸）。
	hasSelfReveal := p.Interaction.Entrance != "" || p.Interaction.ScrollReveal != "" || p.Interaction.ScrollStory != ""
	switch p.StyleEx.Reveal {
	case "on":
		old := ctx.RevealInherit
		ctx.RevealInherit = "on"
		defer func() { ctx.RevealInherit = old }()
	case "off":
		old := ctx.RevealInherit
		ctx.RevealInherit = "off"
		defer func() { ctx.RevealInherit = old }()
	default:
		if hasSelfReveal || isChrome {
			old := ctx.RevealInherit
			ctx.RevealInherit = "off"
			defer func() { ctx.RevealInherit = old }()
		}
	}

	// 阻止 AdvancedClasses 对 p.Advanced.Interaction 再套一次主题默认揭示（防止后写覆盖 p.Interaction 的自定义动效）。
	prevInheritForAdv := ctx.RevealInherit
	if hasSelfReveal || isChrome {
		ctx.RevealInherit = "off"
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	ctx.RevealInherit = prevInheritForAdv
	cls := strings.Join(classes, " ")
	if topLevel {
		cls += " " + core.SectionClass
	}

	children, err := ctx.BuildChildren(node.Children)
	if err != nil {
		return nil, err
	}

	view := BuildView(&p)
	if aid := strings.TrimSpace(p.AnchorID); aid != "" && ctx.PrimaryCopy() {
		view.Attrs = ` id="` + html.EscapeString(aid) + `"` + view.Attrs
	}
	if link := strings.TrimSpace(p.LinkURL); link != "" {
		view.LinkHref = ctx.ResolveSiteLink(link)
		view.LinkBlank = p.LinkBlank
		view.LinkLabel = strings.TrimSpace(p.LinkLabel)
		if view.LinkLabel == "" {
			view.LinkLabel = ctx.Text("cardopenlink", "查看详情")
		}
	}
	if p.Drawer.Enabled {
		view.IsDrawer = true
		view.DrawerSide = p.Drawer.Side
		view.DrawerOverlay = p.Drawer.Overlay
		view.CloseLabel = ctx.Text("navActClose", "关闭")
		if ctx.PrimaryCopy() {
			view.DrawerTriggerID = p.Drawer.TriggerID
		}
	}
	core.DeclareViewFeatures(&view, ctx)

	return &core.NodeView{
		Type:        Type,
		Template:    "container",
		NodeID:      node.ID,
		Classes:     cls,
		TopLevel:    topLevel,
		Props:       p,
		Children:    children,
		Tag:         view.Tag,
		Attrs:       view.Attrs,
		ShapeTop:    view.ShapeTop,
		ShapeBottom: view.ShapeBottom,
		BgLayers:    view.BgLayers,
		V:           view,
	}, nil
}

// containsOverlayOrChrome 判断容器子树中是否含页眉/页脚/导航/浮层/固定定位组件。
// 这些节点内含 position: fixed 抽屉/弹层或全宽下拉面板，若外层容器自动套用
// animation-timeline: view()（transform/opacity），会创建新的层叠上下文并截断 fixed 定位导致穿模。
func containsOverlayOrChrome(nodes []*core.Node) bool {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		switch n.Type {
		case "core.cartIcon", "core.nav", "core.searchResults", "core.hamburger",
			"core.languages", "core.fabMenu", "core.dockMenu", "core.cookieBanner",
			"core.dialog", "core.bottomSheet":
			return true
		case "core.image":
			if img, err := core.DecodeProps[struct {
				Lightbox bool `json:"lightbox"`
			}](n.Props); err == nil && img.Lightbox {
				return true
			}
		case Type:
			if cp, err := core.DecodeProps[Props](n.Props); err == nil {
				if cp.Tag == "header" || cp.Tag == "footer" || cp.Drawer.Enabled {
					return true
				}
			}
		}
		if containsOverlayOrChrome(n.Children) {
			return true
		}
	}
	return false
}
