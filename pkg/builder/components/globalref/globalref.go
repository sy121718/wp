package globalref

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.globalref"

const (
	maxOverrides     = 20
	maxOverrideValue = 2000
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("globalref", globalrefTemplate)
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &globalrefProps{} }

type globalrefProps struct {
	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
	BlockID  string             `json:"blockId" ct:"string,maxlen=64,sec=content,label=全局块 ID" l10n:"-"`

	// Variant 选择组件接口定义的变体 key；空表示不应用变体预设。
	Variant string `json:"variant,omitempty" ct:"text,maxlen=48,sec=content,label=组件变体" l10n:"-"`

	// Params 是实例参数覆盖：暴露属性名 → 值，叠加在变体默认值之上。
	Params map[string]string `json:"params,omitempty"`

	// Overrides 实例覆盖：块内原始节点 ID → 字段名 → 文本。
	// 渲染时只对目标组件 Translatable 白名单内的字段生效（jet.go applyOverrides）；
	// 编辑器据主块标注暴露合法覆盖点，reset = 删除对应条目。
	Overrides map[string]map[string]string `json:"overrides,omitempty"`
}

func decodeProps(node *core.Node) (p globalrefProps, err error) {
	p, err = core.DecodeProps[globalrefProps](node.Props)
	if err != nil {
		return p, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	return p, nil
}

func decode(node *core.Node) (p globalrefProps, err error) {
	p, err = decodeProps(node)
	if err != nil {
		return p, err
	}
	if strings.TrimSpace(p.BlockID) == "" {
		return p, fmt.Errorf("节点 %s: blockId 不能为空", node.ID)
	}
	return p, nil
}

func BlockIDOf(node *core.Node) (string, error) {
	p, err := decode(node)
	if err != nil {
		return "", err
	}
	return p.BlockID, nil
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	for _, child := range node.Children {
		if child == nil {
			continue
		}
		if err := core.ValidateNode(child, ids); err != nil {
			return err
		}
	}
	p, derr := decodeProps(node)
	if derr != nil {
		return derr
	}
	// 格式与长度问题保持普通错误；只有“尚未选择目标”才是未完成。
	if err = core.ValidateAdvanced(&p.Advanced, node.ID, ids); err != nil {
		return err
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if strings.TrimSpace(p.BlockID) == "" {
		return fmt.Errorf("%w: 节点 %s: 尚未选择全局块", core.ErrIncompleteNode, node.ID)
	}
	// 实例覆盖的形状边界：覆盖点数量与单值长度。字段是否可覆盖在渲染期按
	// 目标组件 Translatable 白名单裁决（这里拿不到块内容，不在静态校验猜）。
	if len(p.Overrides) > maxOverrides {
		return fmt.Errorf("节点 %s: 实例覆盖点超出上限 %d", node.ID, maxOverrides)
	}
	if strings.TrimSpace(p.Variant) != "" && len([]rune(p.Variant)) > 48 {
		return fmt.Errorf("节点 %s: 变体 key 超长（上限 48 字符）", node.ID)
	}
	if len(p.Params) > 32 {
		return fmt.Errorf("节点 %s: 实例参数超出上限 32", node.ID)
	}
	for name, value := range p.Params {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("节点 %s: 实例参数存在空属性名", node.ID)
		}
		if len([]rune(value)) > maxOverrideValue {
			return fmt.Errorf("节点 %s: 实例参数 %s 值超长（上限 %d 字符）", node.ID, name, maxOverrideValue)
		}
	}
	for id, fields := range p.Overrides {
		if strings.TrimSpace(id) == "" || len(fields) == 0 {
			return fmt.Errorf("节点 %s: 实例覆盖存在空目标或空字段表", node.ID)
		}
		if len(fields) > 10 {
			return fmt.Errorf("节点 %s: 单个覆盖点字段超出上限 10", node.ID)
		}
		for field, value := range fields {
			if strings.TrimSpace(field) == "" {
				return fmt.Errorf("节点 %s: 实例覆盖存在空字段名", node.ID)
			}
			if len([]rune(value)) > maxOverrideValue {
				return fmt.Errorf("节点 %s: 覆盖值超长（上限 %d 字符）", node.ID, maxOverrideValue)
			}
		}
	}
	return nil
}

//go:embed globalref.html
var globalrefTemplate string
