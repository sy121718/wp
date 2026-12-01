// Package rangeslider 实现区间滑块：同一轨道上两个滑块选上下限。
//
// 语料来源 Motion Prompt #1-024（Range slider）：拖动时气泡显示数值。
// 真实可拖动，两个隐藏 input 分别提交下限与上限。
package rangeslider

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.rangeslider"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("rangeslider", rangesliderTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initRangeSliders"}, Feats: []string{"data-range-slider"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"min": 0, "max": 1000, "low": 200, "high": 800, "step": 10, "prefix": "¥"},
		DisplayName:  "区间滑块", Hint: "价格上下限选择",
	}
}

type Props struct {
	Min int `json:"min,omitempty" ct:"int,sec=content,label=最小值"`
	Max int `json:"max,omitempty" ct:"int,sec=content,label=最大值"`
	Low int `json:"low,omitempty" ct:"int,sec=content,label=下限"`

	High int `json:"high,omitempty" ct:"int,sec=content,label=上限"`

	Step int `json:"step,omitempty" ct:"int,min=1,max=1000,sec=content,label=步长"`

	Prefix string `json:"prefix,omitempty" ct:"text,maxlen=10,sec=content,label=数值前缀"`

	LowName string `json:"lowName,omitempty" ct:"text,maxlen=40,sec=content,label=下限字段名"`

	HighName string `json:"highName,omitempty" ct:"text,maxlen=40,sec=content,label=上限字段名"`

	TrackColor string `json:"trackColor,omitempty" ct:"color,maxlen=200,sec=style,label=轨道颜色"`

	FillColor string `json:"fillColor,omitempty" ct:"color,maxlen=200,sec=style,label=填充颜色"`

	HandleColor string `json:"handleColor,omitempty" ct:"color,maxlen=200,sec=style,label=滑块底色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 区间滑块为原子组件，不允许子节点", node.ID)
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
	if p.Low < p.Min || p.Low > p.Max {
		return fmt.Errorf("节点 %s: 下限 %d 超出范围 %d~%d", node.ID, p.Low, p.Min, p.Max)
	}
	if p.High < p.Min || p.High > p.Max {
		return fmt.Errorf("节点 %s: 上限 %d 超出范围 %d~%d", node.ID, p.High, p.Min, p.Max)
	}
	if p.Low > p.High {
		return fmt.Errorf("节点 %s: 下限 %d 不能大于上限 %d", node.ID, p.Low, p.High)
	}
	return nil
}

func stepOf(p *Props) int {
	if p.Step <= 0 {
		return 1
	}
	return p.Step
}

//go:embed rangeslider.css
var rangesliderCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"track":     orDefault(p.TrackColor, "var(--sky-c-surface-alt, rgba(0,0,0,0.05))"),
		"fill":      orDefault(p.FillColor, "var(--sky-c-primary, #2563eb)"),
		"handle_bg": orDefault(p.HandleColor, "var(--sky-c-surface, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, rangesliderCSS, vars); err != nil {
		panic(fmt.Sprintf("rangeslider 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed rangeslider.jet
var rangesliderTemplate string

//go:embed assets/enhance.js
var enhanceJS string
