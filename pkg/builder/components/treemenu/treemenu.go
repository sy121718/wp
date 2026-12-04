// Package treemenu 实现树状菜单：菜单项用枝杈线连到主干，可展开子枝。
//
// 语料来源 Motion Prompt #1-050（Tree menu）：枝杈线连接、展开时长出子枝、
// 选中时点亮路径。用 details/summary 嵌套做层级的原生开合。
package treemenu

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.treemenu"

const (
	maxTop      = 10
	maxChildren = 8
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("treemenu", treemenuTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"items": []any{
				map[string]any{"label": "产品", "children": []any{
					map[string]any{"label": "手机", "url": "#"},
					map[string]any{"label": "配件", "url": "#"},
				}},
				map[string]any{"label": "关于我们", "url": "#"},
			},
		},
		DisplayName: "树状菜单", Hint: "可展开层级导航",
	}
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`
	URL   string `json:"url,omitempty" ct:"text,maxlen=500,sec=content,label=链接" l10n:"-"`
	// Children 是子菜单项；非空时该项变成可展开的枝。
	Children []Item `json:"children,omitempty"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	// ActiveText 是当前项的标签（按文字匹配点亮路径），空表示不高亮。
	ActiveText string `json:"activeText,omitempty" ct:"text,maxlen=40,sec=content,label=当前项文字" l10n:"-"`

	LineColor string `json:"lineColor,omitempty" ct:"color,maxlen=200,sec=style,label=枝杈线颜色" l10n:"-"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=当前项颜色" l10n:"-"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=菜单文字色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 树状菜单为原子组件，不允许子节点", node.ID)
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 节点 %s: 树状菜单至少需要一项", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxTop {
		return fmt.Errorf("节点 %s: 顶层项最多 %d 个", node.ID, maxTop)
	}
	if err = validateItems(node.ID, p.Items, "顶层", 1); err != nil {
		return err
	}
	return nil
}

func validateItems(nodeID string, items []Item, where string, depth int) error {
	for i, it := range items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("节点 %s: %s第 %d 项缺少名称", nodeID, where, i+1)
		}
		if u := strings.TrimSpace(it.URL); u != "" && !core.IsSafeURL(u) {
			return fmt.Errorf("节点 %s: %s第 %d 项链接含危险协议", nodeID, where, i+1)
		}
		if len(it.Children) > 0 {
			if depth >= 3 {
				return fmt.Errorf("节点 %s: 树层级最多 3 层", nodeID)
			}
			if len(it.Children) > maxChildren {
				return fmt.Errorf("节点 %s: 每项子菜单最多 %d 个", nodeID, maxChildren)
			}
			if err := validateItems(nodeID, it.Children, fmt.Sprintf("%s第 %d 项的子项", where, i+1), depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

//go:embed treemenu.css
var treemenuCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"line":   orDefault(p.LineColor, "var(--sky-c-border, #e5e7eb)"),
		"active": orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"text":   orDefault(p.TextColor, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, treemenuCSS, vars); err != nil {
		panic(fmt.Sprintf("treemenu 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed treemenu.jet
var treemenuTemplate string
