// Package tabdial 实现档位旋钮。
package tabdial

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.tabdial"

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("tabdial", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initTabDial"},
		Feats:         []string{"data-tabdial"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是档位旋钮组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "档位旋钮",
		Hint:            "拖动切换档位，可联动指定区块内的页签",
		PaletteCategory: core.PaletteCategoryMarketing,
		PaletteIcon:     "component",
		DefaultProps:    map[string]any{"label": "选择档位", "prefix": "MODE", "hint": "拖动旋钮", "options": "一档|低速\n二档|中速\n三档|高速"},
		ContentKeys:     []string{"label", "prefix", "hint", "options"},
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
	Label    string             `json:"label,omitempty" ct:"text,maxlen=160,sec=content,label=旋钮名称" l10n:"plain"`
	Prefix   string             `json:"prefix,omitempty" ct:"text,maxlen=160,sec=content,label=编号前缀" l10n:"plain"`
	Hint     string             `json:"hint,omitempty" ct:"text,maxlen=160,sec=content,label=提示语" l10n:"plain"`
	Target   string             `json:"target,omitempty" ct:"text,maxlen=80,sec=content,label=页签所在区块锚点" l10n:"-"`
	Options  string             `json:"options,omitempty" ct:"textarea,maxlen=800,sec=content,label=每行一个档位，名称与说明用竖线分隔" l10n:"plain"`
	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

//go:embed tabdial.css
var componentCSS string

//go:embed tabdial.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func CompileCSS(id string, _ *Props, b *core.CSSBuckets) {
	if err := core.ApplyComponentCSS(b, "."+core.NodeClass(id), componentCSS); err != nil {
		core.ReportCSSCompileFailure("tabdial", err)
	}
}
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-tabdial"}, []string{"btn"}
}
func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "tabdial", CompileCSS, BuildView)
}

type Option struct{ Name, Detail string }
type View struct {
	Options []Option
	First   Option
}

func BuildView(p *Props) View {
	var v View
	for _, line := range strings.Split(p.Options, "\n") {
		name, detail, _ := strings.Cut(line, "|")
		if name = strings.TrimSpace(name); name != "" {
			v.Options = append(v.Options, Option{name, strings.TrimSpace(detail)})
		}
	}
	if len(v.Options) > 0 {
		v.First = v.Options[0]
	}
	return v
}

func validateExtra(p *Props, _ string) error {
	if strings.ContainsAny(p.Target, " #/?\t\n\r") {
		return fmt.Errorf("请填写区块锚点名称")
	}
	if strings.TrimSpace(p.Options) == "" {
		return fmt.Errorf("%w: 请添加档位", core.ErrIncompleteNode)
	}
	if n := len(BuildView(p).Options); n < 2 || n > 8 {
		return fmt.Errorf("旋钮需要 2 至 8 个档位")
	}
	return nil
}
