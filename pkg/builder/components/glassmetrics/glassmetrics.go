// Package glassmetrics 实现流体玻璃指标卡组件：磨砂折射层、指针镜面高光追踪与 3D 微倾。
//
// 视觉概念借鉴自 Apache-2.0 协议的 Fluid Glass，全部实现按 go_wp 架构独立重写。
package glassmetrics

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.glassmetrics"

const maxItems = 8

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-gm-title", "value": "sky-gm-value", "caption": "sky-gm-caption"})
	core.RegisterTemplate("glassmetrics", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initGlassMetrics"},
		Feats:         []string{"data-glassmetrics"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

type component struct{ core.Atom[Props] }

func (component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		Type:     Type,
		AlignKey: "items",
		Field:    "title",
		Noun:     "指标卡",
		Label:    "标题",
		AddText:  "+ 添加指标卡",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "value", Label: "数值", Kind: "text"},
			{Key: "delta", Label: "变化量", Kind: "text"},
			{
				Key:   "tone",
				Label: "趋势色",
				Kind:  "select",
				Options: []core.RepeaterOption{
					{Value: "up", Label: "上升"},
					{Value: "down", Label: "下降"},
					{Value: "neutral", Label: "中性"},
				},
			},
			{Key: "caption", Label: "补充说明", Kind: "text"},
		},
	}
}

// Widget 是流体玻璃指标卡组件契约。
var Widget = component{
	Atom: core.Atom[Props]{
		Spec: core.AtomSpec[Props]{
			TypeName:        Type,
			DisplayName:     "流体玻璃指标卡",
			Hint:            "指针光影与磨砂玻璃数据卡",
			PaletteCategory: core.PaletteCategoryMarketing,
			PaletteIcon:     "component",
			PaletteKeywords: []string{"玻璃", "磨砂", "指标", "数据卡", "glass", "metrics", "kpi"},
			DefaultProps: map[string]any{
				"items": []any{
					map[string]any{"title": "首屏交互响应", "value": "18ms", "delta": "-34%", "tone": "up", "caption": "较上季度显著优化"},
					map[string]any{"title": "静态产物命中", "value": "99.94%", "delta": "+1.8%", "tone": "up", "caption": "边缘节点直接返回"},
					map[string]any{"title": "动效稳定帧率", "value": "60 fps", "delta": "零抖动", "tone": "neutral", "caption": "仅合成层变换"},
				},
				"columns": 3,
				"blur":    16,
			},
			ContentKeys:   []string{"items"},
			Cacheable:     true,
			ValidateExtra: validateExtra,
		},
	},
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Title string `json:"title,omitempty" ct:"text,maxlen=60,sec=content,label=标题" l10n:"plain"`

	Value string `json:"value,omitempty" ct:"text,maxlen=40,sec=content,label=数值" l10n:"-"`

	Delta string `json:"delta,omitempty" ct:"text,maxlen=30,sec=content,label=变化量" l10n:"plain"`

	Tone string `json:"tone,omitempty" ct:"select,up=上升,down=下降,neutral=中性,default=up,sec=content,label=趋势方向" l10n:"-"`

	Caption string `json:"caption,omitempty" ct:"text,maxlen=100,sec=content,label=补充说明" l10n:"plain"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Columns int `json:"columns,omitempty" ct:"int,min=1,max=4,sec=layout,label=桌面列数"`

	Blur int `json:"blur,omitempty" ct:"int,min=0,max=40,sec=style,label=磨砂模糊(px)"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=光晕主色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 流体玻璃指标卡至少需要 1 张卡片", core.ErrIncompleteNode)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("流体玻璃指标卡最多 %d 张卡片", maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Title) == "" && strings.TrimSpace(it.Value) == "" {
			return fmt.Errorf("第 %d 张卡片缺少标题或数值", i+1)
		}
		switch strings.TrimSpace(it.Tone) {
		case "", "up", "down", "neutral":
		default:
			return fmt.Errorf("第 %d 张卡片趋势方向 %q 无效", i+1, it.Tone)
		}
	}
	return nil
}

//go:embed glassmetrics.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	cols := p.Columns
	if cols <= 0 {
		cols = 3
	} else if cols > 4 {
		cols = 4
	}
	blur := p.Blur
	if blur < 0 {
		blur = 0
	} else if blur > 40 {
		blur = 40
	}
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #2563eb)"
	}

	vars := map[string]string{
		"cols":   strconv.Itoa(cols),
		"blur":   strconv.Itoa(blur) + "px",
		"accent": accent,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("glassmetrics", err)
	}
}

//go:embed glassmetrics.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
