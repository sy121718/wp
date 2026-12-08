package statcard

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	Label      string
	HasLabel   bool
	Value      string
	Prefix     string
	Suffix     string
	Delta      string
	HasDelta   bool
	DeltaTone  string
	HelpText   string
	HasHelp    bool
	IconInner  string
	HasIcon    bool
	HasSpark   bool
	SparkLine  string
	SparkArea  string
	SparkAria  string
	ClipID     string
}

func BuildView(p *Props) View {
	return buildViewForNode(p, "")
}

func buildViewForNode(p *Props, nodeID string) View {
	deltaTone := strings.TrimSpace(p.DeltaTone)
	switch deltaTone {
	case DeltaDown, DeltaFlat:
	default:
		deltaTone = DeltaUp
	}

	var iconInner string
	if p.Icon != "" {
		if inner, ok := core.IconInner(p.Icon); ok {
			iconInner = inner
		}
	}

	vals, _ := parseSparkline(p.Sparkline)
	linePts, areaPts := buildSparkGeometry(vals)
	sparkAria := strings.TrimSpace(p.Label)
	if sparkAria == "" {
		sparkAria = "趋势"
	}

	return View{
		Label:     p.Label,
		HasLabel:  strings.TrimSpace(p.Label) != "",
		Value:     p.Value,
		Prefix:    p.Prefix,
		Suffix:    p.Suffix,
		Delta:     p.Delta,
		HasDelta:  strings.TrimSpace(p.Delta) != "",
		DeltaTone: deltaTone,
		HelpText:  p.HelpText,
		HasHelp:   strings.TrimSpace(p.HelpText) != "",
		IconInner: iconInner,
		HasIcon:   iconInner != "",
		HasSpark:  linePts != "",
		SparkLine: linePts,
		SparkArea: areaPts,
		SparkAria: sparkAria + " 趋势图",
		ClipID:    nodeID,
	}
}

func buildSparkGeometry(vals []float64) (linePts, areaPts string) {
	if len(vals) < 2 {
		return "", ""
	}
	const (
		width  = 120.0
		height = 32.0
		padY   = 3.0
	)
	minV, maxV := vals[0], vals[0]
	for _, v := range vals[1:] {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	span := maxV - minV
	usableH := height - padY*2
	pts := make([]string, 0, len(vals))
	for i, v := range vals {
		x := float64(i) * width / float64(len(vals)-1)
		var y float64
		if span == 0 {
			y = height / 2
		} else {
			y = padY + usableH*(1.0-(v-minV)/span)
		}
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", x, y))
	}
	linePts = strings.Join(pts, " ")
	areaPts = fmt.Sprintf("0.0,%.1f %s %.1f,%.1f", height, linePts, width, height)
	return linePts, areaPts
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "statcard", CompileCSS, func(p *Props) View {
		id := ""
		if node != nil {
			id = node.ID
		}
		return buildViewForNode(p, id)
	})
}
