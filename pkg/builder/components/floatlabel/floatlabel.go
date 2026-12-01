// Package floatlabel 实现浮动标签输入框：聚焦时标签缩小上浮。
//
// 语料来源 Motion Prompt #1-033（Floating label input）：聚焦或已填值时标签
// 上浮成小字，纯 CSS 用 :placeholder-shown 判断，零 JS。
package floatlabel

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.floatlabel"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("floatlabel", floatlabelTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label", "placeholder"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"label": "邮箱", "inputType": "email"},
		DisplayName:  "浮动标签输入", Hint: "标签上浮的输入框",
	}
}

type Props struct {
	Label string `json:"label,omitempty" ct:"text,maxlen=40,sec=content,label=标签"`

	Placeholder string `json:"placeholder,omitempty" ct:"text,maxlen=60,sec=content,label=占位提示"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=字段名"`

	InputType string `json:"inputType,omitempty" ct:"select,text=文本,email=邮箱,password=密码,tel=电话,url=网址,search=搜索,default=text,sec=content,label=输入类型"`

	Required bool `json:"required,omitempty" ct:"bool,sec=content,label=必填"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=聚焦色"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=文字颜色"`

	BoxBg string `json:"boxBg,omitempty" ct:"color,maxlen=200,sec=style,label=输入框底色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 浮动标签输入为原子组件，不允许子节点", node.ID)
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
	if strings.TrimSpace(p.Label) == "" {
		return fmt.Errorf("%w: 节点 %s: 浮动标签输入需要标签", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

//go:embed floatlabel.css
var floatlabelCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"active":     orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"text_color": orDefault(p.TextColor, "var(--sky-c-text, #111827)"),
		"box_bg":     orDefault(p.BoxBg, "var(--sky-c-surface, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, floatlabelCSS, vars); err != nil {
		panic(fmt.Sprintf("floatlabel 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed floatlabel.jet
var floatlabelTemplate string
