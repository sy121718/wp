// Package pager 实现分页器：页码按钮，以及轮播联动的箭头 / 圆点两种变体。
//
// 语料来源 Motion Prompt #1-026（Pagination）：页码按钮、当前页高亮、上一页下一页。
// numbers 变体是纯展示 + 真实链接，翻页由 URL 决定，不需要 JS；
// arrows / dots 变体只发联动事件，由同页轮播接管，不自己改 DOM。
package pager

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.pager"

const maxWindow = 9

// 分页器的三种呈现变体。numbers 是原有页码链接；另外两种只发联动事件，
// 让同一页面的轮播（data-imgcarousel）跳到对应页。
const (
	VariantNumbers = "numbers"
	VariantArrows  = "arrows"
	VariantDots    = "dots"
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("pager", pagerTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initPagerLinkage"},
		Feats:  []string{"data-pager-linkage"},
		Source: pagerLinkageJS,
	})
}

//go:embed assets/enhance.js
var pagerLinkageJS string

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"prevText", "nextText"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"total": 8, "current": 1, "variant": VariantNumbers},
		DisplayName:  "分页器", Hint: "页码翻页 / 轮播箭头 / 轮播圆点",
	}
}

type Props struct {
	Variant string `json:"variant,omitempty" ct:"select,numbers=页码链接,arrows=前后箭头,dots=轮播圆点,default=numbers,sec=content,label=呈现变体"`

	Target string `json:"target,omitempty" ct:"text,maxlen=80,sec=content,label=联动轮播选择器,help=arrows/dots 用来定位同页轮播，如 #carousel-1；留空取第一个"`

	Total int `json:"total,omitempty" ct:"int,min:1,max:99,sec=content,label=总页数"`

	Current int `json:"current,omitempty" ct:"int,min=1,max=99,sec=content,label=当前页"`

	// BaseURL 是链接前缀，页码拼在其后（如 /blog?page=）。空表示不带链接只显示。
	BaseURL string `json:"baseUrl,omitempty" ct:"text,maxlen=200,sec=content,label=链接前缀"`

	PrevText string `json:"prevText,omitempty" ct:"text,maxlen=10,sec=content,label=上一页文字"`

	NextText string `json:"nextText,omitempty" ct:"text,maxlen=10,sec=content,label=下一页文字"`

	ActiveColor string `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=当前页颜色"`

	NumColor string `json:"numColor,omitempty" ct:"color,maxlen=200,sec=style,label=普通页文字色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 分页器为原子组件，不允许子节点", node.ID)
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
	switch effectiveVariant(&p) {
	case VariantNumbers, VariantArrows, VariantDots:
	default:
		return fmt.Errorf("节点 %s: 无效的呈现变体 %q", node.ID, p.Variant)
	}
	if p.Total < 1 {
		return fmt.Errorf("节点 %s: 总页数至少为 1", node.ID)
	}
	if p.Current < 1 || p.Current > p.Total {
		return fmt.Errorf("节点 %s: 当前页 %d 超出 1~%d", node.ID, p.Current, p.Total)
	}
	return nil
}

// effectiveVariant 把空值与未知值都收敛到页码变体，旧节点也能正常打开。
func effectiveVariant(p *Props) string {
	if p != nil {
		switch p.Variant {
		case VariantArrows, VariantDots:
			return p.Variant
		}
	}
	return VariantNumbers
}

// window 返回要显示的页码（超长时用 -1 表示省略号）。
func window(total, current int) []int {
	if total <= maxWindow {
		out := make([]int, 0, total)
		for i := 1; i <= total; i++ {
			out = append(out, i)
		}
		return out
	}
	out := []int{1}
	start, end := current-2, current+2
	if start < 2 {
		start, end = 2, 6
	}
	if end > total-1 {
		start, end = total-5, total-1
	}
	if start > 2 {
		out = append(out, -1)
	}
	for i := start; i <= end; i++ {
		out = append(out, i)
	}
	if end < total-1 {
		out = append(out, -1)
	}
	return append(out, total)
}

//go:embed pager.css
var pagerCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"active":   orDefault(p.ActiveColor, "var(--sky-c-primary, #2563eb)"),
		"num_text": orDefault(p.NumColor, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, pagerCSS, vars); err != nil {
		panic(fmt.Sprintf("pager 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed pager.jet
var pagerTemplate string
