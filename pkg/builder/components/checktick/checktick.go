// Package checktick 实现勾选框：点击时方框弹一下，勾像笔画出来。
//
// 语料来源 Motion Prompt #1-038（Checkbox tick）：勾用 stroke-dashoffset
// 画出来。原生 checkbox 做语义与表单基座，视觉层纯 CSS。
package checktick

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.checktick"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("checktick", checktickTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"label": "同意条款", "checked": true},
		DisplayName:  "勾选框", Hint: "打勾动画",
	}
}

type Props struct {
	Label string `json:"label,omitempty" ct:"text,maxlen=60,sec=content,label=标签"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	Value string `json:"value,omitempty" ct:"text,maxlen=40,sec=content,label=提交值"`

	Checked bool `json:"checked,omitempty" ct:"bool,sec=content,label=默认勾选"`

	Size int `json:"size,omitempty" ct:"int,min=14,max=40,sec=style,label=尺寸(px)"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=勾选颜色"`

	LabelColor string `json:"labelColor,omitempty" ct:"color,maxlen=200,sec=style,label=标签颜色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 勾选框为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("%w: 节点 %s: 勾选框需要标签", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

func sizeOf(p *Props) int {
	if p.Size <= 0 {
		return 20
	}
	if p.Size < 14 {
		return 14
	}
	if p.Size > 40 {
		return 40
	}
	return p.Size
}

//go:embed checktick.css
var checktickCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"size":        fmt.Sprintf("%dpx", sizeOf(p)),
		"active":      orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"label_color": orDefault(p.LabelColor, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, checktickCSS, vars); err != nil {
		panic(fmt.Sprintf("checktick 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed checktick.jet
var checktickTemplate string
