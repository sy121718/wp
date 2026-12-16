package producthotspot

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type SpotView struct {
	ID        string
	Title     string
	X         string
	Y         string
	Price     string
	Badge     string
	Image     string
	Href      string
	FlipLeft  bool
	CenterMob bool
	FlipUp    bool
	Initial   bool
}

type View struct {
	Empty       bool
	SceneImage  string
	SceneAlt    string
	TriggerType string
	Spots       []SpotView
}

func BuildView(p *Props) View {
	if p == nil {
		p = &Props{}
	}
	scene := strings.TrimSpace(p.SceneImage)
	if scene == "" {
		return View{Empty: true}
	}
	cur := strings.TrimSpace(p.Currency)
	if cur == "" {
		cur = "¥"
	}
	trig := "click"
	if p.TriggerType == "hover" {
		trig = "hover"
	}
	view := View{
		SceneImage:  scene,
		SceneAlt:    strings.TrimSpace(p.SceneAlt),
		TriggerType: trig,
	}
	for i, sp := range p.Spots {
		title := strings.TrimSpace(sp.Title)
		if title == "" {
			continue
		}
		x := clampPct(sp.X, 50)
		y := clampPct(sp.Y, 50)
		price := strings.TrimSpace(sp.Price)
		if price != "" && !strings.HasPrefix(price, cur) {
			price = cur + price
		}
		href := safeHref(sp.URL)
		if href == "" {
			href = "#"
		}
		view.Spots = append(view.Spots, SpotView{
			ID:        fmt.Sprintf("spot-%d", i+1),
			Title:     title,
			X:         fmt.Sprintf("%.1f", x),
			Y:         fmt.Sprintf("%.1f", y),
			Price:     price,
			Badge:     strings.TrimSpace(sp.Badge),
			Image:     strings.TrimSpace(sp.Image),
			Href:      href,
			FlipLeft:  x > 62,
			CenterMob: x >= 32 && x <= 68,
			FlipUp:    y > 65,
			Initial:   p.OpenFirst && len(view.Spots) == 0,
		})
	}
	return view
}

func clampPct(v, fallback float64) float64 {
	if v == 0 {
		return fallback
	}
	if v < 5 {
		return 5
	}
	if v > 95 {
		return 95
	}
	return v
}

func safeHref(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	low := strings.ToLower(u)
	if strings.HasPrefix(low, "javascript:") || strings.HasPrefix(low, "data:") {
		return ""
	}
	return u
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Empty || len(v.Spots) == 0 {
		return nil, nil
	}
	return []string{"data-product-hotspot"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "product_hotspot", CompileCSS, BuildView)
}
