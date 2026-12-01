// Package emptystate 实现空状态：没有内容时展示引导界面。
//
// 语料来源 Motion Prompt #1-053（Empty state）：图标 + 标题 + 说明 + 可选行动按钮。
// 按项目规则，空态只留标题，不写行为说明文案（用户记忆 ui-no-explanatory-copy）。
package emptystate

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.emptystate"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("emptystate", emptystateTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"title", "actionText"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"title": "暂无内容", "icon": "inbox"},
		DisplayName:  "空状态", Hint: "无内容时的引导",
	}
}

type Props struct {
	Title string `json:"title,omitempty" ct:"text,maxlen=60,sec=content,label=标题"`

	Icon string `json:"icon,omitempty" ct:"icon,sec=content,label=图标"`

	ActionText string `json:"actionText,omitempty" ct:"text,maxlen=20,sec=content,label=按钮文字"`

	ActionURL string `json:"actionUrl,omitempty" ct:"text,maxlen=500,sec=content,label=按钮链接"`

	IconSize int `json:"iconSize,omitempty" ct:"int,min=24,max=120,sec=style,label=图标尺寸(px)"`

	IconColor string `json:"iconColor,omitempty" ct:"color,maxlen=200,sec=style,label=图标颜色"`

	TitleColor string `json:"titleColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色"`

	ActionColor string `json:"actionColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮颜色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 空状态为原子组件，不允许子节点", node.ID)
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
	if strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("%w: 节点 %s: 空状态需要标题", core.ErrIncompleteNode, node.ID)
	}
	if u := strings.TrimSpace(p.ActionURL); u != "" && !core.IsSafeURL(u) {
		return fmt.Errorf("节点 %s: 按钮链接含危险协议: %q", node.ID, u)
	}
	return nil
}

func iconSize(p *Props) int {
	if p.IconSize <= 0 {
		return 48
	}
	if p.IconSize < 24 {
		return 24
	}
	if p.IconSize > 120 {
		return 120
	}
	return p.IconSize
}

//go:embed emptystate.css
var emptystateCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"icon_size":    fmt.Sprintf("%dpx", iconSize(p)),
		"icon_color":   orDefault(p.IconColor, "var(--sky-c-text-mute, #6b7280)"),
		"title_color":  orDefault(p.TitleColor, "var(--sky-c-text, #111827)"),
		"action_color": orDefault(p.ActionColor, "var(--sky-c-primary, #2563eb)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, emptystateCSS, vars); err != nil {
		panic(fmt.Sprintf("emptystate 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed emptystate.jet
var emptystateTemplate string
