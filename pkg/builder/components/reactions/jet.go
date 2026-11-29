package reactions

import "go_wp/pkg/builder/core"

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

// ReactionView 是单个表情按钮的展示事实：Emoji 与 CountText 由模板转义输出。
type ReactionView struct {
	Emoji     string
	Count     int
	CountText string
}

type View struct {
	Items       []ReactionView
	ActiveIndex int
}

// BuildView 把 props 转成模板视图。解析错误在 Validate 阶段已拦住，渲染期
// 再遇到非法输入只返回空集合，不把半成品 HTML 交给发布产物。
func BuildView(p *Props) View {
	items, err := parseItems(p.Items)
	if err != nil {
		return View{ActiveIndex: -1}
	}
	if len(items) == 0 {
		return View{ActiveIndex: -1}
	}
	active := p.ActiveIndex
	if active < 0 || active >= len(items) {
		active = -1
	}
	return View{Items: items, ActiveIndex: active}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "reactions", CompileCSS, BuildView)
}
