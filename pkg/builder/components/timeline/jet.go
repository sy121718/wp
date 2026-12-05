package timeline

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type ItemView struct {
	Index    int
	Nth      int
	AngleDeg string
	Tag      string
	Title    string
	Desc     string
	IconSVG  string
	Image    string
	HasTag   bool
	HasDesc  bool
	HasIcon  bool
	HasImage bool
	// HasColor / Color 供模板给节点色点与强调色（空串不输出 style）。
	HasColor bool
	Color    string
	// 徽标、跳转与 tunnel 初始层叠：模板已按这些字段出结构与内联变量。
	Badges    []string
	HasBadges bool
	LinkText  string
	LinkURL   string
	HasLink   bool
	// InitialZ / InitialOpacity 只给中性初值：3D 层叠动画由 enhance.ts 按 data-tl-* 接管。
	InitialZ       int
	InitialOpacity float64
	IsActive       bool
	IsAlt          bool
}

type View struct {
	Mode        string
	IsRing      bool
	IsStory     bool
	IsTrack     bool
	IsTree      bool
	Count       int
	ActiveIndex int
	Autoplay    bool
	IntervalMs  int
	// OrbitSpin / AmbientHalo 只在 ring 模式生效，模板按它们挂 data-tl-spin / data-tl-halo。
	OrbitSpin      bool
	AmbientHalo    bool
	AccentColor    string
	BgImage        string
	HasBgImage     bool
	ScrollCue      string
	HasScrollCue   bool
	SkipLabel      string
	HasSkipLabel   bool
	IsTunnel       bool
	CountFormatted string
	InitialTag     string
	Items          []ItemView
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-timeline"}, nil
}

func BuildView(p *Props) View {
	mode := effectiveMode(p.Mode)
	active := effectiveActiveIndex(p)
	n := len(p.Items)
	interval := p.IntervalMs
	if interval <= 0 {
		interval = 4500
	}

	items := make([]ItemView, 0, n)
	for i, it := range p.Items {
		angle := 0.0
		if n > 0 {
			angle = float64(i) * (360.0 / float64(n))
		}
		var iconSVG string
		if it.Icon != "" {
			if raw, ok := core.IconSVG(it.Icon); ok {
				iconSVG = raw
			}
		}
		tag := strings.TrimSpace(it.Tag)
		desc := strings.TrimSpace(it.Desc)
		img := strings.TrimSpace(it.Image)
		items = append(items, ItemView{
			Index:          i,
			Nth:            i + 1,
			AngleDeg:       fmt.Sprintf("%.2fdeg", angle),
			Tag:            tag,
			Title:          it.Title,
			Desc:           desc,
			IconSVG:        iconSVG,
			Image:          img,
			HasTag:         tag != "",
			HasDesc:        desc != "",
			HasIcon:        iconSVG != "",
			HasImage:       img != "",
			HasColor:       strings.TrimSpace(it.Color) != "",
			Color:          strings.TrimSpace(it.Color),
			Badges:         splitBadges(it.Badges),
			HasBadges:      strings.TrimSpace(it.Badges) != "",
			LinkText:       it.LinkText,
			LinkURL:        it.LinkURL,
			HasLink:        strings.TrimSpace(it.LinkURL) != "",
			InitialZ:       0,
			InitialOpacity: 1,
			IsActive:       i == active,
			IsAlt:          i%2 == 1,
		})
	}

	return View{
		Mode:           mode,
		IsRing:         mode == ModeRing,
		IsStory:        mode == ModeStory,
		IsTrack:        mode == ModeTrack,
		IsTree:         mode == ModeTree,
		Count:          n,
		ActiveIndex:    active,
		Autoplay:       p.Autoplay,
		IntervalMs:     interval,
		OrbitSpin:      p.OrbitSpin,
		AmbientHalo:    p.AmbientHalo,
		AccentColor:    p.AccentColor,
		BgImage:        p.BgImage,
		HasBgImage:     p.BgImage != "",
		ScrollCue:      p.ScrollCue,
		HasScrollCue:   p.ScrollCue != "",
		SkipLabel:      p.SkipLabel,
		HasSkipLabel:   p.SkipLabel != "",
		IsTunnel:       mode == ModeTunnel,
		CountFormatted: fmt.Sprintf("%02d", n),
		InitialTag:     initialTagOf(p.Items),
		Items:          items,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "timeline", CompileCSS, BuildView)
}

// initialTagOf 给 tunnel HUD 的初始计数标签：首个节点的 Tag，缺省回落到两位序号。
func initialTagOf(items []Item) string {
	if len(items) > 0 {
		if tag := strings.TrimSpace(items[0].Tag); tag != "" {
			return tag
		}
	}
	return "01"
}

// splitBadges 把「逗号/顿号/斜杠分隔」的特性标签串拆成逐项，模板按项出 <span>。
func splitBadges(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case ',', '，', '、', '/', '|':
			return true
		}
		return false
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if v := strings.TrimSpace(f); v != "" {
			out = append(out, v)
		}
	}
	return out
}
