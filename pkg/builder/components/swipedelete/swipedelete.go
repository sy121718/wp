// Package swipedelete 实现滑动删除：列表项左滑露出删除按钮。
//
// 语料来源 Motion Prompt #1-035（Swipe to delete）：左滑露出删除，滑到底即移除。
// 指针拖动；键盘用户可通过聚焦后按 Delete 删除（等价路径）。
package swipedelete

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.swipedelete"

const maxItems = 20

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("swipedelete", swipedeleteTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initSwipeDeletes"}, Feats: []string{"data-swipe-delete"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label", "deleteText"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"items": []any{
				map[string]any{"label": "消息一"},
				map[string]any{"label": "消息二"},
				map[string]any{"label": "消息三"},
			},
		},
		DisplayName: "滑动删除", Hint: "左滑露出删除",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items", Field: "label", Noun: "行", Label: "文字", AddText: "+ 添加一行",
		Extra: []core.RepeaterExtra{
			{Key: "value", Label: "提交值", Kind: "text"},
		},
		Plain: true,
	}
}

type Item struct {
	Label string `json:"label,omitempty"`
	Value string `json:"value,omitempty" ct:"text,maxlen=60,sec=content,label=提交值"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	DeleteText string `json:"deleteText,omitempty" ct:"text,maxlen=10,sec=content,label=删除按钮文字"`

	ActionColor string `json:"actionColor,omitempty" ct:"color,maxlen=200,sec=style,label=删除区颜色"`

	RowBg string `json:"rowBg,omitempty" ct:"color,maxlen=200,sec=style,label=行底色"`

	RowText string `json:"rowText,omitempty" ct:"color,maxlen=200,sec=style,label=行文字色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 滑动删除为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("%w: 节点 %s: 滑动删除至少需要一行", core.ErrIncompleteNode, node.ID)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 行缺少文字", node.ID, i+1)
		}
	}
	return nil
}

//go:embed swipedelete.css
var swipedeleteCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"action":   orDefault(p.ActionColor, "var(--sky-c-danger, #dc2626)"),
		"row_bg":   orDefault(p.RowBg, "var(--sky-c-surface, #fff)"),
		"row_text": orDefault(p.RowText, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, swipedeleteCSS, vars); err != nil {
		panic(fmt.Sprintf("swipedelete 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed swipedelete.jet
var swipedeleteTemplate string

//go:embed assets/enhance.js
var enhanceJS string
