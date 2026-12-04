// Package filterchips 实现筛选标签：点胶囊标签添加/移除筛选条件。
//
// 语料来源 Motion Prompt #1-023（Filter chips）：选中变主色并出现对勾。
// 真实可切换，选中项以隐藏 input 形式随表单提交（多选同名多值）。
package filterchips

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.filterchips"

const maxChips = 20

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("filterchips", filterchipsTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns: []string{"initFilterChips"}, Feats: []string{"data-filter-chips"}, Source: enhanceJS,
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
				map[string]any{"label": "全部"},
				map[string]any{"label": "新品"},
				map[string]any{"label": "热卖"},
			},
		},
		DisplayName: "筛选标签", Hint: "多选筛选胶囊",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items", Field: "label", Noun: "标签", Label: "名称", AddText: "+ 添加标签",
		Extra: []core.RepeaterExtra{
			{Key: "value", Label: "提交值", Kind: "text"},
			{Key: "active", Label: "默认选中"},
		},
		Plain: true,
	}
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`
	// Value 是提交值；留空时用 label 本身。
	Value  string `json:"value,omitempty" ct:"text,maxlen=60,sec=content,label=提交值" l10n:"-"`
	Active bool   `json:"active,omitempty" ct:"bool,sec=content,label=默认选中"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名" l10n:"-"`

	Multiple bool `json:"multiple,omitempty" ct:"bool,sec=content,label=允许多选"`

	ChipColor string `json:"chipColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中颜色" l10n:"-"`

	ChipBg string `json:"chipBg,omitempty" ct:"color,maxlen=200,sec=style,label=未选中底色" l10n:"-"`

	ChipText string `json:"chipText,omitempty" ct:"color,maxlen=200,sec=style,label=未选中文字色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 筛选标签为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("%w: 节点 %s: 筛选标签至少需要一个标签", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxChips {
		return fmt.Errorf("节点 %s: 筛选标签最多 %d 个", node.ID, maxChips)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个标签缺少名称", node.ID, i+1)
		}
	}
	return nil
}

//go:embed filterchips.css
var filterchipsCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"active_color": orDefault(p.ChipColor, "var(--sky-c-primary, #2563eb)"),
		"chip_bg":      orDefault(p.ChipBg, "var(--sky-c-surface, #fff)"),
		"chip_text":    orDefault(p.ChipText, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, filterchipsCSS, vars); err != nil {
		panic(fmt.Sprintf("filterchips 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed filterchips.jet
var filterchipsTemplate string

//go:embed assets/enhance.js
var enhanceJS string
