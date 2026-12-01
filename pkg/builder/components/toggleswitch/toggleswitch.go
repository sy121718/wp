// Package toggleswitch 实现开关控件：在开启和关闭之间切换。
//
// 语料来源 Motion Prompt #1-021（Switch）：滑块 0.2 秒移动、easeOutCubic，
// 开启时轨道变主题色。这是真交互控件——用户点击即切换状态，不是静态图。
package toggleswitch

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.toggleswitch"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("toggleswitch", toggleswitchTemplate)

	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initToggleSwitches"},
		Feats:  []string{"data-toggle-switch"},
		Source: enhanceJS,
	})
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
			"label": "开启通知",
			"on":    true,
		},
		DisplayName: "开关",
		Hint:        "开 / 关切换",
	}
}

type Props struct {
	Label string `json:"label,omitempty" ct:"text,maxlen=60,sec=content,label=标签"`

	// On 是初始状态；用户点击后由脚本切换，不改文档。
	On bool `json:"on,omitempty" ct:"bool,sec=content,label=默认开启"`

	// Name 可选：填了会额外渲染一个隐藏 input，便于随表单提交。
	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	Width int `json:"width,omitempty" ct:"int,min=32,max=120,sec=style,label=轨道宽度(px)"`

	OnColor string `json:"onColor,omitempty" ct:"color,maxlen=200,sec=style,label=开启颜色"`

	OffColor string `json:"offColor,omitempty" ct:"color,maxlen=200,sec=style,label=关闭颜色"`

	LabelPosition string `json:"labelPosition,omitempty" ct:"select,left=左侧,right=右侧,hidden=隐藏,default=left,sec=style,label=标签位置"`

	LabelColor string `json:"labelColor,omitempty" ct:"color,maxlen=200,sec=style,label=标签颜色"`

	KnobColor string `json:"knobColor,omitempty" ct:"color,maxlen=200,sec=style,label=圆钮颜色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 开关为原子组件，不允许子节点", node.ID)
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
	return core.ValidateSpec(&p, node.ID)
}

func trackWidth(p *Props) int {
	if p.Width <= 0 {
		return 52
	}
	if p.Width < 32 {
		return 32
	}
	if p.Width > 120 {
		return 120
	}
	return p.Width
}

//go:embed toggleswitch.css
var toggleswitchCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	w := trackWidth(p)
	// 高度按 1:0.5625 的比例（接近语料里的 64×34），保持常见开关形态。
	h := w * 9 / 16
	if h < 18 {
		h = 18
	}
	vars := map[string]string{
		"width":       strconv.Itoa(w) + "px",
		"height":      strconv.Itoa(h) + "px",
		"knob":        strconv.Itoa(h-8) + "px",
		"on_color":    colorOr(p.OnColor, "var(--sky-c-primary, #2563eb)"),
		"off_color":   colorOr(p.OffColor, "rgba(0,0,0,.16)"),
		"label_color": colorOr(p.LabelColor, "var(--sky-c-text, #111827)"),
		"knob_color":  colorOr(p.KnobColor, "var(--sky-c-surface, #fff)"),
		"label_hide":  core.BoolVar(p.LabelPosition == "hidden"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, toggleswitchCSS, vars); err != nil {
		panic(fmt.Sprintf("toggleswitch 组件样式解析失败: %v", err))
	}
}

func colorOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed toggleswitch.jet
var toggleswitchTemplate string

//go:embed assets/enhance.js
var enhanceJS string
