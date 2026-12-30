package table

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.table"

const (
	maxCols    = 20
	maxRows    = 200
	maxCellLen = 500
)

// 单元格内线的线型范围。bordered 是旧文档的布尔开关，
// 等价「全部 + 默认 1px 主题色」；显式取值优先于它。
// 表头位置取值。空值等价 top（旧文档不带该字段）。
const (
	headerTop  = "top"
	headerLeft = "left"
	headerBoth = "both"
	headerNone = "none"
)

const (
	borderModeAll        = "all"
	borderModeHorizontal = "horizontal"
	borderModeVertical   = "vertical"
	borderModeNone       = "none"
)

// 主题默认值。这些字符串与改造前写死在 table.css 里的值逐字一致：
// 作者没碰过新控件时，产物必须与旧文档完全相同。
const (
	defaultBorderWidth = "var(--sky-border-width, 1px)"
	defaultBorderColor = "var(--sky-c-border-strong, #d1d5db)"
	defaultHeadBorderW = "2px"
	// 表头分隔线的原始写法（改造前写死在 table.css 里）。
	defaultHeadBorder = defaultHeadBorderW + " solid " + defaultBorderColor
	defaultStripeBg   = "rgba(0,0,0,0.04)"
	defaultHoverBg    = "rgba(0,0,0,0.05)"
)

type Props struct {
	CompareColumns int `json:"compareColumns,omitempty" ct:"int,min=0,max=4,sec=content,label=比较型号数量（0关闭，2至4）"`

	Caption string `json:"caption,omitempty" ct:"text,maxlen=100,sec=content,label=表格标题" l10n:"text"`

	Headers []string `json:"headers,omitempty" l10n:"plain"`

	Rows [][]string `json:"rows,omitempty" ct:"kv,sec=content,label=动态表格行" l10n:"plain"`

	Striped bool `json:"striped,omitempty" ct:"bool,sec=content,label=斑马纹"`

	RowHover bool `json:"rowHover,omitempty" ct:"bool,sec=content,label=行悬停高亮"`

	Bordered bool `json:"bordered,omitempty" ct:"bool,sec=content,label=显示边框"`

	// 表头位置。top=顶部（默认，空值等价）/ left=左侧（首列渲染成行标题 th[scope=row]，
	// 不输出 thead）/ both=顶部 + 左侧 / none=都不输出。
	// left/both 的首列内容仍然来自 Rows[r][0] —— 不新增行标题数组，避免同一份数据两个真源。
	HeaderPosition string `json:"headerPosition,omitempty" ct:"select,top=顶部,left=左侧,both=顶部+左侧,none=无表头,default=top,sec=content,label=表头位置" l10n:"-"`

	// SemanticBadges 控制是否把单元格里的 [check]/✓ 与 [cross]/✗ 渲染为语义图标徽标；
	// 指针缺省视为开启，作者可显式关闭以按纯文本原样输出。
	SemanticBadges *bool `json:"semanticBadges,omitempty" ct:"bool,default=true,sec=content,label=语义对勾叉号徽标"`

	// 表头样式：只覆盖作者改动过的项，其余沿用 table.css 里的基础规则。
	ThBg string `json:"thBg,omitempty" ct:"color,maxlen=200,sec=style,label=表头背景色" l10n:"-"`

	ThColor string `json:"thColor,omitempty" ct:"color,maxlen=200,sec=style,label=表头文字色" l10n:"-"`

	ThFontSize string `json:"thFontSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=表头字号" l10n:"-"`

	ThFontWeight string `json:"thFontWeight,omitempty" ct:"select,400=常规,500=中等,600=半粗,700=粗体,sec=style,label=表头字重" l10n:"-"`

	ThAlign string `json:"thAlign,omitempty" ct:"select,left=左,center=中,right=右,sec=style,label=表头对齐" l10n:"-"`

	ThPad string `json:"thPad,omitempty" ct:"dimension,maxlen=20,sec=style,label=表头内边距" l10n:"-"`

	ThBorderWidth string `json:"thBorderWidth,omitempty" ct:"dimension,maxlen=20,sec=style,label=表头下框线宽" l10n:"-"`

	ThBorderColor string `json:"thBorderColor,omitempty" ct:"color,maxlen=200,sec=style,label=表头下框线色" l10n:"-"`

	// 单元格（tbody td）样式。
	TdColor string `json:"tdColor,omitempty" ct:"color,maxlen=200,sec=style,label=单元格文字色" l10n:"-"`

	TdFontSize string `json:"tdFontSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=单元格字号" l10n:"-"`

	TdAlign string `json:"tdAlign,omitempty" ct:"select,left=左,center=中,right=右,sec=style,label=单元格对齐" l10n:"-"`

	TdPad string `json:"tdPad,omitempty" ct:"dimension,maxlen=20,sec=style,label=单元格内边距" l10n:"-"`

	TdBg string `json:"tdBg,omitempty" ct:"color,maxlen=200,sec=style,label=单元格背景色" l10n:"-"`

	RowHeight string `json:"rowHeight,omitempty" ct:"dimension,maxlen=20,sec=style,label=数据行行高" l10n:"-"`

	// 首列独立对齐（如首列功能名左对齐、其余数据列居中）与 SaaS 对比表主推列高亮。
	FirstColAlign string `json:"firstColAlign,omitempty" ct:"select,left=左,center=中,right=右,sec=style,label=首列独立对齐" l10n:"-"`

	HighlightCol int `json:"highlightCol,omitempty" ct:"int,min=0,max=20,sec=style,label=高亮推荐列序号(0=无)"`

	HighlightColBg string `json:"highlightColBg,omitempty" ct:"color,maxlen=200,sec=style,label=高亮推荐列背景色" l10n:"-"`

	// 标题样式（caption）。
	CaptionFontSize string `json:"captionFontSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=标题字号" l10n:"-"`

	CaptionColor string `json:"captionColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色" l10n:"-"`

	CaptionAlign string `json:"captionAlign,omitempty" ct:"select,left=左,center=中,right=右,sec=style,label=标题对齐" l10n:"-"`

	// 单元格内线：宽度 + 颜色 + 线型 + 线型范围。
	// 表格外框归 core.AdvancedProps.Border（检查器「边框」页的通用外框），
	// 这里只管单元格之间的内线，两者不争同一个属性。
	BorderWidth string `json:"borderWidth,omitempty" ct:"dimension,maxlen=20,sec=border,label=单元格线宽" l10n:"-"`

	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=border,label=单元格线色" l10n:"-"`

	BorderStyle string `json:"borderStyle,omitempty" ct:"select,solid=实线,dashed=虚线,dotted=点线,double=双线,sec=border,label=单元格线型" l10n:"-"`

	BorderMode string `json:"borderMode,omitempty" ct:"select,all=全部,horizontal=仅横线,vertical=仅竖线,none=无,sec=border,label=内线范围" l10n:"-"`

	// 行底色：斑马纹与悬停，空则用默认浅灰。
	StripeColor string `json:"stripeColor,omitempty" ct:"color,maxlen=200,sec=hover,label=斑马纹颜色" l10n:"-"`

	HoverColor string `json:"hoverColor,omitempty" ct:"color,maxlen=200,sec=hover,label=悬停颜色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "表格",
		ContentKeys:     []string{"caption", "headers", "rows"},
		Hint:            "数据表格",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"caption": "数据表格",
			"headers": []any{
				"列一",
				"列二",
			},
			"rows": []any{
				[]any{
					"A",
					"B",
				},
				[]any{
					"C",
					"D",
				},
			},
			"striped":        true,
			"bordered":       true,
			"headerPosition": headerTop,
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	if p.CompareColumns != 0 {
		if p.CompareColumns < 2 || p.CompareColumns > 4 {
			return fmt.Errorf("比较型号数量必须为0或2至4")
		}
		if len(p.Headers) <= p.CompareColumns {
			return fmt.Errorf("比较表需要参数列和至少%d个型号列", p.CompareColumns)
		}
		if p.HeaderPosition == headerLeft || p.HeaderPosition == headerNone {
			return fmt.Errorf("型号比较需要顶部表头")
		}
	}
	if err := checkEnum("表头位置", p.HeaderPosition, headerTop, headerLeft, headerBoth, headerNone); err != nil {
		return err
	}
	if len(p.Headers) > maxCols {
		return fmt.Errorf("表头列数超上限（%d）: %d", maxCols, len(p.Headers))
	}
	if len(p.Rows) > maxRows {
		return fmt.Errorf("数据行数超上限（%d）: %d", maxRows, len(p.Rows))
	}
	for i, h := range p.Headers {
		if h == "" {
			return fmt.Errorf("第 %d 个表头为空", i+1)
		}
		if len(h) > maxCellLen {
			return fmt.Errorf("第 %d 个表头超长（上限 %d）", i+1, maxCellLen)
		}
	}
	for ri, row := range p.Rows {
		if len(row) > maxCols {
			return fmt.Errorf("第 %d 行列数超上限（%d）: %d", ri+1, maxCols, len(row))
		}
		if len(p.Headers) > 0 && len(row) != len(p.Headers) {
			return fmt.Errorf("第 %d 行列数（%d）与表头列数（%d）不一致", ri+1, len(row), len(p.Headers))
		}
		for ci, cell := range row {
			if len(cell) > maxCellLen {
				return fmt.Errorf("第 %d 行第 %d 列文本超长（上限 %d）", ri+1, ci+1, maxCellLen)
			}
		}
	}

	// 颜色与尺寸走与其它组件一致的安全值闸门：它们最终直接进 CSS 声明，
	// 不能在这里放过能提前结束声明或引入外部资源的字符。
	for _, f := range []struct {
		name  string
		value string
	}{
		{"表头背景色", p.ThBg}, {"表头文字色", p.ThColor}, {"表头下框线色", p.ThBorderColor},
		{"单元格文字色", p.TdColor}, {"单元格背景色", p.TdBg},
		{"标题颜色", p.CaptionColor}, {"单元格线色", p.BorderColor},
		{"斑马纹颜色", p.StripeColor}, {"悬停颜色", p.HoverColor},
		{"高亮推荐列背景色", p.HighlightColBg},
	} {
		if f.value != "" && (!core.IsSafeCSSValue(f.value) || len(f.value) > 200) {
			return fmt.Errorf("无效的%s: %q", f.name, f.value)
		}
	}
	for _, f := range []struct {
		name  string
		value string
	}{
		{"表头字号", p.ThFontSize}, {"表头内边距", p.ThPad}, {"表头下框线宽", p.ThBorderWidth},
		{"单元格字号", p.TdFontSize}, {"单元格内边距", p.TdPad}, {"数据行行高", p.RowHeight},
		{"标题字号", p.CaptionFontSize}, {"单元格线宽", p.BorderWidth},
	} {
		if f.value != "" && (!core.IsSafeCSSValue(f.value) || len(f.value) > 20) {
			return fmt.Errorf("无效的%s: %q", f.name, f.value)
		}
	}

	// select 的取值域在控件声明里已经是封闭集合；这里再挡一次，
	// 让手写 JSON / MCP 写入的错误值在编译前就报错，而不是静默丢弃。
	if err = checkEnum("内线范围", p.BorderMode, borderModeAll, borderModeHorizontal, borderModeVertical, borderModeNone); err != nil {
		return err
	}
	if err = checkEnum("单元格线型", p.BorderStyle, "solid", "dashed", "dotted", "double"); err != nil {
		return err
	}
	if err = checkEnum("表头字重", p.ThFontWeight, "400", "500", "600", "700"); err != nil {
		return err
	}
	if err = checkEnum("表头对齐", p.ThAlign, "left", "center", "right"); err != nil {
		return err
	}
	if err = checkEnum("单元格对齐", p.TdAlign, "left", "center", "right"); err != nil {
		return err
	}
	if err = checkEnum("首列独立对齐", p.FirstColAlign, "left", "center", "right"); err != nil {
		return err
	}
	if p.HighlightCol < 0 || p.HighlightCol > maxCols {
		return fmt.Errorf("高亮推荐列序号超出范围（0~%d）: %d", maxCols, p.HighlightCol)
	}
	return checkEnum("标题对齐", p.CaptionAlign, "left", "center", "right")
}

// SemanticBadgesOrDefault 返回是否启用单元格语义标记渲染（缺省开启，显式 false 关闭）。
func (p *Props) SemanticBadgesOrDefault() bool {
	if p == nil || p.SemanticBadges == nil {
		return true
	}
	return *p.SemanticBadges
}

func checkEnum(name, value string, allowed ...string) error {
	if value == "" {
		return nil
	}
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return fmt.Errorf("无效的%s: %q（可选: %s）", name, value, strings.Join(allowed, "/"))
}

//go:embed table.css
var tableCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	// 有没有线只看线型范围：作者显式选过就以他的为准，
	// 没选过才回落到旧的 bordered 布尔。
	mode := p.BorderMode
	if mode == "" {
		if p.Bordered || p.BorderWidth != "" || p.BorderColor != "" || p.BorderStyle != "" {
			mode = borderModeAll
		} else {
			mode = borderModeNone
		}
	}
	// 线宽写 0 就是「真的不要线」：不能因为范围还选着「全部」就退回默认 1px，
	// 那正是上一轮「设 0 还有线」的来源。
	linesOn := mode != borderModeNone && !isZeroLength(p.BorderWidth)
	spec := borderSpec(p.BorderWidth, p.BorderStyle, p.BorderColor)

	// 表头分隔线只有这一份来源，判据一律用**计算后的 mode**，不读原始字段：
	// BorderMode 为空时它已经按 bordered 回落成 none，用原始字段会漏掉
	// 「取消勾选显示边框」这条最常见的路径（表头会留下一条 2px 灰线）。
	//
	// 空串表示「这条声明根本不产出」（模板里空值丢整条声明），比写 none 更干净。
	//
	// 优先级：作者对表头线的显式设置 > 内线模式 > 默认 2px。
	thBorder := defaultHeadBorder
	switch {
	case p.ThBorderWidth != "" && isZeroLength(p.ThBorderWidth):
		// 作者把表头线本身写 0：不产出声明。
		thBorder = ""
	case p.ThBorderWidth != "" || p.ThBorderColor != "":
		// 作者自定义表头线：任何模式都尊重，这是比「模式」更具体的意图。
		thBorder = orDefault(p.ThBorderWidth, defaultHeadBorderW) + " solid " +
			orDefault(p.ThBorderColor, defaultBorderColor)
	case mode != borderModeAll || isZeroLength(p.BorderWidth):
		// 仅横线 / 仅竖线 / 无：表头不再压默认 2px 灰线。仅横线时表头下框线
		// 由 border_horizontal 的 border_spec 统一给出，宽度颜色与其余横线一致。
		thBorder = ""
	}

	thStyled := p.ThBg != "" || p.ThColor != "" || p.ThFontSize != "" ||
		p.ThFontWeight != "" || p.ThAlign != "" || p.ThPad != ""
	tdStyled := p.TdBg != "" || p.TdColor != "" || p.TdFontSize != "" ||
		p.TdAlign != "" || p.TdPad != ""
	captionStyled := p.CaptionColor != "" || p.CaptionFontSize != "" || p.CaptionAlign != ""

	// 行标题（左侧表头）。两个开关分开给，是为了让「没设 left 的旧文档」
	// 一条新规则都不多产出：样式产物保持逐字节一致。
	headLeft := p.HeaderPosition == headerLeft || p.HeaderPosition == headerBoth

	highlightOn := p.HighlightCol >= 1 && p.HighlightCol <= maxCols
	highlightIdx := "1"
	if highlightOn {
		highlightIdx = strconv.Itoa(p.HighlightCol)
	}
	highlightBg := orDefault(p.HighlightColBg, "color-mix(in srgb, var(--sky-c-primary, #2563eb) 7%, var(--sky-c-surface, #fff))")
	highlightHeadBg := orDefault(p.HighlightColBg, "color-mix(in srgb, var(--sky-c-primary, #2563eb) 14%, var(--sky-c-surface, #fff))")

	vars := map[string]string{
		"striped":   core.BoolVar(p.Striped),
		"compare":   core.BoolVar(p.CompareColumns >= 2),
		"rowHover":  core.BoolVar(p.RowHover),
		"stripe_bg": orDefault(p.StripeColor, defaultStripeBg),
		"hover_bg":  orDefault(p.HoverColor, defaultHoverBg),

		"caption_styled":    core.BoolVar(captionStyled),
		"caption_color":     p.CaptionColor,
		"caption_font_size": p.CaptionFontSize,
		"caption_align":     p.CaptionAlign,

		"th_styled":    core.BoolVar(thStyled),
		"th_bg":        p.ThBg,
		"th_color":     p.ThColor,
		"th_font_size": p.ThFontSize,
		"th_weight":    p.ThFontWeight,
		"th_align":     p.ThAlign,
		"th_pad":       p.ThPad,

		"th_border": thBorder,

		"td_styled":    core.BoolVar(tdStyled),
		"td_bg":        p.TdBg,
		"td_color":     p.TdColor,
		"td_font_size": p.TdFontSize,
		"td_align":     p.TdAlign,
		"td_pad":       p.TdPad,
		"row_height":   p.RowHeight,

		"header_left":        core.BoolVar(headLeft),
		"header_left_styled": core.BoolVar(headLeft && thStyled),

		"first_col_styled": core.BoolVar(p.FirstColAlign != ""),
		"first_col_align":  p.FirstColAlign,

		"highlight_on":      core.BoolVar(highlightOn),
		"highlight_idx":     highlightIdx,
		"highlight_bg":      highlightBg,
		"highlight_head_bg": highlightHeadBg,

		"has_marks": core.BoolVar(hasSemanticMarks(p)),

		"border_on":         core.BoolVar(linesOn && mode == borderModeAll),
		"border_horizontal": core.BoolVar(linesOn && mode == borderModeHorizontal),
		"border_vertical":   core.BoolVar(linesOn && mode == borderModeVertical),
		"border_spec":       spec,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, tableCSS, vars); err != nil {
		core.ReportCSSCompileFailure("table", err)
	}
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

// semanticMarkOf 识别轻量语义标记：支持 [check]/✓/✔ 与 [cross]/✗/✘。
// 返回 "check"、"cross" 或空串（普通文本）。
func semanticMarkOf(raw string) string {
	trimmed := strings.TrimSpace(raw)
	switch {
	case strings.EqualFold(trimmed, "[check]"), trimmed == "✓", trimmed == "✔":
		return "check"
	case strings.EqualFold(trimmed, "[cross]"), trimmed == "✗", trimmed == "✘":
		return "cross"
	default:
		return ""
	}
}

func hasSemanticMarks(p *Props) bool {
	if !p.SemanticBadgesOrDefault() {
		return false
	}
	for _, row := range p.Rows {
		for _, cell := range row {
			if semanticMarkOf(cell) != "" {
				return true
			}
		}
	}
	return false
}

// borderSpec 拼出 border 简写。缺项补默认值，且默认值与改造前写死的值相同，
// 所以旧文档（bordered=true）的产物字节不变。
func borderSpec(width, style, color string) string {
	return orDefault(width, defaultBorderWidth) + " " +
		orDefault(style, "solid") + " " +
		orDefault(color, defaultBorderColor)
}

// isZeroLength 判定「作者把宽度写成了 0」。
// 只认纯数字 + 常见长度单位：var()/calc() 这类交给浏览器求值，一律当作非零，
// 不能因为认不出来就把用户的线悄悄删掉。
func isZeroLength(v string) bool {
	s := strings.TrimSpace(v)
	if s == "" {
		return false
	}
	for _, unit := range []string{"px", "rem", "em", "%", "pt", "vw", "vh", "ch", "ex"} {
		if strings.HasSuffix(s, unit) {
			s = strings.TrimSuffix(s, unit)
			break
		}
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	f, err := strconv.ParseFloat(s, 64)
	return err == nil && f == 0
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("table", tableTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{Fns: []string{"initTableCompare"}, Feats: []string{"data-table-compare"}, Source: compareJS, DeferViewport: true})
}

//go:embed table.html
var tableTemplate string

//go:embed assets/enhance.js
var compareJS string
