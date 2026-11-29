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
	Percent               int
	// PercentText / ValueText 是模板直接读的字符串：Jet 不方便在模板里拼 int+%。
	PercentText string
	ValueText   string
	ShowValue   bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-liquid-slider"}, nil
}

func BuildView(p *Props) View {
	pct := percentOf(p)
	return View{
		Min: p.Min, Max: p.Max, Value: p.Value, Step: stepOf(p),
		Label: strings.TrimSpace(p.Label), Name: strings.TrimSpace(p.Name),
		Percent: pct, PercentText: strconv.Itoa(pct) + "%",
		ValueText: strconv.Itoa(p.Value), ShowValue: p.ShowValue,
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
