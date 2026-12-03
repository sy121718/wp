// Package timeline 实现多形态叙事时间线（树状交替 / 环状闭环 / 横向轨道 / 左轴右画）。
//
// 用户只需维护一份扁平节点列表（时间标签 + 标题 + 简述 + 可选图标/配图），
// 通过叙事形态（mode）一键切换不同布局与转场体验，无需复杂配置。
package timeline

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

//go:embed assets/enhance.js
var enhanceJS string

const Type = "core.timeline"

const (
	ModeTree  = "tree"
	ModeRing  = "ring"
	ModeTrack = "track"
	ModeStory = "story"

	maxItems    = 12
	maxTagLen   = 32
	maxTitleLen = 80
	maxDescLen  = 240
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("timeline", timelineTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initTimelines"},
		Feats:  []string{"data-timeline"},
		Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) Translatable() []string { return []string{"tag", "title", "desc"} }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"mode": ModeTree,
			"items": []any{
				map[string]any{"tag": "01", "title": "灵感萌芽", "desc": "明确核心问题与产品愿景"},
				map[string]any{"tag": "02", "title": "原型验证", "desc": "快速搭建并邀请真实用户试跑"},
				map[string]any{"tag": "03", "title": "全面上线", "desc": "完成性能压测与多端发布"},
				map[string]any{"tag": "04", "title": "持续演进", "desc": "基于反馈持续迭代新体验"},
			},
		},
		DisplayName: "叙事时间线",
		Hint:        "树状/环状/横向多形态故事线",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items", Field: "title", Noun: "节点", Label: "标题",
		AddText: "+ 添加时间节点",
		Extra: []core.RepeaterExtra{
			{Key: "tag", Label: "时间/序号", Kind: "text"},
			{Key: "desc", Label: "简述", Kind: "text"},
			{Key: "icon", Label: "图标", Kind: "icon"},
			{Key: "image", Label: "配图", Kind: "media"},
		},
		Plain: true,
	}
}

type Item struct {
	Tag   string `json:"tag,omitempty"`
	Title string `json:"title,omitempty"`
	Desc  string `json:"desc,omitempty"`
	Icon  string `json:"icon,omitempty"`
	Image string `json:"image,omitempty"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Mode string `json:"mode,omitempty" ct:"select,tree=树状交替线,ring=环状闭环(Ring),track=横向轨道,story=左轴右画,default=tree,sec=style,label=叙事形态"`

	ActiveIndex int `json:"activeIndex,omitempty" ct:"int,min=1,max=12,sec=content,label=默认焦点节点"`

	Autoplay bool `json:"autoplay,omitempty" ct:"bool,sec=motion,label=自动轮播切换"`

	IntervalMs int `json:"intervalMs,omitempty" ct:"int,min=1500,max=15000,sec=motion,label=轮播间隔(ms),showif=autoplay:true"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主题强调色"`

	LineColor string `json:"lineColor,omitempty" ct:"color,maxlen=200,sec=style,label=连接线颜色"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	return c.ValidateSelf(node, ids)
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	switch effectiveMode(p.Mode) {
	case ModeTree, ModeRing, ModeTrack, ModeStory:
	default:
		return fmt.Errorf("节点 %s: 无效的叙事形态 %q", node.ID, p.Mode)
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
		return fmt.Errorf("%w: 节点 %s: 叙事时间线至少需要一个节点", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("节点 %s: 节点最多 %d 个（当前 %d）", node.ID, maxItems, len(p.Items))
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Title) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个节点缺少标题", node.ID, i+1)
		}
		if len([]rune(it.Tag)) > maxTagLen {
			return fmt.Errorf("节点 %s: 第 %d 个时间标签过长（上限 %d 字）", node.ID, i+1, maxTagLen)
		}
		if len([]rune(it.Title)) > maxTitleLen {
			return fmt.Errorf("节点 %s: 第 %d 个标题过长（上限 %d 字）", node.ID, i+1, maxTitleLen)
		}
		if len([]rune(it.Desc)) > maxDescLen {
			return fmt.Errorf("节点 %s: 第 %d 个简述过长（上限 %d 字）", node.ID, i+1, maxDescLen)
		}
		if it.Icon != "" {
			if _, ok := core.IconSVG(it.Icon); !ok {
				return fmt.Errorf("节点 %s: 第 %d 个节点未知图标 %q", node.ID, i+1, it.Icon)
			}
		}
	}
	if p.ActiveIndex < 0 || p.ActiveIndex > len(p.Items) {
		return fmt.Errorf("节点 %s: 默认焦点节点 %d 超出范围（1~%d）", node.ID, p.ActiveIndex, len(p.Items))
	}
	return nil
}

func effectiveMode(raw string) string {
	m := strings.TrimSpace(raw)
	if m == "" {
		return ModeTree
	}
	return m
}

func effectiveActiveIndex(p *Props) int {
	if len(p.Items) == 0 {
		return 0
	}
	if p.ActiveIndex <= 1 {
		return 0
	}
	if p.ActiveIndex > len(p.Items) {
		return len(p.Items) - 1
	}
	return p.ActiveIndex - 1
}

//go:embed timeline.css
var timelineCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	mode := effectiveMode(p.Mode)
	vars := map[string]string{
		"modeTree":     core.BoolVar(mode == ModeTree),
		"modeRing":     core.BoolVar(mode == ModeRing),
		"modeTrack":    core.BoolVar(mode == ModeTrack),
		"modeStory":    core.BoolVar(mode == ModeStory),
		"accent_color": colorOr(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
		"line_color":   colorOr(p.LineColor, "var(--sky-c-border, #e5e7eb)"),
		"card_bg":      colorOr(p.CardBg, "var(--sky-c-surface, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, timelineCSS, vars); err != nil {
		panic(fmt.Sprintf("timeline 组件样式解析失败: %v", err))
	}
}

func colorOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed timeline.jet
var timelineTemplate string
