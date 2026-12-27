package tabs

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.tabs"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("tabs", tabsTemplate)
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"tabs": []any{
				map[string]any{"label": "产品概览"},
				map[string]any{"label": "核心优势"},
				map[string]any{"label": "技术规格"},
			},
		},
		DisplayName: "页签 / 分段切换",
		ContentKeys: []string{"tabs"},
		Hint:        "多面板页签与胶囊分段器",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "tabs", Field: "label", Noun: "页签", Label: "标签",
		AddText: "+ 添加页签（自动创建面板）",
		Extra: []core.RepeaterExtra{
			{Key: "icon", Label: "前缀图标", Kind: "icon"},
		},
	}
}

type Tab struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`

	Icon string `json:"icon,omitempty" l10n:"-"`
}

type Props struct {
	Tabs []Tab `json:"tabs,omitempty"`

	NavStyle string `json:"navStyle,omitempty" ct:"select,=经典卡片,underline=极简下划线,segmented=胶囊分段器(Segmented),pills=圆角胶囊组,stage=舞台展示(Stage),hidden=隐藏导航栏(受控面板),sec=style,label=导航栏预设" l10n:"-"`

	Vertical bool `json:"vertical,omitempty" ct:"bool,sec=style,label=竖向页签"`

	NavAlign string `json:"navAlign,omitempty" ct:"select,left=左对齐,center=居中,right=右对齐,default=left,sec=style,label=标签对齐" l10n:"-"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=激活主色" l10n:"-"`

	InactiveColor string `json:"inactiveColor,omitempty" ct:"color,maxlen=200,sec=style,label=未激活文字色" l10n:"-"`

	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=导航边框色" l10n:"-"`

	PanelBg string `json:"panelBg,omitempty" ct:"color,maxlen=200,sec=style,label=面板背景色" l10n:"-"`

	PanelPadding string `json:"panelPadding,omitempty" ct:"margin,maxlen=30,sec=style,label=面板内边距" l10n:"-"`

	PanelRadius string `json:"panelRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=面板圆角" l10n:"-"`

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
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	// 非法配置先于“缺内容”判定：同时存在两类问题时必须保持普通错误。
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if len(node.Children) == 0 {
		return fmt.Errorf("%w: 节点 %s: 页签至少需要一个面板（把组件拖入内部）", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Tabs) != len(node.Children) {
		return fmt.Errorf("节点 %s: 页签数量（%d）需与面板数量（%d）一致", node.ID, len(p.Tabs), len(node.Children))
	}
	for i, t := range p.Tabs {
		if t.Label == "" {
			return fmt.Errorf("节点 %s: 第 %d 个页签缺少标签", node.ID, i+1)
		}
		if t.Icon != "" {
			if _, ok := core.IconSVG(t.Icon); !ok {
				return fmt.Errorf("节点 %s: 第 %d 个页签未知图标 %q", node.ID, i+1, t.Icon)
			}
		}
	}
	return nil
}

//go:embed tabs.css
var tabsCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	tabs := make([]map[string]string, 0, len(p.Tabs))
	hasIcon := false
	for i, tb := range p.Tabs {
		if tb.Icon != "" {
			hasIcon = true
		}
		n := strconv.Itoa(i)
		tabs = append(tabs, map[string]string{
			"index": n,
			"nth":   strconv.Itoa(i + 1),
		})
	}

	borderColor := p.BorderColor
	if borderColor == "" {
		borderColor = "var(--sky-c-border, rgba(0,0,0,.1))"
	}
	navJustify := "flex-start"
	switch p.NavAlign {
	case "center":
		navJustify = "center"
	case "right":
		navJustify = "flex-end"
	}

	vars := map[string]string{
		"navJustify":        navJustify,
		"borderColor":       borderColor,
		"activeColor":       p.ActiveColor,
		"filledActiveColor": core.BoolVar(p.ActiveColor != "" && p.NavStyle != "underline" && p.NavStyle != "stage" && p.NavStyle != "hidden"),
		"activeTextColor":   activeTextColor(p.ActiveColor),
		"inactiveColor":     p.InactiveColor,
		"panelBg":           p.PanelBg,
		"panelPadding":      p.PanelPadding,
		"panelRadius":       p.PanelRadius,
		"hasIcon":           core.BoolVar(hasIcon),
		"styleUnderline":    core.BoolVar(p.NavStyle == "underline"),
		"styleSegmented":    core.BoolVar(p.NavStyle == "segmented"),
		"stylePills":        core.BoolVar(p.NavStyle == "pills"),
		"styleStage":        core.BoolVar(p.NavStyle == "stage"),
		"styleHidden":       core.BoolVar(p.NavStyle == "hidden"),
		"vertical":          core.BoolVar(p.Vertical),
	}
	lists := map[string][]map[string]string{"tabs": tabs}
	if err := core.ApplyComponentCSSTmplLists(b, sel, tabsCSS, vars, lists); err != nil {
		core.ReportCSSCompileFailure("tabs", err)
	}
}

//go:embed tabs.html
var tabsTemplate string

// activeTextColor 对可解析的实色按 WCAG 相对亮度选字色；动态背景交给主题配对。
func activeTextColor(raw string) string {
	const theme = "var(--sky-c-on-primary, #fff)"
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") {
		return theme
	}
	s = s[1:]
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	rgb, err := strconv.ParseUint(s, 16, 24)
	if len(s) != 6 || err != nil {
		return theme
	}
	linear := func(channel byte) float64 {
		v := float64(channel) / 255
		if v <= .04045 {
			return v / 12.92
		}
		return math.Pow((v+.055)/1.055, 2.4)
	}
	lum := func(c uint64) float64 {
		return .2126*linear(byte(c>>16)) + .7152*linear(byte(c>>8)) + .0722*linear(byte(c))
	}
	bg := lum(rgb) + .05
	if 1.05/bg >= 4.5 {
		return "#fff"
	}
	if bg/(lum(0x111827)+.05) >= 4.5 {
		return "#111827"
	}
	return "#000"
}
