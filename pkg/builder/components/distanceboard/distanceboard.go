// Package distanceboard 实现双点测距板。
package distanceboard

import (
	_ "embed"
	"fmt"
	"math"

	"go_wp/pkg/builder/core"
)

const Type = "core.distanceboard"

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("distanceboard", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initDistanceBoard"},
		Feats:         []string{"data-distanceboard"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是双点测距板组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "双点测距板",
		Hint:            "移动两个点并比较到参考点的距离",
		PaletteCategory: core.PaletteCategoryMarketing,
		PaletteIcon:     "component",
		DefaultProps:    map[string]any{"title": "俯视图", "reset": "恢复对称 ↺", "left": "L", "right": "R", "leftLabel": "左测量点", "rightLabel": "右测量点", "center": "中心", "unit": "cm", "difference": "相差", "equal": "左右等距", "hint": "拖动标记或用方向键移动", "span": 240},
		ContentKeys:     []string{"title", "reset", "left", "right", "leftLabel", "rightLabel", "center", "unit", "difference", "equal", "hint"},
		Cacheable:       true,
		ValidateExtra:   validateExtra,
	},
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }
func (c *Component) Validate(n *core.Node, ids map[string]bool) error {
	return Widget.Validate(n, ids)
}
func (c *Component) Palette() core.PaletteMeta { return Widget.Palette() }

type Props struct {
	Title      string             `json:"title,omitempty" ct:"text,maxlen=160,sec=content,label=标题" l10n:"plain"`
	Reset      string             `json:"reset,omitempty" ct:"text,maxlen=160,sec=content,label=重置按钮" l10n:"plain"`
	Left       string             `json:"left,omitempty" ct:"text,maxlen=160,sec=content,label=左标记" l10n:"plain"`
	Right      string             `json:"right,omitempty" ct:"text,maxlen=160,sec=content,label=右标记" l10n:"plain"`
	LeftLabel  string             `json:"leftLabel,omitempty" ct:"text,maxlen=160,sec=content,label=左标记名称" l10n:"plain"`
	RightLabel string             `json:"rightLabel,omitempty" ct:"text,maxlen=160,sec=content,label=右标记名称" l10n:"plain"`
	Center     string             `json:"center,omitempty" ct:"text,maxlen=160,sec=content,label=参考点" l10n:"plain"`
	Unit       string             `json:"unit,omitempty" ct:"text,maxlen=160,sec=content,label=计量单位" l10n:"plain"`
	Difference string             `json:"difference,omitempty" ct:"text,maxlen=160,sec=content,label=差值提示" l10n:"plain"`
	Equal      string             `json:"equal,omitempty" ct:"text,maxlen=160,sec=content,label=等距提示" l10n:"plain"`
	Hint       string             `json:"hint,omitempty" ct:"text,maxlen=160,sec=content,label=操作说明" l10n:"plain"`
	Span       int                `json:"span,omitempty" ct:"int,min=3,max=10000,sec=content,label=图面宽度"`
	Advanced   core.AdvancedProps `json:"advanced" ct:"group"`
}

//go:embed distanceboard.css
var componentCSS string

//go:embed distanceboard.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func CompileCSS(id string, _ *Props, b *core.CSSBuckets) {
	if err := core.ApplyComponentCSS(b, "."+core.NodeClass(id), componentCSS); err != nil {
		core.ReportCSSCompileFailure("distanceboard", err)
	}
}
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-distanceboard"}, []string{"btn"}
}
func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "distanceboard", CompileCSS, BuildView)
}

type View struct{ Span, Distance int }

func BuildView(p *Props) View {
	span := p.Span
	if span == 0 {
		span = 240
	}
	return View{span, int(math.Round(math.Hypot(60, 104) * float64(span) / 240))}
}
func validateExtra(p *Props, _ string) error {
	if p.Span != 0 && (p.Span < 3 || p.Span > 10000) {
		return fmt.Errorf("测距板宽度超出范围")
	}
	return nil
}
