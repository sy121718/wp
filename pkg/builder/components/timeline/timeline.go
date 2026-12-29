// Package timeline 实现多形态叙事时间线（树状交替 / 环状闭环 / 横向轨道 / 左轴右画）。
//
// 用户只需维护一份扁平节点列表（时间标签 + 标题 + 简述 + 可选图标/配图），
// 通过叙事形态（mode）一键切换不同布局与转场体验，无需复杂配置。
package timeline

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

//go:embed assets/enhance.js
var enhanceJS string

const Type = "core.timeline"

const (
	ModeTree   = "tree"
	ModeRing   = "ring"
	ModeTrack  = "track"
	ModeStory  = "story"
	ModeTunnel = "tunnel"

	maxItems       = 12
	maxTagLen      = 32
	maxTitleLen    = 80
	maxDescLen     = 240
	maxBadgesLen   = 120
	maxLinkTextLen = 40
)

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"badge": "sky-tl-tag", "title": "sky-tl-title", "text": "sky-tl-desc"})
	core.RegisterTemplate("timeline", timelineTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initTimelines"},
		Feats:         []string{"data-timeline"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

type Component struct{}

func (c *Component) Type() string { return Type }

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
		ContentKeys: []string{"items"},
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
			{Key: "color", Label: "光环色", Kind: "color"},
			{Key: "badges", Label: "特性标签", Kind: "text"},
			{Key: "linkText", Label: "按钮文案", Kind: "text"},
			{Key: "linkUrl", Label: "链接地址", Kind: "url"},
			{Key: "icon", Label: "图标", Kind: "icon"},
			{Key: "image", Label: "配图", Kind: "media"},
		},
		Plain: true,
	}
}

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Tag      string `json:"tag,omitempty" l10n:"plain"`
	Title    string `json:"title,omitempty" l10n:"plain"`
	Desc     string `json:"desc,omitempty" l10n:"plain"`
	Color    string `json:"color,omitempty" l10n:"-"`
	Badges   string `json:"badges,omitempty" l10n:"-"`
	LinkText string `json:"linkText,omitempty" l10n:"-"`
	LinkURL  string `json:"linkUrl,omitempty" l10n:"-"`
	Icon     string `json:"icon,omitempty" l10n:"-"`
	Image    string `json:"image,omitempty" l10n:"-"`
}

type Props struct {
	Items []Item `json:"items,omitempty"`

	Mode string `json:"mode,omitempty" ct:"select,tree=树状交替线,ring=环状罗盘(Ring),track=横向轨道,story=左轴右画,tunnel=光环隧道(3D滚动),default=tree,sec=style,label=叙事形态" l10n:"-"`

	ActiveIndex int `json:"activeIndex,omitempty" ct:"int,min=1,max=12,sec=content,label=默认焦点节点"`

	Autoplay bool `json:"autoplay,omitempty" ct:"bool,sec=motion,label=自动轮播切换"`

	IntervalMs int `json:"intervalMs,omitempty" ct:"int,min=1500,max=15000,sec=motion,label=轮播间隔(ms),showif=autoplay:true"`

	OrbitSpin bool `json:"orbitSpin,omitempty" ct:"bool,sec=motion,label=圆环慢速公转,showif=mode:ring"`

	AmbientHalo bool `json:"ambientHalo,omitempty" ct:"bool,sec=style,label=中心氛围光晕,showif=mode:ring"`

	BgImage string `json:"bgImage,omitempty" ct:"media,sec=style,label=隧道背景图,showif=mode:tunnel" l10n:"-"`

	ScrollCue string `json:"scrollCue,omitempty" ct:"text,maxlen=60,sec=content,label=底部滚动提示,showif=mode:tunnel" l10n:"text"`

	SkipLabel string `json:"skipLabel,omitempty" ct:"text,maxlen=30,sec=content,label=跳过按钮文案,showif=mode:tunnel" l10n:"text"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主题强调色" l10n:"-"`

	LineColor string `json:"lineColor,omitempty" ct:"color,maxlen=200,sec=style,label=连接线颜色" l10n:"-"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	return c.ValidateSelf(node, ids)
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	switch effectiveMode(p.Mode) {
	case ModeTree, ModeRing, ModeTrack, ModeStory, ModeTunnel:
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
		if c := strings.TrimSpace(it.Color); c != "" && !core.IsSafeCSSValue(c) {
			return fmt.Errorf("节点 %s: 第 %d 个节点颜色不合法 %q", node.ID, i+1, it.Color)
		}
		if len([]rune(it.Badges)) > maxBadgesLen {
			return fmt.Errorf("节点 %s: 第 %d 个特性标签过长（上限 %d 字）", node.ID, i+1, maxBadgesLen)
		}
		if len([]rune(it.LinkText)) > maxLinkTextLen {
			return fmt.Errorf("节点 %s: 第 %d 个按钮文案过长（上限 %d 字）", node.ID, i+1, maxLinkTextLen)
		}
		if u := strings.TrimSpace(it.LinkURL); u != "" && !core.IsSafeURL(u) {
			return fmt.Errorf("节点 %s: 第 %d 个链接地址不合法 %q", node.ID, i+1, it.LinkURL)
		}
		if img := strings.TrimSpace(it.Image); img != "" && !core.IsSafeURL(img) {
			return fmt.Errorf("节点 %s: 第 %d 个节点图片地址不合法 %q", node.ID, i+1, it.Image)
		}
		if it.Icon != "" {
			if _, ok := core.IconSVG(it.Icon); !ok {
				return fmt.Errorf("节点 %s: 第 %d 个节点未知图标 %q", node.ID, i+1, it.Icon)
			}
		}
	}
	if bg := strings.TrimSpace(p.BgImage); bg != "" && !core.IsSafeURL(bg) {
		return fmt.Errorf("节点 %s: 隧道背景图地址不合法 %q", node.ID, p.BgImage)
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
	extraVh := 0
	if n := len(p.Items); n > 1 {
		extraVh = (n - 1) * 85
		if extraVh < 160 {
			extraVh = 160
		}
		if extraVh > 420 {
			extraVh = 420
		}
	}
	cardBg := colorOr(p.CardBg, "var(--sky-c-surface, #fff)")
	cardFg := "var(--sky-c-text, #111827)"
	cardMuted := "var(--sky-c-text-muted, #6b7280)"
	if isDarkSurface(p.CardBg) {
		cardFg = "#f8fafc"
		cardMuted = "rgba(248,250,252,0.74)"
	}
	vars := map[string]string{
		"modeTree":      core.BoolVar(mode == ModeTree),
		"modeRing":      core.BoolVar(mode == ModeRing),
		"modeTrack":     core.BoolVar(mode == ModeTrack),
		"modeStory":     core.BoolVar(mode == ModeStory),
		"modeTunnel":    core.BoolVar(mode == ModeTunnel),
		"notTunnel":     core.BoolVar(mode != ModeTunnel),
		"tunnel_height": fmt.Sprintf("calc(100vh + %dvh)", extraVh),
		"accent_color":  colorOr(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
		"line_color":    colorOr(p.LineColor, "var(--sky-c-border, #e5e7eb)"),
		"card_bg":       cardBg,
		"card_fg":       cardFg,
		"card_muted":    cardMuted,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, timelineCSS, vars); err != nil {
		core.ReportCSSCompileFailure("timeline", err)
	}
}

// isDarkSurface 根据卡片背景色的相对亮度决定内部是否切换反白文字，避免暗底配黑字。
func isDarkSurface(raw string) bool {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if len(hex) == 6 || len(hex) == 8 {
			var r, g, b int
			if _, err := fmt.Sscanf(hex[:6], "%02x%02x%02x", &r, &g, &b); err == nil {
				return (0.299*float64(r)+0.587*float64(g)+0.114*float64(b))/255.0 < 0.48
			}
		}
		return false
	}
	if strings.HasPrefix(s, "rgb") {
		if l := strings.IndexByte(s, '('); l >= 0 {
			if rIdx := strings.IndexByte(s[l+1:], ')'); rIdx >= 0 {
				var r, g, b, a float64 = 255, 255, 255, 1
				parts := strings.Split(s[l+1:l+1+rIdx], ",")
				if len(parts) >= 3 {
					_, _ = fmt.Sscanf(strings.TrimSpace(parts[0]), "%f", &r)
					_, _ = fmt.Sscanf(strings.TrimSpace(parts[1]), "%f", &g)
					_, _ = fmt.Sscanf(strings.TrimSpace(parts[2]), "%f", &b)
					if len(parts) >= 4 {
						_, _ = fmt.Sscanf(strings.TrimSpace(parts[3]), "%f", &a)
					}
					return a >= 0.45 && (0.299*r+0.587*g+0.114*b)/255.0 < 0.48
				}
			}
		}
	}
	return false
}

func colorOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed timeline.html
var timelineTemplate string
