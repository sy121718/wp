// Package dragsort 实现拖拽排序：可拖拽重排的列表。
//
// 语料来源 Motion Prompt #1-028（Drag to sort）：按住拖动时其他项让位，
// 松手落到新位置。用 pointer 事件实现，支持触屏与键盘。
package dragsort

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.dragsort"

const maxItems = 30

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("dragsort", dragsortTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initDragSorts"}, Feats: []string{"data-dragsort"}, Source: enhanceJS,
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
			"items": []any{
				map[string]any{"label": "第一项"},
				map[string]any{"label": "第二项"},
				map[string]any{"label": "第三项"},
			},
		},
		DisplayName: "拖拽排序", Hint: "拖动重排列表",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{AlignKey: "items", Field: "label", Noun: "项", Label: "名称", AddText: "+ 添加项"}
}

type Item struct {
	Label string `json:"label,omitempty"`
	Value string `json:"value,omitempty" ct:"text,maxlen=60,sec=content,label=提交值"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	ShowHandle bool `json:"showHandle,omitempty" ct:"bool,sec=style,label=显示拖动手柄"`

	Gap int `json:"gap,omitempty" ct:"int,min=0,max=32,sec=style,label=项间距(px)"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=拖动高亮色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 拖拽排序为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("%w: 节点 %s: 拖拽排序至少需要一项", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("节点 %s: 项最多 %d 个", node.ID, maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 项缺少名称", node.ID, i+1)
		}
	}
	return nil
}

//go:embed dragsort.css
var dragsortCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"gap":    fmt.Sprintf("%dpx", p.Gap),
		"active": orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, dragsortCSS, vars); err != nil {
		panic(fmt.Sprintf("dragsort 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed dragsort.jet
var dragsortTemplate string

//go:embed assets/enhance.js
var enhanceJS string
