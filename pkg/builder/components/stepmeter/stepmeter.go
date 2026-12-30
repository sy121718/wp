// Package stepmeter 实现 步骤演示器 组件（core.Atom[P] 契约：Props 解码/子节点禁用/Advanced 校验统一由 Atom 处理）。
package stepmeter

import (
	_ "embed"
	"fmt"
	"regexp"

	"go_wp/pkg/builder/core"
)

const Type = "core.stepmeter"

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("stepmeter", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initStepmeter"},
		Feats:         []string{"data-stepmeter"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是组件契约：Props 的 l10n/ct 标签即字段元数据唯一来源。
var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "步骤演示器",
		Hint:            "可点击步骤、累计刻度与进度演示",
		PaletteCategory: core.PaletteCategoryBasic,
		PaletteIcon:     "component",
		DefaultProps: map[string]any{
			"steps": []any{map[string]any{"label": "准备", "value": 20}, map[string]any{"label": "进行", "value": 65}, map[string]any{"label": "完成", "value": 100}},
			"unit":  "%",
		},
		ContentKeys:   []string{"steps", "unit"},
		ValidateExtra: validateExtra,
	},
}}

type Component struct{ core.Atom[Props] }

func (*Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{AlignKey: "steps", Field: "label", Noun: "步骤", Label: "步骤名", AddText: "+ 添加步骤", Plain: true, Extra: []core.RepeaterExtra{
		{Key: "value", Label: "累计读数", Kind: "number"}, {Key: "desc", Label: "操作说明", Kind: "text"},
		{Key: "fill", Label: "本步填充颜色", Kind: "color"},
	}}
}

type Step struct {
	ID    string  `json:"id,omitempty" l10n:"-"`
	Label string  `json:"label" l10n:"plain"`
	Desc  string  `json:"desc,omitempty" l10n:"plain"`
	Value float64 `json:"value"`
	Fill  string  `json:"fill,omitempty" l10n:"-"`
}
type Props struct {
	Steps    []Step             `json:"steps"`
	Unit     string             `json:"unit,omitempty" ct:"text,maxlen=16,sec=content,label=读数单位" l10n:"plain"`
	Accent   string             `json:"accent,omitempty" ct:"color,maxlen=200,sec=style,label=高亮色" l10n:"-"`
	Shape    string             `json:"shape,omitempty" ct:"select,bar=进度条,cup=液位杯,default=bar,sec=style,label=读数样式" l10n:"-"`
	SyncTabs bool               `json:"syncTabs,omitempty" ct:"bool,sec=content,label=同步相邻分支中的同序页签"`
	SyncBars bool               `json:"syncBars,omitempty" ct:"bool,sec=content,label=同步高亮前一个区块中的条形图"`
	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var fillPattern = regexp.MustCompile(`^#(?:[0-9A-Fa-f]{3}|[0-9A-Fa-f]{6}|[0-9A-Fa-f]{8})$`)

func validateExtra(p *Props, _ string) error {
	if len(p.Steps) == 0 {
		return fmt.Errorf("%w: 请添加步骤", core.ErrIncompleteNode)
	}
	if len(p.Steps) > 16 {
		return fmt.Errorf("步骤数量应为 1 至 16")
	}
	if p.Shape != "" && p.Shape != "bar" && p.Shape != "cup" {
		return fmt.Errorf("未知进度样式")
	}
	for i, s := range p.Steps {
		if s.Fill != "" && !fillPattern.MatchString(s.Fill) {
			return fmt.Errorf("步骤 %d 的填充色应使用十六进制色值", i+1)
		}
		if len([]rune(s.Label)) > 100 || len([]rune(s.Desc)) > 500 || s.Value < 0 || s.Value > 1e9 || i > 0 && s.Value < p.Steps[i-1].Value {
			return fmt.Errorf("步骤 %d 的文案过长或累计读数无效", i+1)
		}
	}
	return nil
}

//go:embed stepmeter.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, map[string]string{"accent": core.ResolvePaletteColor("", p.Accent)}); err != nil {
		core.ReportCSSCompileFailure("stepmeter", err)
	}
}

//go:embed stepmeter.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
