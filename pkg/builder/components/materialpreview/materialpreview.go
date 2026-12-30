// Package materialpreview 实现配色示意。
package materialpreview

import (
	_ "embed"

	"go_wp/pkg/builder/core"
)

const Type = "core.materialpreview"

//go:embed materialpreview.html
var componentTemplate string

//go:embed materialpreview.css
var componentCSS string

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("materialpreview", componentTemplate)
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "materialpreview", CompileCSS, BuildView)
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), componentCSS, nil); err != nil {
		core.ReportCSSCompileFailure("materialpreview", err)
	}
}

var Widget = core.Atom[Props]{Spec: core.AtomSpec[Props]{
	TypeName: Type, DisplayName: "配色示意", Hint: "以三色样板或线稿演示材质搭配", PaletteCategory: core.PaletteCategoryMarketing, PaletteIcon: "component",
	Cacheable:    true,
	DefaultProps: map[string]any{"shape": "swatches", "primary": "#d4a973", "secondary": "#bb8b59", "accent": "#e8d3ad", "caption": "配色示意"},
	ContentKeys:  []string{"caption"},
}}

type Props struct {
	Shape     string             `json:"shape,omitempty" ct:"select,swatches=三色样板,chair=休闲椅,default=swatches,sec=content,label=示意图形" l10n:"-"`
	Caption   string             `json:"caption,omitempty" ct:"text,maxlen=160,sec=content,label=搭配说明" l10n:"plain"`
	Primary   string             `json:"primary,omitempty" ct:"color,maxlen=200,sec=style,label=主色" l10n:"-"`
	Secondary string             `json:"secondary,omitempty" ct:"color,maxlen=200,sec=style,label=辅助色" l10n:"-"`
	Accent    string             `json:"accent,omitempty" ct:"color,maxlen=200,sec=style,label=点缀色" l10n:"-"`
	Advanced  core.AdvancedProps `json:"advanced" ct:"group"`
}

func BuildView(p *Props) Props { return *p }
