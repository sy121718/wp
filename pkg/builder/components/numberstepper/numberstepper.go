// Package numberstepper 实现数字步进器：加减按钮调整数值。
//
// 语料来源 Motion Prompt #1-025（Number stepper）：+ / − 每次改变一，
// 数字 0.25 秒轻微弹动，被点的区段短暂高亮。真实可交互，并带隐藏 input 供表单提交。
package numberstepper

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.numberstepper"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("numberstepper", numberstepperTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initNumberSteppers"}, Feats: []string{"data-number-stepper"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"value": 1, "min": 0, "max": 99, "step": 1},
		DisplayName:  "数字步进器", Hint: "加减调整数值",
	}
}

type Props struct {
	Value       int    `json:"value,omitempty" ct:"int,sec=content,label=初始值"`
	Min         int    `json:"min,omitempty" ct:"int,sec=content,label=最小值"`
	Max         int    `json:"max,omitempty" ct:"int,sec=content,label=最大值"`
	Step        int    `json:"step,omitempty" ct:"int,min=1,max=100,sec=content,label=步长"`
	Name        string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`
	Width       int    `json:"width,omitempty" ct:"int,min=90,max=400,sec=style,label=总宽度(px)"`
	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮颜色"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=数值颜色"`

	BoxBg    string             `json:"boxBg,omitempty" ct:"color,maxlen=200,sec=style,label=底色"`
	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 数字步进器为原子组件，不允许子节点", node.ID)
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
	if p.Max <= p.Min {
		return fmt.Errorf("节点 %s: 最大值(%d)必须大于最小值(%d)", node.ID, p.Max, p.Min)
	}
	if p.Value < p.Min || p.Value > p.Max {
		return fmt.Errorf("节点 %s: 初始值 %d 超出范围 %d~%d", node.ID, p.Value, p.Min, p.Max)
	}
	return nil
}

func stepOf(p *Props) int {
	if p.Step <= 0 {
		return 1
	}
	return p.Step
}

func widthOf(p *Props) int {
	if p.Width <= 0 {
		return 140
	}
	if p.Width < 90 {
		return 90
	}
	if p.Width > 400 {
		return 400
	}
	return p.Width
}

//go:embed numberstepper.css
var numberstepperCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"width":      strconv.Itoa(widthOf(p)) + "px",
		"active":     orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"text_color": orDefault(p.TextColor, "var(--sky-c-text, #111827)"),
		"box_bg":     orDefault(p.BoxBg, "var(--sky-c-surface, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, numberstepperCSS, vars); err != nil {
		panic(fmt.Sprintf("numberstepper 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed numberstepper.jet
var numberstepperTemplate string

//go:embed assets/enhance.js
var enhanceJS string
