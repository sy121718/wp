package entityextraslot

import (
	_ "embed"
	"fmt"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

const Type = "core.entityExtraSlot"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("entityextraslot", entityExtraSlotTemplate)
}

// Component 实现单品附加区块槽位：从当前渲染实体上下文解析 extraBlockId 并内联展开对应全局区块。
type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:        Type,
		Category:    core.PaletteCategoryBasic,
		DisplayName: "单品附加区块槽位",
		Hint:        "自动渲染当前商品或文章挂载的附加全局区块",
	}
}

type Props struct {
	Field    string             `json:"field,omitempty" ct:"text,maxlen=64,sec=content,label=区块ID字段(留空自动匹配)" l10n:"-"`
	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func decodeProps(node *core.Node) (p Props, err error) {
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return p, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	return p, nil
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	if err := core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 单品附加区块槽位为叶子节点，不允许子节点", node.ID)
	}
	p, err := decodeProps(node)
	if err != nil {
		return err
	}
	if err := core.ValidateAdvanced(&p.Advanced, node.ID, ids); err != nil {
		return err
	}
	if err := core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	return nil
}

//go:embed entityextraslot.jet
var entityExtraSlotTemplate string

//go:embed entityextraslot.css
var entityExtraSlotCSS string
