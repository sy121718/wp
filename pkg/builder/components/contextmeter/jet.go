package contextmeter

import (
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

// SegmentView 是模板侧的一段：序号用于命中 CSS 规则，
// 标签作为该段的可访问名称，数值用于显示与读屏。
type SegmentView struct {
	Index int
	Label string
	Value string
}

// View 是 Jet 模板的点上下文。
type View struct {
	Label    string
	HasLabel bool
	Compact  bool
	Segments []SegmentView

	// AccessibleName 是整体的可访问名称：role="img" 会让读屏忽略子元素，
	// 所以标题、每段标签与数值都拼进这一句，逐段信息才真正可达。
	AccessibleName string
}

// BuildView 把 props 归一成模板数据。总和超上限的历史数据按 clampSegments
// 夹住展示，与编译 CSS 时的口径保持一致。
func BuildView(p *Props) View {
	max := effectiveMax(p)
	segments, err := parseSegments(p.Segments, max)
	if err != nil {
		segments = nil
	}
	segments = clampSegments(segments, max)
	views := make([]SegmentView, 0, len(segments))
	parts := make([]string, 0, len(segments))
	title := p.Label
	if title == "" {
		title = "上下文用量"
	}
	for i, s := range segments {
		views = append(views, SegmentView{
			Index: i + 1,
			Label: s.Label,
			Value: strconv.Itoa(s.Value),
		})
		parts = append(parts, s.Label+" "+strconv.Itoa(s.Value))
	}
	name := title
	if len(parts) > 0 {
		name += "：" + strings.Join(parts, "，")
	}
	return View{
		Label:          p.Label,
		HasLabel:       p.Label != "",
		Compact:        p.Compact,
		Segments:       views,
		AccessibleName: name,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "contextmeter", CompileCSS, BuildView)
}
