// Package magneticoptions 实现磁力选项：圆形选项，选中项放大并推开邻居，
// 整组朝指针微微倾靠。
//
// 语料来源 Motion Prompt #1-243（Magnetic options）：被选中放大、周围让位、
// 整组朝指针倾靠。推挤用纯 CSS，倾靠需要读指针位置，是唯一的 JS 部分。
package magneticoptions

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.magneticoptions"

const maxItems = 12

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("magneticoptions", magneticoptionsTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initMagneticOptions"}, Feats: []string{"data-magnetic-options"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"activeIndex": 1,
			"items": []any{
				map[string]any{"label": "基础"},
				map[string]any{"label": "进阶"},
				map[string]any{"label": "专业"},
			},
		},
		DisplayName: "磁力选项", Hint: "选中放大并推开邻居",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items", Field: "label", Noun: "选项", Label: "名称", AddText: "+ 添加选项",
		Extra: []core.RepeaterExtra{
			{Key: "icon", Label: "图标", Kind: "icon"},
			{Key: "value", Label: "提交值", Kind: "text"},
		},
		Plain: true,
	}
}

type Item struct {
	Label string `json:"label,omitempty"`
	Value string `json:"value,omitempty" ct:"text,maxlen=60,sec=content,label=提交值"`
	Icon  string `json:"icon,omitempty" ct:"icon,sec=content,label=图标"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	ActiveIndex int `json:"activeIndex,omitempty" ct:"int,min=0,max=11,sec=content,label=默认选中"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	Diameter int `json:"diameter,omitempty" ct:"int,min=40,max=160,sec=style,label=选项直径(px)"`

	Gap int `json:"gap,omitempty" ct:"int,min=0,max=60,sec=style,label=间距(px)"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中颜色"`

	ItemBg string `json:"itemBg,omitempty" ct:"color,maxlen=200,sec=style,label=选项底色"`

	ItemText string `json:"itemText,omitempty" ct:"color,maxlen=200,sec=style,label=选项文字色"`

	Tilt bool `json:"tilt,omitempty" ct:"bool,sec=motion,label=朝指针倾靠"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 磁力选项为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("%w: 节点 %s: 磁力选项至少需要一个选项", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("节点 %s: 选项最多 %d 个", node.ID, maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个选项缺少名称", node.ID, i+1)
		}
	}
	return nil
}

func diameterOf(p *Props) int {
	if p.Diameter <= 0 {
		return 76
	}
	if p.Diameter < 40 {
		return 40
	}
	if p.Diameter > 160 {
		return 160
	}
	return p.Diameter
}

func activeIndex(p *Props) int {
	if p.ActiveIndex < 0 {
		return 0
	}
	if len(p.Items) == 0 {
		return 0
	}
	if p.ActiveIndex >= len(p.Items) {
		return len(p.Items) - 1
	}
	return p.ActiveIndex
}

//go:embed magneticoptions.css
var magneticoptionsCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"diameter":  fmt.Sprintf("%dpx", diameterOf(p)),
		"gap":       fmt.Sprintf("%dpx", p.Gap),
		"active":    orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"item_bg":   orDefault(p.ItemBg, "var(--sky-c-surface, #fff)"),
		"item_text": orDefault(p.ItemText, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, magneticoptionsCSS, vars); err != nil {
		panic(fmt.Sprintf("magneticoptions 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed magneticoptions.jet
var magneticoptionsTemplate string

//go:embed assets/enhance.js
var enhanceJS string
