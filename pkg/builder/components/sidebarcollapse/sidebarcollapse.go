// Package sidebarcollapse 实现侧栏收合：侧边栏收成只剩图标的窄条。
//
// 语料来源 Motion Prompt #1-048（Sidebar collapse）：展开时显示文字，
// 收起时只剩图标并加宽图标区。<details> 原生承载状态。
package sidebarcollapse

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.sidebarcollapse"

const maxItems = 16

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("sidebarcollapse", sidebarcollapseTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label", "title"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			// 前台侧栏导航：首页 / 产品 / 关于。仪表盘、订单、设置是后台菜单语义。
			"title": "站内导航",
			"items": []any{
				map[string]any{"label": "首页", "icon": "house", "url": "/"},
				map[string]any{"label": "产品中心", "icon": "package", "url": "/products"},
				map[string]any{"label": "关于我们", "icon": "info", "url": "/about"},
			},
		},
		DisplayName: "侧栏收合", Hint: "收成图标窄条",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items", Field: "label", Noun: "菜单项", Label: "名称", AddText: "+ 添加菜单项",
		Extra: []core.RepeaterExtra{
			{Key: "icon", Label: "图标", Kind: "icon"},
			{Key: "url", Label: "链接，如 /docs", Kind: "text"},
			{Key: "active", Label: "当前项"},
		},
		Plain: true,
	}
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label  string `json:"label,omitempty" l10n:"plain"`
	Icon   string `json:"icon,omitempty" ct:"icon,sec=content,label=图标" l10n:"-"`
	URL    string `json:"url,omitempty" ct:"text,maxlen=500,sec=content,label=链接" l10n:"-"`
	Active bool   `json:"active,omitempty" ct:"bool,sec=content,label=当前项"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Title string `json:"title,omitempty" ct:"text,maxlen=20,sec=content,label=侧栏标题" l10n:"text"`

	DefaultOpen bool `json:"defaultOpen,omitempty" ct:"bool,sec=content,label=默认展开"`

	Width int `json:"width,omitempty" ct:"int,min=140,max=320,sec=style,label=展开宽度(px)"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=当前项颜色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 侧栏收合为原子组件，不允许子节点", node.ID)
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
		return fmt.Errorf("%w: 节点 %s: 侧栏至少需要一项", core.ErrIncompleteNode, node.ID)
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

func widthOf(p *Props) int {
	if p.Width <= 0 {
		return 220
	}
	if p.Width < 140 {
		return 140
	}
	if p.Width > 320 {
		return 320
	}
	return p.Width
}

//go:embed sidebarcollapse.css
var sidebarcollapseCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"w":      fmt.Sprintf("%dpx", widthOf(p)),
		"active": orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, sidebarcollapseCSS, vars); err != nil {
		panic(fmt.Sprintf("sidebarcollapse 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed sidebarcollapse.jet
var sidebarcollapseTemplate string
