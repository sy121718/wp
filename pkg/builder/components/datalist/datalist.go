// Package datalist 实现纯静态语义键值对详情列表组件（<dl>/<dt>/<dd>）。
package datalist

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.datalist"

const (
	LayoutHorizontal = "horizontal"
	LayoutGrid       = "grid"
	LayoutStacked    = "stacked"

	maxItems    = 60
	maxLabelLen = 80
	maxValueLen = 240
	maxNoteLen  = 160
)

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`

	Text string `json:"text,omitempty" l10n:"plain"`

	Note string `json:"note,omitempty" l10n:"plain"`

	Highlight bool `json:"highlight,omitempty"`
}

type Props struct {
	Title string `json:"title,omitempty" ct:"text,maxlen=100,sec=content,label=标题" l10n:"plain"`

	Items []Item `json:"items,omitempty"`

	Layout string `json:"layout,omitempty" ct:"select,horizontal=左右对齐,grid=多列网格,stacked=上下堆叠,default=horizontal,sec=layout,label=排列方式" l10n:"-"`

	Columns int `json:"columns,omitempty" ct:"int,min=1,max=4,default=2,sec=layout,label=网格列数,showif=layout:grid"`

	Dividers bool `json:"dividers,omitempty" ct:"bool,sec=style,label=显示分割线"`

	Striped bool `json:"striped,omitempty" ct:"bool,sec=style,label=斑马纹"`

	Palette string `json:"palette,omitempty" ct:"select,=跟随主题主色,primary=主色,secondary=辅色,accent=强调色,success=成功,warning=警告,danger=危险,neutral=中性,sec=style,label=语义色板" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=强调色覆盖" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "详情键值表",
		ContentKeys:     []string{"title", "items"},
		Hint:            "参数规格与结构化键值清单",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"title":    "产品参数",
			"layout":   LayoutHorizontal,
			"dividers": true,
			"items": []any{
				map[string]any{"label": "主体材质", "text": "航空级铝合金"},
				map[string]any{"label": "防护等级", "text": "IP68"},
				map[string]any{"label": "质保周期", "text": "3 年质保", "highlight": true},
			},
		},
		TypeName:      Type,
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 详情列表至少需要 1 项数据", core.ErrIncompleteNode)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("详情列表项数不能超过 %d", maxItems)
	}
	if err := core.ValidateColorPalette(p.Palette); err != nil {
		return err
	}
	switch strings.TrimSpace(p.Layout) {
	case "", LayoutHorizontal, LayoutGrid, LayoutStacked:
	default:
		return fmt.Errorf("无效的排列方式: %q", p.Layout)
	}
	if p.Columns < 0 || p.Columns > 4 {
		return fmt.Errorf("网格列数须在 1~4 之间: %d", p.Columns)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("第 %d 项标签不能为空", i+1)
		}
		if len([]rune(it.Label)) > maxLabelLen {
			return fmt.Errorf("第 %d 项标签超过 %d 字符", i+1, maxLabelLen)
		}
		if len([]rune(it.Text)) > maxValueLen {
			return fmt.Errorf("第 %d 项数值超过 %d 字符", i+1, maxValueLen)
		}
		if len([]rune(it.Note)) > maxNoteLen {
			return fmt.Errorf("第 %d 项补充说明超过 %d 字符", i+1, maxNoteLen)
		}
	}
	return nil
}

//go:embed datalist.css
var datalistCSS string

func effectiveLayout(v string) string {
	switch strings.TrimSpace(v) {
	case LayoutGrid, LayoutStacked:
		return strings.TrimSpace(v)
	default:
		return LayoutHorizontal
	}
}

func effectiveColumns(p *Props) int {
	if p.Columns >= 1 && p.Columns <= 4 {
		return p.Columns
	}
	return 2
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	layout := effectiveLayout(p.Layout)
	cols := effectiveColumns(p)
	vars := map[string]string{
		"accent":           core.ResolvePaletteColor(p.Palette, p.AccentColor),
		"columns":          strconv.Itoa(cols),
		"layoutHorizontal": core.BoolVar(layout == LayoutHorizontal),
		"layoutGrid":       core.BoolVar(layout == LayoutGrid),
		"layoutStacked":    core.BoolVar(layout == LayoutStacked),
		"dividers":         core.BoolVar(p.Dividers),
		"striped":          core.BoolVar(p.Striped),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, datalistCSS, vars); err != nil {
		core.ReportCSSCompileFailure("datalist", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-datalist-title", "label": "sky-datalist-term", "value": "sky-datalist-val"})
	core.RegisterTemplate("datalist", datalistTemplate)
}

//go:embed datalist.html
var datalistTemplate string
