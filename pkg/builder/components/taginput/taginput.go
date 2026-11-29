// Package taginput 实现标签输入：输入文字回车后变成标签。
//
// 语料来源 Motion Prompt #1-039（Tag input）：输入回车成标签，标签可删。
package taginput

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.taginput"

const maxTags = 20

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("taginput", taginputTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initTagInputs"}, Feats: []string{"data-tag-input"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"placeholder"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"placeholder": "输入后回车",
			"tags": []any{
				map[string]any{"label": "设计"},
				map[string]any{"label": "开发"},
			},
		},
		DisplayName: "标签输入", Hint: "回车成标签",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{AlignKey: "tags", Field: "label", Noun: "标签", Label: "文字", AddText: "+ 添加标签", Plain: true}
}

type Tag struct {
	Label string `json:"label,omitempty"`
}

type Props struct {
	Tags []Tag `json:"tags,omitempty"`

	Placeholder string `json:"placeholder,omitempty" ct:"text,maxlen=40,sec=content,label=占位提示"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	TagColor string `json:"tagColor,omitempty" ct:"color,maxlen=200,sec=style,label=标签颜色"`

	TagTextColor string `json:"tagTextColor,omitempty" ct:"color,maxlen=200,sec=style,label=标签文字色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 标签输入为原子组件，不允许子节点", node.ID)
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
	if len(p.Tags) > maxTags {
		return fmt.Errorf("节点 %s: 标签最多 %d 个", node.ID, maxTags)
	}
	for i, t := range p.Tags {
		if strings.TrimSpace(t.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个标签为空", node.ID, i+1)
		}
	}
	return nil
}

//go:embed taginput.css
var taginputCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"tag":      orDefault(p.TagColor, "var(--sky-c-primary, #2563eb)"),
		"tag_text": orDefault(p.TagTextColor, "var(--sky-c-on-primary, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, taginputCSS, vars); err != nil {
		panic(fmt.Sprintf("taginput 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed taginput.jet
var taginputTemplate string

//go:embed assets/enhance.js
var enhanceJS string
