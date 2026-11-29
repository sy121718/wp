// Package dragsort 实现拖拽排序：可拖拽重排的列表项。
//
// 语料来源 Motion Prompt #1-028（Drag to sort）：按住拖动时其他项让位，
// 松手落到新位置。用 pointer 事件实现（鼠标 / 触屏共用），重排后派发
// sky:reorder 事件；键盘等价路径是聚焦后 Alt+方向键。无 JS 时就是普通列表。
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

const defaultGap = 8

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
			"handle": true,
			"gap":    defaultGap,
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
	return core.AlignedRepeaterSpec{
		AlignKey: "items", Field: "label", Noun: "项", Label: "名称", AddText: "+ 添加项",
		Extra: []core.RepeaterExtra{
			{Key: "value", Label: "提交值", Kind: "text"},
			{Key: "link", Label: "链接（可选）", Kind: "url"},
		},
		Plain: true,
	}
}

type Item struct {
	Label string `json:"label,omitempty"`

	// Value 是表单与 sky:reorder 携带的稳定值；留空时用 label 本身。
	Value string `json:"value,omitempty" ct:"text,maxlen=60,sec=content,label=提交值"`

	// Link 可选：整项文字变成链接（拖动仍以项为单位）。
	Link string `json:"link,omitempty" ct:"url,sec=content,label=链接"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	// Handle 控制是否显示拖动手柄。开启后触屏从手柄开始拖动，
	// 项本身保留页面纵向滚动；鼠标仍可从整项拖起。
	Handle bool `json:"handle,omitempty" ct:"bool,sec=style,label=显示拖动手柄"`

	// ShowHandle 是历史键名（组件库早期默认值与既有文档沿用 showHandle），
	// 只读取、不进检查器；新配置统一写 handle。
	ShowHandle bool `json:"showHandle,omitempty"`

	Gap int `json:"gap,omitempty" ct:"int,min=0,max=32,sec=style,label=项间距(px)"`

	ItemBg string `json:"itemBg,omitempty" ct:"color,maxlen=200,sec=style,label=项背景色"`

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
		// 非法协议是硬错误：不能被 incomplete 吞掉，也不能输出到 href。
		if link := strings.TrimSpace(it.Link); link != "" && !core.IsSafeURL(link) {
			return fmt.Errorf("节点 %s: 第 %d 项链接含危险协议: %q", node.ID, i+1, it.Link)
		}
	}
	return nil
}

func handleOf(p *Props) bool {
	return p.Handle || p.ShowHandle
}

func gapOf(p *Props) int {
	if p.Gap <= 0 {
		return defaultGap
	}
	if p.Gap > 32 {
		return 32
	}
	return p.Gap
}

//go:embed dragsort.css
var dragsortCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"gap":     fmt.Sprintf("%dpx", gapOf(p)),
		"item_bg": orDefault(p.ItemBg, "var(--sky-c-surface, #fff)"),
		"active":  orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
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
