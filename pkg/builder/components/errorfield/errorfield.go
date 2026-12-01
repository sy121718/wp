// Package errorfield 实现错误提示输入框：校验失败时字段左右震动。
//
// 语料来源 Motion Prompt #1-037（Shake on error）：输入错误时字段左右震动，
// 同时给出错误文案。震动是纯 CSS 关键帧。
package errorfield

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.errorfield"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("errorfield", errorfieldTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label", "error", "placeholder"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"label": "邮箱", "inputType": "email",
			"error": "请输入有效的邮箱地址", "showError": true,
		},
		DisplayName: "错误提示输入", Hint: "错误时震动",
	}
}

type Props struct {
	Label string `json:"label,omitempty" ct:"text,maxlen=40,sec=content,label=标签"`

	Placeholder string `json:"placeholder,omitempty" ct:"text,maxlen=60,sec=content,label=占位提示"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=字段名"`

	InputType string `json:"inputType,omitempty" ct:"select,text=文本,email=邮箱,password=密码,tel=电话,url=网址,default=text,sec=content,label=输入类型"`

	Error string `json:"error,omitempty" ct:"text,maxlen=120,sec=content,label=错误文案"`

	// ShowError 让作者在画布上看到错误态（真校验由宿主页面接）。
	ShowError bool `json:"showError,omitempty" ct:"bool,sec=content,label=显示错误态"`

	ErrorColor string `json:"errorColor,omitempty" ct:"color,maxlen=200,sec=style,label=错误颜色"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=文字颜色"`

	BoxBg string `json:"boxBg,omitempty" ct:"color,maxlen=200,sec=style,label=输入框底色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 错误提示输入为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("%w: 节点 %s: 错误提示输入需要标签", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

//go:embed errorfield.css
var errorfieldCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"err":        orDefault(p.ErrorColor, "var(--sky-c-danger, #dc2626)"),
		"text_color": orDefault(p.TextColor, "var(--sky-c-text, #111827)"),
		"box_bg":     orDefault(p.BoxBg, "var(--sky-c-surface, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, errorfieldCSS, vars); err != nil {
		panic(fmt.Sprintf("errorfield 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed errorfield.jet
var errorfieldTemplate string
