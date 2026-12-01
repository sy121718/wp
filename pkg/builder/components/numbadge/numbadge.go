// Package numbadge 实现数字角标：用小圆点中的数字提示数量。
//
// 语料来源 Motion Prompt #1-052（Number badge）：超过上限显示 99+，
// 值变化时轻微弹动。纯 CSS + 极简 TS 无需，数值由作者配置。
package numbadge

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.numbadge"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("numbadge", numbadgeTemplate)
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"count": 8, "max": 99},
		DisplayName:  "数字角标", Hint: "数量提示",
	}
}

type Props struct {
	Count int `json:"count,omitempty" ct:"int,min=0,max=9999,sec=content,label=数值"`

	// Max 超过则显示 max+，语料里常见的「99+」。
	Max int `json:"max,omitempty" ct:"int,min=1,max=999,sec=content,label=封顶值"`

	BgColor string `json:"bgColor,omitempty" ct:"color,maxlen=200,sec=style,label=底色"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=文字颜色"`

	// Dot 只显示圆点不显示数字（表示「有未读」）。
	Dot bool `json:"dot,omitempty" ct:"bool,sec=style,label=只显示圆点"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 数字角标为原子组件，不允许子节点", node.ID)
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

// display 按封顶值格式化：count > max 时显示 "max+"。
func display(p *Props) string {
	max := p.Max
	if max <= 0 {
		max = 99
	}
	if p.Count > max {
		return strconv.Itoa(max) + "+"
	}
	return strconv.Itoa(p.Count)
}

//go:embed numbadge.css
var numbadgeCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"bg":         orDefault(p.BgColor, "var(--sky-c-danger, #dc2626)"),
		"dot":        core.BoolVar(p.Dot),
		"text_color": orDefault(p.TextColor, "var(--sky-c-surface, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, numbadgeCSS, vars); err != nil {
		panic(fmt.Sprintf("numbadge 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed numbadge.jet
var numbadgeTemplate string
