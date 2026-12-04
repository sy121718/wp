// Package dockmenu 实现 Dock 放大菜单：图标排成一行，光标邻近的被放大并推开邻居。
//
// 语料来源 Motion Prompt #1-049（Dock magnify menu）：离光标越近的图标越大，
// 并推开邻居。放大程度由 CSS 的 :hover + 相邻选择器完成，不依赖 JS 计算距离——
// 这样静态产物零脚本，触屏与键盘也有等价形态。
package dockmenu

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.dockmenu"

const (
	maxItems   = 16
	maxLabelLn = 20
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("dockmenu", dockmenuTemplate)
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) Translatable() []string { return []string{"label"} }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"size":    "56px",
			"magnify": 1.6,
			"items": []any{
				map[string]any{"label": "首页", "icon": "house", "url": "/"},
				map[string]any{"label": "商品", "icon": "shopping-bag", "url": "/shop"},
				map[string]any{"label": "文章", "icon": "newspaper", "url": "/blog"},
				map[string]any{"label": "联系", "icon": "mail", "url": "/contact"},
			},
		},
		DisplayName: "Dock 放大菜单",
		Hint:        "光标邻近图标放大",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items", Field: "label", Noun: "图标", Label: "名称",
		AddText: "+ 添加图标",
		Extra: []core.RepeaterExtra{
			{Key: "icon", Label: "图标", Kind: "icon"},
			{Key: "url", Label: "链接，如 /shop", Kind: "text"},
		},
		Plain: true,
	}
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`

	// Icon 取自唯一图标源（pkg/view/ui/icons）的图标名。
	Icon string `json:"icon,omitempty" ct:"icon,sec=content,label=图标" l10n:"-"`

	URL string `json:"url,omitempty" ct:"text,maxlen=500,sec=content,label=链接" l10n:"-"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Size string `json:"size,omitempty" ct:"dimension,maxlen=20,sec=style,label=图标尺寸" l10n:"-"`

	// Magnify 是悬停放大倍数，1.0 表示不放大。
	Magnify float64 `json:"magnify,omitempty" ct:"number,sec=style,label=放大倍数"`

	// NeighborMagnify 是相邻图标的次级放大，形成「越近越大」的梯度。
	NeighborMagnify float64 `json:"neighborMagnify,omitempty" ct:"number,sec=style,label=相邻放大倍数"`

	Gap string `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=style,label=图标间距" l10n:"-"`

	IconColor string `json:"iconColor,omitempty" ct:"color,maxlen=200,sec=style,label=图标颜色" l10n:"-"`

	BgColor string `json:"bgColor,omitempty" ct:"color,maxlen=200,sec=style,label=图标底色" l10n:"-"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,right=右对齐,default=center,sec=style,label=对齐" l10n:"-"`

	ShowLabels bool `json:"showLabels,omitempty" ct:"bool,sec=style,label=常显底部文字标签"`

	StickyBottom bool `json:"stickyBottom,omitempty" ct:"bool,sec=layout,label=底部居中固定悬浮"`

	OpenNewTab bool `json:"openNewTab,omitempty" ct:"bool,sec=content,label=新窗口打开"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	return c.ValidateSelf(node, ids)
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: Dock 菜单为原子组件，不允许子节点", node.ID)
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 节点 %s: Dock 菜单至少需要一个图标", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("节点 %s: Dock 菜单最多 %d 个图标（当前 %d）", node.ID, maxItems, len(p.Items))
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个图标缺少名称", node.ID, i+1)
		}
		if len([]rune(it.Label)) > maxLabelLn {
			return fmt.Errorf("节点 %s: 第 %d 个图标名过长（上限 %d 字）", node.ID, i+1, maxLabelLn)
		}
		if u := strings.TrimSpace(it.URL); u != "" && !core.IsSafeURL(u) {
			return fmt.Errorf("节点 %s: 第 %d 个图标链接含危险协议: %q", node.ID, i+1, it.URL)
		}
	}
	if p.Magnify != 0 && (p.Magnify < 1 || p.Magnify > 3) {
		return fmt.Errorf("节点 %s: 放大倍数需在 1~3 之间（当前 %.2f）", node.ID, p.Magnify)
	}
	if p.NeighborMagnify != 0 && (p.NeighborMagnify < 1 || p.NeighborMagnify > 3) {
		return fmt.Errorf("节点 %s: 相邻放大倍数需在 1~3 之间（当前 %.2f）", node.ID, p.NeighborMagnify)
	}
	return nil
}

func fontSize(p *Props) string {
	if p.Size != "" {
		return p.Size
	}
	return "56px"
}

func magnifyOf(p *Props) float64 {
	if p.Magnify <= 0 {
		return 1.6
	}
	return p.Magnify
}

// neighbourMagnifyOf 比主放大倍数小一档，形成「中间最大、两侧次之」的梯度。
func neighbourMagnifyOf(p *Props) float64 {
	if p.NeighborMagnify > 0 {
		return p.NeighborMagnify
	}
	m := magnifyOf(p)
	n := 1 + (m-1)*0.55
	if n >= m {
		n = m - 0.05
	}
	return n
}

func alignOf(p *Props) string {
	switch p.Align {
	case "left":
		return "flex-start"
	case "right":
		return "flex-end"
	}
	return "center"
}

//go:embed dockmenu.css
var dockmenuCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	vars := map[string]string{
		"size":         fontSize(p),
		"gap":          orDefault(p.Gap, "12px"),
		"magnify":      fmt.Sprintf("%.2f", magnifyOf(p)),
		"neighbor":     fmt.Sprintf("%.2f", neighbourMagnifyOf(p)),
		"icon_color":   orDefault(p.IconColor, "var(--sky-c-text, #111827)"),
		"bg_color":     orDefault(p.BgColor, "var(--sky-c-surface-alt, rgba(0,0,0,.05))"),
		"justify":      alignOf(p),
		"showLabels":   core.BoolVar(p.ShowLabels),
		"stickyBottom": core.BoolVar(p.StickyBottom),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, dockmenuCSS, vars); err != nil {
		panic(fmt.Sprintf("dockmenu 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed dockmenu.jet
var dockmenuTemplate string
