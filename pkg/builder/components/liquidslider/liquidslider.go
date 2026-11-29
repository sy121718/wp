// Package liquidslider 实现液体晃荡滑块：把手紧跟手指，填充像有重量的液体。
//
// 语料来源 Motion Prompt #1-250（Liquid slider）：填充落在把手后面、前缘倾斜、
// 冲过头再晃回，适合价格 / 音量这类需要「手感」的数值选择。
//
// 交互分层：原生 input[type=range] 透明铺满可视区，负责键盘、触屏与表单提交；
// 视觉层是液体填充 div + 把手 div，位置由 --sky-lq-pct 驱动。拖动时填充按短过渡
// 滞后跟手、前缘按移动速度倾斜（skewX）；松手时脚本从填充的实际宽度重新出发，
// 交给 CSS 的过冲曲线回摆，做出「冲过头再晃回」的液体惯性。
package liquidslider

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.liquidslider"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("liquidslider", liquidsliderTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initLiquidSliders"}, Feats: []string{"data-liquid-slider"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"min": 0, "max": 100, "value": 40, "step": 1, "label": "音量"},
		DisplayName:  "液体滑块", Hint: "带惯性的滑块",
	}
}

type Props struct {
	Min   int `json:"min,omitempty" ct:"int,sec=content,label=最小值"`
	Max   int `json:"max,omitempty" ct:"int,sec=content,label=最大值"`
	Value int `json:"value,omitempty" ct:"int,sec=content,label=当前值"`
	Step  int `json:"step,omitempty" ct:"int,min=1,max=100,sec=content,label=步长"`

	Label string `json:"label,omitempty" ct:"text,maxlen=40,sec=content,label=标签"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	FillColor string `json:"fillColor,omitempty" ct:"color,maxlen=200,sec=style,label=填充颜色"`

	TrackColor string `json:"trackColor,omitempty" ct:"color,maxlen=200,sec=style,label=轨道颜色"`

	Height int `json:"height,omitempty" ct:"int,min=4,max=32,sec=style,label=轨道高度(px)"`

	ShowValue bool `json:"showValue,omitempty" ct:"bool,sec=content,label=显示数值"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 液体滑块为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("节点 %s: 当前值 %d 超出范围 %d~%d", node.ID, p.Value, p.Min, p.Max)
	}
	return nil
}

func stepOf(p *Props) int {
	if p.Step <= 0 {
		return 1
	}
	return p.Step
}

func trackHeight(p *Props) int {
	if p.Height <= 0 {
		return 10
	}
	if p.Height < 4 {
		return 4
	}
	if p.Height > 32 {
		return 32
	}
	return p.Height
}

// percentOf 返回当前值在轨道上的百分比位置（0~100 的整数，模板直接写进样式变量）。
func percentOf(p *Props) int {
	span := p.Max - p.Min
	if span <= 0 {
		return 0
	}
	if p.Value <= p.Min {
		return 0
	}
	if p.Value >= p.Max {
		return 100
	}
	return (p.Value - p.Min) * 100 / span
}

//go:embed liquidslider.css
var liquidsliderCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"h":     strconv.Itoa(trackHeight(p)) + "px",
		"fill":  orDefault(p.FillColor, "var(--sky-c-primary, #2563eb)"),
		"track": orDefault(p.TrackColor, "var(--sky-c-surface-alt, rgba(0,0,0,0.05))"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, liquidsliderCSS, vars); err != nil {
		panic(fmt.Sprintf("liquidslider 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed liquidslider.jet
var liquidsliderTemplate string

//go:embed assets/enhance.js
var enhanceJS string
