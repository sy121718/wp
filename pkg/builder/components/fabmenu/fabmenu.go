// Package fabmenu 实现浮动按钮展开菜单：浮动 + 按钮展开一列小操作。
//
// 语料来源 Motion Prompt #1-017（Floating action button menu）：主 FAB 展开
// 出子操作按钮，逐个错峰弹出。
package fabmenu

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.fabmenu"

const maxActions = 6

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("fabmenu", fabmenuTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label", "mainLabel"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"mainLabel": "操作",
			"actions": []any{
				map[string]any{"label": "新建文章", "url": "#"},
				map[string]any{"label": "上传图片", "url": "#"},
				map[string]any{"label": "发布", "url": "#"},
			},
		},
		DisplayName: "浮动菜单", Hint: "FAB 展开子操作",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "actions", Field: "label", Noun: "操作", Label: "名称", AddText: "+ 添加操作",
		Extra: []core.RepeaterExtra{
			{Key: "icon", Label: "图标", Kind: "icon"},
			{Key: "url", Label: "链接，如 /contact", Kind: "text"},
		},
		Plain: true,
	}
}

type Action struct {
	Label string `json:"label,omitempty"`
	URL   string `json:"url,omitempty" ct:"text,maxlen=500,sec=content,label=链接"`
	Icon  string `json:"icon,omitempty" ct:"icon,sec=content,label=图标"`
}

type Props struct {
	Actions []Action `json:"actions,omitempty"`

	MainLabel string `json:"mainLabel,omitempty" ct:"text,maxlen=20,sec=content,label=主按钮文字"`

	Position string `json:"position,omitempty" ct:"select,br=右下,bl=左下,tr=右上,tl=左上,default=br,sec=style,label=停靠位置"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主按钮颜色"`

	ActionBg string `json:"actionBg,omitempty" ct:"color,maxlen=200,sec=style,label=操作按钮底色"`

	ActionText string `json:"actionText,omitempty" ct:"color,maxlen=200,sec=style,label=操作文字色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 浮动菜单为原子组件，不允许子节点", node.ID)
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
	if len(p.Actions) == 0 {
		return fmt.Errorf("%w: 节点 %s: 浮动菜单至少需要一个操作", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Actions) > maxActions {
		return fmt.Errorf("节点 %s: 操作最多 %d 个", node.ID, maxActions)
	}
	for i, a := range p.Actions {
		if strings.TrimSpace(a.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个操作缺少名称", node.ID, i+1)
		}
		if u := strings.TrimSpace(a.URL); u != "" && !core.IsSafeURL(u) {
			return fmt.Errorf("节点 %s: 第 %d 个操作链接含危险协议", node.ID, i+1)
		}
	}
	return nil
}

//go:embed fabmenu.css
var fabmenuCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"accent":      orDefault(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
		"br":          core.BoolVar(p.Position == "" || p.Position == "br"),
		"bl":          core.BoolVar(p.Position == "bl"),
		"tr":          core.BoolVar(p.Position == "tr"),
		"tl":          core.BoolVar(p.Position == "tl"),
		"action_bg":   orDefault(p.ActionBg, "var(--sky-c-surface, #fff)"),
		"action_text": orDefault(p.ActionText, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, fabmenuCSS, vars); err != nil {
		panic(fmt.Sprintf("fabmenu 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed fabmenu.jet
var fabmenuTemplate string
