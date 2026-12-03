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
	IsActive bool
	IsAlt    bool
}

type View struct {
	Mode          string
	IsRing        bool
	IsStory       bool
	IsTrack       bool
	IsTree        bool
	Count         int
	ActiveIndex   int
	Autoplay      bool
	IntervalMs    int
	Items         []ItemView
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
			Index:    i,
			Nth:      i + 1,
			AngleDeg: fmt.Sprintf("%.2fdeg", angle),
			Tag:      tag,
			Title:    it.Title,
			Desc:     desc,
			IconSVG:  iconSVG,
			Image:    img,
			HasTag:   tag != "",
			HasDesc:  desc != "",
			HasIcon:  iconSVG != "",
			HasImage: img != "",
			IsActive: i == active,
			IsAlt:    i%2 == 1,
		})
	}

	return View{
		Mode:        mode,
		IsRing:      mode == ModeRing,
		IsStory:     mode == ModeStory,
		IsTrack:     mode == ModeTrack,
		IsTree:      mode == ModeTree,
		Count:       n,
		ActiveIndex: active,
		Autoplay:    p.Autoplay,
		IntervalMs:  interval,
		Items:       items,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "timeline", CompileCSS, BuildView)
}
