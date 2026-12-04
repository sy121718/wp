// Package hamburger 实现汉堡菜单：点击三横线打开全屏/抽屉式菜单。
//
// 语料来源 Motion Prompt #1-043（Hamburger menu）：三横线变 X，菜单滑入。
// 用 <details> 语义做无 JS 基座，JS 只加过渡与动画。
package hamburger

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.hamburger"

const maxItems = 20

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("hamburger", hamburgerTemplate)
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
				map[string]any{"label": "首页", "url": "/"},
				map[string]any{"label": "商品", "url": "/shop"},
				map[string]any{"label": "关于", "url": "/about"},
			},
		},
		DisplayName: "汉堡菜单", Hint: "三横线展开菜单",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items", Field: "label", Noun: "菜单项", Label: "名称", AddText: "+ 添加菜单项",
		Extra: []core.RepeaterExtra{
			{Key: "url", Label: "链接，如 /about", Kind: "text"},
		},
		Plain: true,
	}
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`
	URL   string `json:"url,omitempty" ct:"text,maxlen=500,sec=content,label=链接" l10n:"-"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Label string `json:"label,omitempty" ct:"text,maxlen=20,sec=content,label=按钮读屏名" l10n:"text"`

	Size int `json:"size,omitempty" ct:"int,min=32,max=72,sec=style,label=按钮尺寸(px)"`

	BarColor string `json:"barColor,omitempty" ct:"color,maxlen=200,sec=style,label=横线颜色" l10n:"-"`

	PanelBg string `json:"panelBg,omitempty" ct:"color,maxlen=200,sec=style,label=面板底色" l10n:"-"`

	LinkColor string `json:"linkColor,omitempty" ct:"color,maxlen=200,sec=style,label=菜单文字色" l10n:"-"`

	PanelWidth string `json:"panelWidth,omitempty" ct:"dimension,maxlen=20,sec=style,label=面板最小宽度" l10n:"-"`

	PanelMode string `json:"panelMode,omitempty" ct:"select,dropdown=下拉面板,fullscreen=全屏大字,default=dropdown,sec=style,label=展开样式" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 汉堡菜单为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("%w: 节点 %s: 汉堡菜单至少需要一项", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("节点 %s: 菜单项最多 %d 个", node.ID, maxItems)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 项缺少名称", node.ID, i+1)
		}
		if u := strings.TrimSpace(it.URL); u != "" && !core.IsSafeURL(u) {
			return fmt.Errorf("节点 %s: 第 %d 项链接含危险协议", node.ID, i+1)
		}
	}
	return nil
}

func sizeOf(p *Props) int {
	if p.Size <= 0 {
		return 44
	}
	if p.Size < 32 {
		return 32
	}
	if p.Size > 72 {
		return 72
	}
	return p.Size
}

//go:embed hamburger.css
var hamburgerCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"size":      fmt.Sprintf("%dpx", sizeOf(p)),
		"bar":       orDefault(p.BarColor, "var(--sky-c-text, #111827)"),
		"bg":        orDefault(p.PanelBg, "var(--sky-c-surface, #fff)"),
		"link_text": orDefault(p.LinkColor, "var(--sky-c-text, #111827)"),
		"panel_w":   orDefault(p.PanelWidth, "200px"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, hamburgerCSS, vars); err != nil {
		panic(fmt.Sprintf("hamburger 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed hamburger.jet
var hamburgerTemplate string
