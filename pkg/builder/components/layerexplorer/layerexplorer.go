// Package layerexplorer 实现分层拆解图。
package layerexplorer

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.layerexplorer"

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("layerexplorer", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initLayerExplorer"},
		Feats:         []string{"data-layerexplorer"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是分层拆解图组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "分层拆解图",
		Hint:            "拖动滑块观察四层结构，可替换透明部件图",
		PaletteCategory: core.PaletteCategoryMarketing,
		PaletteIcon:     "component",
		DefaultProps:    map[string]any{"kicker": "SECTION　 /　 01–04", "title": "层次结构", "description": "滑动查看各层构成", "hint": "结构示意", "label": "展开程度", "alt": "四层结构示意", "closed": "合拢", "open": "分解", "spread": 68, "name1": "01 层", "name2": "02 层", "name3": "03 层", "name4": "04 层"},
		ContentKeys:     []string{"kicker", "title", "description", "hint", "label", "alt", "closed", "open", "name1", "name2", "name3", "name4"},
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
	Kicker      string             `json:"kicker,omitempty" ct:"text,maxlen=160,sec=content,label=眉标题" l10n:"plain"`
	Title       string             `json:"title,omitempty" ct:"text,maxlen=160,sec=content,label=标题" l10n:"plain"`
	Description string             `json:"description,omitempty" ct:"text,maxlen=160,sec=content,label=说明" l10n:"plain"`
	Hint        string             `json:"hint,omitempty" ct:"text,maxlen=160,sec=content,label=图注" l10n:"plain"`
	Label       string             `json:"label,omitempty" ct:"text,maxlen=160,sec=content,label=滑块名称" l10n:"plain"`
	Alt         string             `json:"alt,omitempty" ct:"text,maxlen=160,sec=content,label=图像说明" l10n:"plain"`
	Closed      string             `json:"closed,omitempty" ct:"text,maxlen=160,sec=content,label=收拢端文字" l10n:"plain"`
	Open        string             `json:"open,omitempty" ct:"text,maxlen=160,sec=content,label=展开端文字" l10n:"plain"`
	Spread      int                `json:"spread,omitempty" ct:"slider,min=0,max=100,step=1,sec=content,label=初始展开程度"`
	Name1       string             `json:"name1,omitempty" ct:"text,maxlen=160,sec=content,label=第1层名称" l10n:"plain"`
	Image1      string             `json:"image1,omitempty" ct:"media,sec=content,label=第1层图片（留空使用内置图形）" l10n:"-"`
	Name2       string             `json:"name2,omitempty" ct:"text,maxlen=160,sec=content,label=第2层名称" l10n:"plain"`
	Image2      string             `json:"image2,omitempty" ct:"media,sec=content,label=第2层图片（留空使用内置图形）" l10n:"-"`
	Name3       string             `json:"name3,omitempty" ct:"text,maxlen=160,sec=content,label=第3层名称" l10n:"plain"`
	Image3      string             `json:"image3,omitempty" ct:"media,sec=content,label=第3层图片（留空使用内置图形）" l10n:"-"`
	Name4       string             `json:"name4,omitempty" ct:"text,maxlen=160,sec=content,label=第4层名称" l10n:"plain"`
	Image4      string             `json:"image4,omitempty" ct:"media,sec=content,label=第4层图片（留空使用内置图形）" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

//go:embed layerexplorer.css
var componentCSS string

//go:embed layerexplorer.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func CompileCSS(id string, _ *Props, b *core.CSSBuckets) {
	if err := core.ApplyComponentCSS(b, "."+core.NodeClass(id), componentCSS); err != nil {
		core.ReportCSSCompileFailure("layerexplorer", err)
	}
}
func (v View) DeclareFeatures() (attrs, classes []string) { return []string{"data-layerexplorer"}, nil }
func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "layerexplorer", CompileCSS, func(p *Props) View { return BuildView(ctx.DOMID(node.ID), p) })
}

type View struct {
	InstanceID string
	Offsets    [4]float64
	Opacity    float64
}

func BuildView(instanceID string, p *Props) View {
	spread := float64(p.Spread)
	v := View{InstanceID: instanceID, Opacity: min(1, max(0, (spread-40)/20))}
	for i := range v.Offsets {
		v.Offsets[i] = 309 + (float64(i)-1.5)*(28+spread*1.15)
	}
	return v
}
func validateExtra(p *Props, _ string) error {
	for _, src := range []string{p.Image1, p.Image2, p.Image3, p.Image4} {
		if strings.TrimSpace(src) != "" && !core.IsSafeMediaURL(src) {
			return fmt.Errorf("拆解图部件图片地址无效")
		}
	}
	if p.Spread < 0 || p.Spread > 100 {
		return fmt.Errorf("展开程度超出范围")
	}
	return nil
}
