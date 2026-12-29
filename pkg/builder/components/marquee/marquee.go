package marquee

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.marquee"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("marquee", marqueeTemplate)
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"speed":     12,
			"direction": "left",
			"gap":       "24px",
		},
		DisplayName: "跑马灯",
		Hint:        "无缝滚动内容",
	}
}

type Direction string

const (
	DirLeft  Direction = "left"
	DirRight Direction = "right"
)

type Props struct {
	Speed float64 `json:"speed,omitempty" ct:"number,sec=content,label=速度(s)"`

	Direction Direction `json:"direction,omitempty" ct:"select,left=向左,right=向右,default=left,sec=style,label=滚动方向" l10n:"-"`

	PauseOnHover bool `json:"pauseOnHover,omitempty" ct:"bool,sec=style,label=悬停暂停"`

	EdgeFade bool `json:"edgeFade,omitempty" ct:"bool,sec=style,label=左右边缘渐隐遮罩"`

	Tilt bool `json:"tilt,omitempty" ct:"bool,sec=style,label=斜向动感视角"`

	Gap string `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=content,label=间距" l10n:"-"`

	Background string `json:"background,omitempty" ct:"color,maxlen=200,sec=style,label=背景色" l10n:"-"`

	Padding string `json:"padding,omitempty" ct:"margin,maxlen=30,sec=style,label=内边距" l10n:"-"`

	ItemWidth string `json:"itemWidth,omitempty" ct:"dimension,maxlen=20,sec=style,label=单项固定宽度" l10n:"-"`

	ItemHeight string `json:"itemHeight,omitempty" ct:"dimension,maxlen=20,sec=style,label=单项固定高度" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	if err := c.ValidateSelf(node, ids); err != nil {
		return err
	}
	return core.ValidateChildren(node, ids)
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	// 非法配置先于“缺内容”判定：同时存在两类问题时必须保持普通错误。
	switch p.Direction {
	case "", DirLeft, DirRight:
	default:
		return fmt.Errorf("节点 %s: 无效的滚动方向 %q", node.ID, p.Direction)
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if p.Gap != "" && !core.IsSafeCSSValue(p.Gap) {
		return fmt.Errorf("节点 %s: 无效的内容间距: %q", node.ID, p.Gap)
	}
	if p.ItemWidth != "" && !core.IsSafeCSSValue(p.ItemWidth) {
		return fmt.Errorf("节点 %s: 无效的单项固定宽度: %q", node.ID, p.ItemWidth)
	}
	if p.ItemHeight != "" && !core.IsSafeCSSValue(p.ItemHeight) {
		return fmt.Errorf("节点 %s: 无效的单项固定高度: %q", node.ID, p.ItemHeight)
	}
	if len(node.Children) == 0 {
		return fmt.Errorf("%w: 节点 %s: 跑马灯至少需要一个内容（把组件拖入内部）", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

//go:embed marquee.css
var marqueeCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	speed := p.Speed
	if speed <= 0 {
		speed = 12
	}
	dir := p.Direction
	if dir == "" {
		dir = DirLeft
	}
	// 轨道里只装一份内容，百分比按轨道自身宽解析；-100% 正好是一整份内容宽度。
	from, to := "0", "-100%"
	if dir == DirRight {
		from, to = "-100%", "0"
	}

	gap := p.Gap
	if gap == "" || !core.IsSafeCSSValue(gap) {
		gap = "24px"
	}

	itemW := strings.TrimSpace(p.ItemWidth)
	itemH := strings.TrimSpace(p.ItemHeight)

	vars := map[string]string{
		"id":            id,
		"speed":         strconv.FormatFloat(speed, 'f', -1, 64),
		"from":          from,
		"to":            to,
		"gap":           gap,
		"pauseOnHover":  core.BoolVar(p.PauseOnHover),
		"edgeFade":      core.BoolVar(p.EdgeFade),
		"tilt":          core.BoolVar(p.Tilt),
		"background":    p.Background,
		"padding":       p.Padding,
		"hasItemWidth":  core.BoolVar(itemW != ""),
		"itemWidth":     itemW,
		"hasItemHeight": core.BoolVar(itemH != ""),
		"itemHeight":    itemH,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, marqueeCSS, vars); err != nil {
		core.ReportCSSCompileFailure("marquee", err)
	}
	// 停用位移后只显示原件，保留横向浏览入口，不让边缘渐隐遮挡首尾。
	b.AddLocalReducedMotion(sel, []string{"overflow-x: auto", "-webkit-mask-image: none", "mask-image: none"})
	b.AddLocalReducedMotion(sel+" > .sky-marquee-track", []string{"animation: none"})
	b.AddLocalReducedMotion(sel+" > .sky-marquee-track[inert]", []string{"display: none"})
}

//go:embed marquee.html
var marqueeTemplate string
