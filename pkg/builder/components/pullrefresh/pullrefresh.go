// Package pullrefresh 实现下拉刷新：下拉列表松手后重新加载。
//
// 语料来源 Motion Prompt #1-057（Pull to refresh）：下拉超过阈值露出刷新指示，
// 松手触发。派发 sky:refresh 事件供宿主接真实数据。
package pullrefresh

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.pullrefresh"

const maxItems = 20

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("pullrefresh", pullrefreshTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initPullRefresh"}, Feats: []string{"data-pull-refresh"}, Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label", "hint"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"items": []any{
				map[string]any{"label": "最新动态一"},
				map[string]any{"label": "最新动态二"},
				map[string]any{"label": "最新动态三"},
			},
		},
		DisplayName: "下拉刷新", Hint: "下拉触发刷新",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{AlignKey: "items", Field: "label", Noun: "条目", Label: "内容", AddText: "+ 添加条目", Plain: true}
}

type Item struct {
	Label string `json:"label,omitempty"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Hint string `json:"hint,omitempty" ct:"text,maxlen=20,sec=content,label=提示文字"`

	RowBg string `json:"rowBg,omitempty" ct:"color,maxlen=200,sec=style,label=行底色"`

	RowText string `json:"rowText,omitempty" ct:"color,maxlen=200,sec=style,label=行文字色"`

	HintColor string `json:"hintColor,omitempty" ct:"color,maxlen=200,sec=style,label=提示文字色"`

	MaxHeight int `json:"maxHeight,omitempty" ct:"int,min=120,max=800,sec=style,label=列表高度(px)"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 下拉刷新为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("%w: 节点 %s: 下拉刷新至少需要一个条目", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("节点 %s: 条目最多 %d 个", node.ID, maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 条缺少内容", node.ID, i+1)
		}
	}
	return nil
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func heightOf(p *Props) int {
	if p.MaxHeight <= 0 {
		return 360
	}
	if p.MaxHeight < 120 {
		return 120
	}
	if p.MaxHeight > 800 {
		return 800
	}
	return p.MaxHeight
}

//go:embed pullrefresh.css
var pullrefreshCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"h":        fmt.Sprintf("%dpx", heightOf(p)),
		"row_bg":   orDefault(p.RowBg, "var(--sky-c-surface, #fff)"),
		"row_text": orDefault(p.RowText, "var(--sky-c-text, #111827)"),
		"hint":     orDefault(p.HintColor, "var(--sky-c-text-mute, #6b7280)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, pullrefreshCSS, vars); err != nil {
		panic(fmt.Sprintf("pullrefresh 组件样式解析失败: %v", err))
	}
}

//go:embed pullrefresh.jet
var pullrefreshTemplate string

//go:embed assets/enhance.js
var enhanceJS string
