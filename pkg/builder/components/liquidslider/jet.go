package liquidslider

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Min, Max, Value, Step int
	Label                 string
	Name                  string
	// PercentText 是把手在轨道上的百分比位置（模板写进 --sky-lq-pct）。
	PercentText string
	// RatioText 是同一位置的无单位比值（模板写进 --sky-lq-ratio）。
	// 把手与填充的包含块宽度不同（轨道带内缩），两边靠它对齐到同一个点。
	RatioText string
	ValueText string
	ShowValue bool
	// HasHead 在「有标签或显示数值」时才渲染顶部行，避免空行占用间距。
	HasHead bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-liquid-slider"}, nil
}

func BuildView(p *Props) View {
	label := strings.TrimSpace(p.Label)
	pct := percentOf(p)
	return View{
		Min: p.Min, Max: p.Max, Value: p.Value, Step: stepOf(p),
		Label:       label,
		Name:        strings.TrimSpace(p.Name),
		PercentText: strconv.Itoa(pct) + "%",
		RatioText:   strconv.FormatFloat(float64(pct)/100, 'f', 4, 64),
		ValueText:   strconv.Itoa(p.Value),
		ShowValue:   p.ShowValue,
		HasHead:     label != "" || p.ShowValue,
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
	return &core.NodeView{Type: Type, Template: "liquidslider", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
