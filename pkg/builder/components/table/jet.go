package table

import (
	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	Caption string

	Headers []string

	Rows [][]string

	HasCaption bool

	HasHeader bool

	HasBody bool

	// 表头位置的两个渲染开关（由 HeaderPosition 解析，模板只认这两个布尔）。
	// HeaderTop：是否输出 thead 列头；HeaderLeft：首列是否渲染成行标题 th[scope=row]。
	HeaderTop  bool
	HeaderLeft bool

	// Editable 只对编辑器画布输出 data-wb-field（就地改文字的字段路径标记）。
	// 发布产物不带编辑标记，见 nodeViewOf。
	Editable bool

	// AriaLabel 是无标题表格的滚动区可访问名称：visitor 可见文案，按请求语言注入。
	AriaLabel string
}

const (
	// TextKeyAria 表格滚动区的可访问名称；与正文组件的富文本表格共用同一语义。
	TextKeyAria     = "tablelabel"
	textFallbackAri = "表格"
)

func (v *View) ApplyI18n(text func(key, fallback string) string) {
	if v == nil {
		return
	}
	if text == nil {
		v.AriaLabel = textFallbackAri
		return
	}
	v.AriaLabel = text(TextKeyAria, textFallbackAri)
}

func BuildView(p *Props) View {
	// 空值等价 top：旧文档不带 headerPosition，渲染结果与改造前一致。
	position := p.HeaderPosition
	if position == "" {
		position = headerTop
	}
	return View{
		AriaLabel:  textFallbackAri,
		Caption:    p.Caption,
		Headers:    p.Headers,
		Rows:       p.Rows,
		HasCaption: p.Caption != "",
		HasHeader:  len(p.Headers) > 0,
		HasBody:    len(p.Rows) > 0,
		// 没有表头文本就没有 thead（与改造前 HasHeader 的行为一致）。
		HeaderTop:  position != headerLeft && position != headerNone && len(p.Headers) > 0,
		HeaderLeft: position == headerLeft || position == headerBoth,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	nv, err := core.AtomViewOf(node, topLevel, ctx, Type, "table", CompileCSS, BuildView)
	if err != nil {
		return nil, err
	}
	// 画布就地编辑用的 data-wb-field 只在预览期输出：编辑器加载的是预览编译，
	// 访客拿到的静态产物不该带编辑标记。
	// RenderContext 不携带编译模式，用 AllowIncomplete 判定 —— 它与
	// CompiledPage.PreviewReadOnly 同源于 `cfg.mode != CompileModePublish`
	// （pkg/builder/builder.go:445/575）。
	if v, ok := nv.V.(View); ok {
		v.Editable = ctx != nil && ctx.AllowIncomplete
		nv.V = v
	}
	return nv, nil
}
