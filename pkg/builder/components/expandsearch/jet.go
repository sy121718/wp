package expandsearch

import (
	"strconv"

	"go_wp/pkg/builder/core"
)

// CompileCSS 暴露给 core 的样式编译入口。
func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

// View 是模板需要的展示事实；文案由模板用 t 取词，这里不产出成品句。
type View struct {
	Placeholder    string
	HasPlaceholder bool
	DurationData   string
}

// BuildView 把属性归一成模板可直接读取的值。
func BuildView(p *Props) View {
	return View{
		Placeholder:    p.Placeholder,
		HasPlaceholder: p.Placeholder != "",
		DurationData:   strconv.Itoa(effectiveDuration(p)),
	}
}

// DeclareFeatures 让构建期按特征把增强脚本选进产物；没有本组件时脚本不进页面。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-expandsearch", "data-duration"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "expandsearch", CompileCSS, BuildView)
}
