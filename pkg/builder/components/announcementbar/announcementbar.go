// Package announcementbar 实现顶部公告条：促销文案、背景色、高度与滚动/静态展示。
//
// 滚动用 CSS 动画完成（零 JS），每实例一份帧名避免同页多条公告互相干扰。
package announcementbar

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.announcementbar"

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"text": "sky-ab-text"})
	core.RegisterTemplate("announcementbar", announcementbarTemplate)
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"text": "限时优惠，全场包邮", "height": 36, "marquee": false, "speed": 20},
		DisplayName:  "公告条", Hint: "顶部促销/通知条",
		ContentKeys: []string{"text"},
	}
}

type Props struct {
	Text string `json:"text,omitempty" ct:"text,maxlen=300,sec=content,label=公告文案" l10n:"text"`

	LinkURL string `json:"linkUrl,omitempty" ct:"url,sec=content,label=跳转链接" l10n:"-"`

	LinkText string `json:"linkText,omitempty" ct:"text,maxlen=30,sec=content,label=右侧按钮文字,showif=linkUrl:*" l10n:"text"`

	Dismissible bool `json:"dismissible,omitempty" ct:"bool,sec=content,label=允许访客关闭"`

	CouponCode string `json:"couponCode,omitempty" ct:"safe,maxlen=32,sec=content,label=揭开优惠码(留空不显示)" l10n:"-"`

	CouponHint string `json:"couponHint,omitempty" ct:"text,maxlen=24,sec=content,label=贴纸提示文案,showif=couponCode:*" l10n:"plain"`

	BgColor string `json:"bgColor,omitempty" ct:"color,maxlen=200,sec=style,label=背景色" l10n:"-"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=文字色" l10n:"-"`

	// Height 单位为像素，取值 20~120。
	Height int `json:"height,omitempty" ct:"int,min=20,max=120,sec=style,label=高度(px)"`

	// Marquee 开启后文案水平循环滚动；关闭时静态居中。
	Marquee bool `json:"marquee,omitempty" ct:"bool,sec=style,label=滚动播放"`

	Speed int `json:"speed,omitempty" ct:"int,min=4,max=120,showif=marquee:true,sec=style,label=滚动一圈秒数"`

	FontSize int `json:"fontSize,omitempty" ct:"int,min=10,max=32,sec=style,label=字号(px)"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 公告条为原子组件，不允许子节点", node.ID)
	}
	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if u := strings.TrimSpace(p.LinkURL); u != "" && !core.IsSafeURL(u) {
		return fmt.Errorf("节点 %s: 跳转链接含危险协议: %q", node.ID, p.LinkURL)
	}
	if strings.TrimSpace(p.Text) == "" {
		return fmt.Errorf("%w: 节点 %s: 公告条需要文案", core.ErrIncompleteNode, node.ID)
	}
	if p.Height != 0 && (p.Height < 20 || p.Height > 120) {
		return fmt.Errorf("节点 %s: 高度 %d 超出 20~120px", node.ID, p.Height)
	}
	if p.Speed != 0 && (p.Speed < 4 || p.Speed > 120) {
		return fmt.Errorf("节点 %s: 滚动秒数 %d 超出 4~120", node.ID, p.Speed)
	}
	if p.FontSize != 0 && (p.FontSize < 10 || p.FontSize > 32) {
		return fmt.Errorf("节点 %s: 字号 %d 超出 10~32px", node.ID, p.FontSize)
	}
	return nil
}

func heightOf(v int) int {
	if v < 20 {
		return 36
	}
	if v > 120 {
		return 120
	}
	return v
}

func speedOf(v int) int {
	if v < 4 {
		return 16
	}
	if v > 120 {
		return 120
	}
	return v
}

func fontSizeOf(v int) int {
	if v < 10 {
		return 13
	}
	if v > 32 {
		return 32
	}
	return v
}

//go:embed announcementbar.css
var announcementbarCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	vars := map[string]string{
		"id":          id,
		"height":      strconv.Itoa(heightOf(p.Height)) + "px",
		"font_size":   strconv.Itoa(fontSizeOf(p.FontSize)) + "px",
		"bg":          orDefault(p.BgColor, "var(--sky-c-primary, #2563eb)"),
		"text_color":  orDefault(p.TextColor, "var(--sky-c-on-primary, #fff)"),
		"marquee":     core.BoolVar(p.Marquee),
		"static":      core.BoolVar(!p.Marquee),
		"speed":       strconv.Itoa(speedOf(p.Speed)),
		"has_link":    core.BoolVar(strings.TrimSpace(p.LinkURL) != ""),
		"has_coupon":  core.BoolVar(strings.TrimSpace(p.CouponCode) != ""),
		"dismissible": core.BoolVar(p.Dismissible),
	}
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), announcementbarCSS, vars); err != nil {
		core.ReportCSSCompileFailure("announcementbar", err)
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed announcementbar.html
var announcementbarTemplate string
