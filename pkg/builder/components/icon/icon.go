package icon

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.icon"

const defaultIconName = "star"

// iconAliases 是对历史文档里存过的图标名的别名映射。
//
// 图标源（pkg/view/ui/icons）里没有 "close" 这个条目，关闭图标叫 "x"；
// 早期本组件把 "close" 作为对外取值，已落库的文档里存的就是它。
// 归一在解码后立即完成（NormalizeLegacy），所以下游 —— 通用 icon 控件校验、
// 渲染、面板回填 —— 看到的永远是图标源里的真实名字，不需要各自再兜一层。
var iconAliases = map[string]string{
	"close": "x",
}

// resolveIconName 把取值归一到图标源里的真实图标名：先查别名，再原样返回。
func resolveIconName(name string) string {
	if real, ok := iconAliases[name]; ok {
		return real
	}
	return name
}

// NormalizeLegacy 把历史别名改写成图标源里的真实图标名。
func (p *Props) NormalizeLegacy(raw json.RawMessage) error {
	p.IconName = resolveIconName(p.IconName)
	return nil
}

func iconPath(name string) (string, bool) {
	return core.IconInner(resolveIconName(name))
}

type Props struct {
	// 取值是图标源（pkg/view/ui/icons，1867 个）里的图标名，由检查器的图标选择器点选。
	IconName string `json:"iconName,omitempty" ct:"icon,default=star,sec=content,label=图标" l10n:"-"`

	Link string `json:"link,omitempty" ct:"url,sec=content,label=跳转链接" l10n:"-"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=颜色" l10n:"-"`

	BoxShape string `json:"boxShape,omitempty" ct:"select,=纯图标,circle=圆形底框,rounded=圆角方框,sec=style,label=外框形态" l10n:"-"`

	BoxBg string `json:"boxBg,omitempty" ct:"color,maxlen=200,sec=style,label=外框底色,showif=boxShape:circle|rounded" l10n:"-"`

	BoxPadding string `json:"boxPadding,omitempty" ct:"dimension,maxlen=20,sec=style,label=外框内距,showif=boxShape:circle|rounded" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "图标",
		Hint:            "通用 SVG 图标",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"iconName": "star",
			"advanced": map[string]any{"width": map[string]any{"desktop": "24px"}, "height": map[string]any{"desktop": "24px"}},
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	if p.IconName != "" {
		if _, ok := core.IconSVG(resolveIconName(p.IconName)); !ok {
			return fmt.Errorf("无效的图标: %q", p.IconName)
		}
	}
	if l := strings.TrimSpace(p.Link); l != "" && !core.IsSafeURL(l) {
		return fmt.Errorf("图标链接含危险协议: %q", p.Link)
	}
	if p.BoxPadding != "" && !core.IsSafeCSSValue(p.BoxPadding) {
		return fmt.Errorf("无效的外框内距: %q", p.BoxPadding)
	}
	return nil
}

//go:embed icon.css
var iconCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	color := "currentColor"
	if p.Color != "" {
		color = p.Color
	}
	boxRadius := ""
	switch p.BoxShape {
	case "circle":
		boxRadius = "50%"
	case "rounded":
		boxRadius = "var(--sky-radius-md, 6px)"
	}
	boxBg := strings.TrimSpace(p.BoxBg)
	boxPad := strings.TrimSpace(p.BoxPadding)
	if boxRadius != "" && boxBg == "" {
		boxBg = "var(--sky-c-surface-alt, rgba(0,0,0,0.05))"
	}
	if boxRadius != "" && boxPad == "" {
		boxPad = "6px"
	}
	vars := map[string]string{
		"color":      color,
		"box_radius": boxRadius,
		"box_bg":     boxBg,
		"box_pad":    boxPad,
		"is_link":    core.BoolVar(strings.TrimSpace(p.Link) != ""),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, iconCSS, vars); err != nil {
		panic(fmt.Sprintf("icon 组件样式解析失败: %v", err))
	}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("icon", iconTemplate)
}

//go:embed icon.jet
var iconTemplate string
