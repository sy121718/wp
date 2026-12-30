// Package imagelens 实现图片放大镜。
package imagelens

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.imagelens"

//go:embed imagelens.html
var componentTemplate string

//go:embed imagelens.css
var componentCSS string

//go:embed assets/enhance.js
var enhanceJS string

func (View) DeclareFeatures() ([]string, []string) { return []string{"data-image-lens"}, nil }

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("imagelens", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{Fns: []string{"initImageLens"}, Feats: []string{"data-image-lens"}, Source: enhanceJS, DeferViewport: true})
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "imagelens", CompileCSS, BuildView)
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), componentCSS, nil); err != nil {
		core.ReportCSSCompileFailure("imagelens", err)
	}
}

var Widget = core.Atom[Props]{Spec: core.AtomSpec[Props]{
	TypeName: Type, DisplayName: "图片放大镜", Hint: "用触摸、指针或方向键查看局部细节", PaletteCategory: core.PaletteCategoryMarketing, PaletteIcon: "component",
	Cacheable:     true,
	ValidateExtra: validateExtra,
	DefaultProps:  map[string]any{"src": "/static/img/compare-after.svg", "zoom": 250, "hint": "轻点、移动或按方向键查看细节"},
	ContentKeys:   []string{"src", "hint"},
}}

type Props struct {
	Src      string             `json:"src,omitempty" ct:"media,sec=content,label=细节图片" l10n:"-"`
	Alt      string             `json:"alt,omitempty" ct:"text,maxlen=200,sec=content,label=图片描述" l10n:"plain"`
	Hint     string             `json:"hint,omitempty" ct:"text,maxlen=120,sec=content,label=操作说明" l10n:"plain"`
	Zoom     int                `json:"zoom,omitempty" ct:"slider,min=150,max=500,step=10,unit=%,sec=style,label=放大比例"`
	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type View Props

func BuildView(p *Props) View {
	v := View(*p)
	if v.Zoom == 0 {
		v.Zoom = 250
	}
	if !core.IsSafeMediaURL(v.Src) {
		v.Src = ""
	}
	return v
}

func validateExtra(p *Props, _ string) error {
	if strings.TrimSpace(p.Src) == "" {
		return fmt.Errorf("%w: 请选择细节图片", core.ErrIncompleteNode)
	}
	if !core.IsSafeMediaURL(p.Src) {
		return fmt.Errorf("细节图片地址不可用")
	}
	return nil
}
