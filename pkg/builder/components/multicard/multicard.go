// Package multicard 实现多选卡片：整张卡片可点选/取消，选中高亮。
//
// 语料来源 Motion Prompt #1-036（Multi-select cards）：卡片可多选，
// 选中时描边高亮 + 角标对勾。原生 checkbox 做语义与表单。
package multicard

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.multicard"

const (
	maxCards    = 9
	defaultCols = 3
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("multicard", multicardTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label", "desc"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"columns": 3,
			"cards": []any{
				map[string]any{"label": "基础版", "desc": "适合个人"},
				map[string]any{"label": "专业版", "desc": "适合团队"},
				map[string]any{"label": "企业版", "desc": "适合大型组织"},
			},
		},
		DisplayName: "多选卡片", Hint: "整卡多选",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "cards", Field: "label", Noun: "卡片", Label: "标题", AddText: "+ 添加卡片",
		Extra: []core.RepeaterExtra{
			{Key: "desc", Label: "描述", Kind: "text"},
			{Key: "value", Label: "提交值", Kind: "text"},
			{Key: "checked", Label: "默认选中"},
		},
		Plain: true,
	}
}

type Card struct {
	Label   string `json:"label,omitempty"`
	Desc    string `json:"desc,omitempty" ct:"text,maxlen=80,sec=content,label=描述"`
	Value   string `json:"value,omitempty" ct:"text,maxlen=40,sec=content,label=提交值"`
	Checked bool   `json:"checked,omitempty" ct:"bool,sec=content,label=默认选中"`
}

type Props struct {
	Cards []Card `json:"cards,omitempty"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	Columns int `json:"columns,omitempty" ct:"select,2=两列,3=三列,4=四列,default=3,sec=style,label=列数"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中颜色"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 多选卡片为原子组件，不允许子节点", node.ID)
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
	if len(p.Cards) == 0 {
		return fmt.Errorf("%w: 节点 %s: 多选卡片至少需要一张", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Cards) > maxCards {
		return fmt.Errorf("节点 %s: 卡片最多 %d 张", node.ID, maxCards)
	}
	for i, cd := range p.Cards {
		if strings.TrimSpace(cd.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 张卡片缺少标题", node.ID, i+1)
		}
	}
	return nil
}

func colsOf(p *Props) int {
	switch p.Columns {
	case 2, 4:
		return p.Columns
	}
	return defaultCols
}

//go:embed multicard.css
var multicardCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"cols":    fmt.Sprint(colsOf(p)),
		"accent":  orDefault(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
		"card_bg": orDefault(p.CardBg, "var(--sky-c-surface, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, multicardCSS, vars); err != nil {
		panic(fmt.Sprintf("multicard 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed multicard.jet
var multicardTemplate string
