package spacer

import (
	_ "embed"
	"fmt"

	"go_wp/pkg/builder/core"
)

//go:embed spacer.css
var spacerCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	h := p.Advanced.Height
	// 三端高度全空时 spacer 是 0×0，画布点不中；data-sky-id 只存在于编辑器画布，
	// 所以最小命中区按空端逐端输出，发布产物仍保留作者高度（可为 0）。
	baseEmpty := h.Effective(0) == ""
	vars := map[string]string{
		"canvasHit":       core.BoolVar(baseEmpty),
		"canvasHitTablet": core.BoolVar(baseEmpty && h.Effective(1) != ""),
		"canvasHitMobile": core.BoolVar(baseEmpty && h.Effective(2) != ""),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, spacerCSS, vars); err != nil {
		panic(fmt.Sprintf("spacer 组件样式解析失败: %v", err))
	}
}

type View struct{}

func BuildView(p *Props) View {
	return View{}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "spacer", CompileCSS, BuildView)
}
