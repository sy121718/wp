package rangeslider

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Min, Max, Low, High, Step int
	Prefix                    string
	LowName, HighName         string
	// LowPct/HighPct 是两端在轨道上的百分比位置，模板直接写进 CSS 变量。
	LowPct, HighPct string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-range-slider"}, nil
}

func BuildView(p *Props) View {
	span := p.Max - p.Min
	pct := func(v int) string {
		if span <= 0 {
			return "0%"
		}
		return strconv.Itoa((v-p.Min)*100/span) + "%"
	}
	return View{
		Min: p.Min, Max: p.Max, Low: p.Low, High: p.High, Step: stepOf(p),
		Prefix:  strings.TrimSpace(p.Prefix),
		LowName: strings.TrimSpace(p.LowName), HighName: strings.TrimSpace(p.HighName),
		LowPct: pct(p.Low), HighPct: pct(p.High),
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
	return &core.NodeView{Type: Type, Template: "rangeslider", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
