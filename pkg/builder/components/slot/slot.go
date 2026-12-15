package slot

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.slot"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("slot", slotTemplate)
}

type Props struct {
	Name string `json:"name,omitempty" ct:"string,maxlen=64,sec=content,label=插槽名称" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type View struct {
	Name string
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "插槽",
		Hint:            "全局块子插槽占位",
		PaletteCategory: core.PaletteCategoryLayout,
		PaletteIcon:     "layout",
		DefaultProps:    map[string]any{"name": "default"},
		ContentKeys:     []string{"name"},
	},
}

type Component struct{}

func (c *Component) Type() string              { return Type }
func (c *Component) PropsSpec() any            { return &Props{} }
func (c *Component) Translatable() []string    { return nil }
func (c *Component) Palette() core.PaletteMeta { return Widget.Palette() }
func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	return Widget.Validate(node, ids)
}
func (c *Component) CollectionProp() string                                 { return "" }
func (c *Component) FieldBindings(node *core.Node) ([]core.FieldRef, error) { return nil, nil }

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "slot", nil, func(p *Props) View {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = "default"
		}
		return View{Name: name}
	})
}

// Expand 在 globalref 展开全局块时提供插槽占位节点识别。
func NameOf(node *core.Node) (string, bool, error) {
	if node == nil || node.Type != Type {
		return "", false, nil
	}
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return "", true, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = "default"
	}
	return name, true, nil
}

//go:embed slot.jet
var slotTemplate string
