package table

import (
	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

// CellView 表示单个表格单元格的渲染形态：Kind 为 check/cross 时输出语义 SVG 徽标，
// 为空串时按普通文本安全转义输出。
type CellView struct {
	Text string
	Kind string
}

type View struct {
	CompareSlots   []int
	CompareOptions []CompareOption
	Caption        string

	Headers []string

	Rows [][]string

	CellRows [][]CellView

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
}

type CompareOption struct {
	Index int
	Label string
}

func BuildView(p *Props) View {
	// 空值等价 top：旧文档不带 headerPosition，渲染结果与改造前一致。
	position := p.HeaderPosition
	if position == "" {
		position = headerTop
	}
	badgesOn := p.SemanticBadgesOrDefault()
	cellRows := make([][]CellView, len(p.Rows))
	for ri, row := range p.Rows {
		cells := make([]CellView, len(row))
		for ci, raw := range row {
			kind := ""
			if badgesOn {
				kind = semanticMarkOf(raw)
			}
			cells[ci] = CellView{Text: raw, Kind: kind}
		}
		cellRows[ri] = cells
	}
	view := View{
		Caption:    p.Caption,
		Headers:    p.Headers,
		Rows:       p.Rows,
		CellRows:   cellRows,
		HasCaption: p.Caption != "",
		HasHeader:  len(p.Headers) > 0,
		HasBody:    len(p.Rows) > 0,
		// 没有表头文本就没有 thead（与改造前 HasHeader 的行为一致）。
		HeaderTop:  position != headerLeft && position != headerNone && len(p.Headers) > 0,
		HeaderLeft: position == headerLeft || position == headerBoth,
	}
	if p.CompareColumns >= 2 && p.CompareColumns <= 4 && len(p.Headers) > p.CompareColumns {
		for i := 0; i < p.CompareColumns; i++ {
			view.CompareSlots = append(view.CompareSlots, i)
		}
		for i, label := range p.Headers[1:] {
			view.CompareOptions = append(view.CompareOptions, CompareOption{Index: i + 1, Label: label})
		}
		view.HeaderLeft = true
	}
	return view
}
func (v View) DeclareFeatures() ([]string, []string) {
	if len(v.CompareSlots) > 0 {
		return []string{"data-table-compare"}, []string{"form-select"}
	}
	return nil, nil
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
