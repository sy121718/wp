// Package waterdropradio 实现水滴单选：选中点像水滴拉长移到新选项。
//
// 语料来源 Motion Prompt #1-032（Water drop radio）：选中点被拉伸成水滴后
// 滑到新位置再收回圆。原生 radio 做语义与表单，视觉层是选中指示器。
package waterdropradio

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.waterdropradio"

const maxOptions = 8

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("waterdropradio", waterdropradioTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initWaterdropRadios"},
		Feats:  []string{"data-waterdrop"},
		Source: enhanceJS,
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
			"activeIndex": 0,
			"options": []any{
				map[string]any{"label": "每月"},
				map[string]any{"label": "每季"},
				map[string]any{"label": "每年"},
			},
		},
		DisplayName: "水滴单选", Hint: "选中点拉长移动",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "options", Field: "label", Noun: "选项", Label: "名称", AddText: "+ 添加选项",
		Extra: []core.RepeaterExtra{
			{Key: "value", Label: "提交值", Kind: "text"},
		},
		Plain: true,
	}
}

type Option struct {
	Label string `json:"label,omitempty"`
	Value string `json:"value,omitempty" ct:"text,maxlen=40,sec=content,label=提交值"`
}

type Props struct {
	Options []Option `json:"options,omitempty"`

	ActiveIndex int `json:"activeIndex,omitempty" ct:"int,min=0,max=7,sec=content,label=默认选中"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	Orientation string `json:"orientation,omitempty" ct:"select,horizontal=横向,vertical=竖向,default=horizontal,sec=style,label=方向"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中颜色"`

	TrackColor string `json:"trackColor,omitempty" ct:"color,maxlen=200,sec=style,label=底座颜色"`

	OptionText string `json:"optionText,omitempty" ct:"color,maxlen=200,sec=style,label=未选中文字色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 水滴单选为原子组件，不允许子节点", node.ID)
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
	if len(p.Options) == 0 {
		return fmt.Errorf("%w: 节点 %s: 水滴单选至少需要一个选项", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Options) > maxOptions {
		return fmt.Errorf("节点 %s: 选项最多 %d 个", node.ID, maxOptions)
	}
	for i, op := range p.Options {
		if strings.TrimSpace(op.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个选项缺少名称", node.ID, i+1)
		}
	}
	return nil
}

func activeIndexOf(p *Props) int {
	if p.ActiveIndex < 0 {
		return 0
	}
	if len(p.Options) == 0 {
		return 0
	}
	if p.ActiveIndex >= len(p.Options) {
		return len(p.Options) - 1
	}
	return p.ActiveIndex
}

//go:embed waterdropradio.css
var waterdropradioCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"count":    fmt.Sprint(len(p.Options)),
		"accent":   orDefault(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
		"vertical": core.BoolVar(p.Orientation == "vertical"),
		"track":    orDefault(p.TrackColor, "var(--sky-c-surface-alt, rgba(0,0,0,0.05))"),
		"opt_text": orDefault(p.OptionText, "var(--sky-c-text-mute, #6b7280)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, waterdropradioCSS, vars); err != nil {
		panic(fmt.Sprintf("waterdropradio 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed waterdropradio.jet
var waterdropradioTemplate string

//go:embed assets/enhance.js
var enhanceJS string
