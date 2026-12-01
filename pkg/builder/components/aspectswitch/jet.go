package aspectswitch

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type RatioView struct {
	Key    string
	Label  string
	Width  int
	Height int
	Active bool
}

type View struct {
	Src    string
	Alt    string
	Label  string
	Ratios []RatioView
	// DefaultW/H 是默认画幅的像素尺寸（内联给初始状态）。
	DefaultW int
	DefaultH int
}

// DeclareFeatures 把增强脚本要读的属性登记进编译期特征表。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-aspect-switch"}, nil
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	area := areaOf(p)
	def := strings.TrimSpace(p.Ratio)
	if _, ok := ratios[def]; !ok {
		def = "4:3"
	}
	views := make([]RatioView, 0, 3)
	for _, key := range []string{"4:3", "1:1", "3:4"} {
		w, h := sizes(area, key)
		views = append(views, RatioView{Key: key, Label: key, Width: w, Height: h, Active: key == def})
	}
	dw, dh := sizes(area, def)
	label := strings.TrimSpace(p.Label)
	if label == "" {
		label = "画幅"
	}
	return View{
		Src: strings.TrimSpace(p.Src), Alt: strings.TrimSpace(p.Alt),
		Label: label, Ratios: views, DefaultW: dw, DefaultH: dh,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	core.ApplyI18n(&view, ctx)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "aspectswitch", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
