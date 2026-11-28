package loader

import (
	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	Self string

	Wrap bool

	Items []int

	Label string

	// AriaText 是编译语言下的 aria 文案；缺词时留空，由模板兜底。
	AriaText string
}

// TextKeyAria 是加载指示 aria-label 的界面词条 key（短 key、全 ASCII、无点、≤15 字符）。
const TextKeyAria = "loaderlabel"

// ApplyI18n 取当前编译语言的译文：Go 只给 key，不产出成品句；
// 词条未就绪时留空，由模板里的中文兜底接手。
func (v *View) ApplyI18n(text func(key, fallback string) string) {
	if v == nil || text == nil {
		return
	}
	// 取词器在缺词时会把 key 原样返回，裸 key 不能进 aria-label。
	if got := text(TextKeyAria, ""); got != TextKeyAria {
		v.AriaText = got
	}
}

type shapeSpec struct {
	variant string

	self string

	wrap bool

	items int
}

var shapes = []shapeSpec{
	{variant: VariantSpinner, self: "ring"},
	{variant: VariantDots, self: "dot", items: 3},
	{variant: VariantBars, self: "bar", items: 4},
	{variant: VariantPulse, self: "pulse"},
	{variant: VariantPlane, self: "plane"},
	{variant: VariantGrid, self: "grid", wrap: true, items: 9},
	{variant: VariantOrbit, self: "orbit"},
	{variant: VariantWave, self: "wave", wrap: true, items: 5},
	{variant: VariantBounce, self: "bounce", items: 3},
}

var shapeByVariant = buildShapeIndex(shapes)

func buildShapeIndex(list []shapeSpec) map[string]shapeSpec {
	m := make(map[string]shapeSpec, len(list))
	for _, s := range list {
		if _, dup := m[s.variant]; dup {
			panic("loader: 重复的形态: " + s.variant)
		}
		m[s.variant] = s
	}
	return m
}

func BuildView(p *Props) View {
	v := View{Label: p.Label}
	spec := shapeByVariant[effectiveVariant(p)]
	v.Self, v.Wrap = spec.self, spec.wrap
	if spec.items > 0 {
		v.Items = make([]int, spec.items)
	}
	return v
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "loader", CompileCSS, BuildView)
}
