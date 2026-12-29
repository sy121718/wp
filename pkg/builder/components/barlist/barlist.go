// Package barlist 实现纯静态水平条形排行 / 分段占比图组件（零 JS、无内联 style）。
package barlist

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.barlist"

const (
	ModeBars    = "bars"
	ModeSegment = "segment"

	maxItems    = 30
	maxLabelLen = 100
	maxValueLen = 40
)

type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`

	Value float64 `json:"value,omitempty"`

	DisplayValue string `json:"displayValue,omitempty" l10n:"plain"`

	Href string `json:"href,omitempty" l10n:"-"`
}

type Props struct {
	Title string `json:"title,omitempty" ct:"text,maxlen=100,sec=content,label=标题" l10n:"plain"`

	Mode string `json:"mode,omitempty" ct:"select,bars=水平条形排行,segment=单行分段占比,default=bars,sec=layout,label=展示模式" l10n:"-"`

	Items []Item `json:"items,omitempty"`

	ShowPercent bool `json:"showPercent,omitempty" ct:"bool,sec=content,label=显示占比百分比"`

	Palette string `json:"palette,omitempty" ct:"select,=跟随主题主色,primary=主色,secondary=辅色,accent=强调色,success=成功,warning=警告,danger=危险,neutral=中性,sec=style,label=语义色板" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=条形主色覆盖" l10n:"-"`

	BarHeight string `json:"barHeight,omitempty" ct:"dimension,maxlen=20,sec=style,label=条形高度" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "条形分布图",
		ContentKeys:     []string{"title", "items"},
		Hint:            "水平条形排行或分段占比条",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"title":       "访问来源分布",
			"mode":        ModeBars,
			"showPercent": true,
			"items": []any{
				map[string]any{"label": "自然搜索", "value": 540},
				map[string]any{"label": "直接访问", "value": 280},
				map[string]any{"label": "外部推荐", "value": 180},
			},
		},
		TypeName:      Type,
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 条形分布图至少需要 1 项数据", core.ErrIncompleteNode)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("条形分布图项数不能超过 %d", maxItems)
	}
	if err := core.ValidateColorPalette(p.Palette); err != nil {
		return err
	}
	switch strings.TrimSpace(p.Mode) {
	case "", ModeBars, ModeSegment:
	default:
		return fmt.Errorf("无效的展示模式: %q", p.Mode)
	}
	if p.BarHeight != "" && !core.IsSafeCSSValue(p.BarHeight) {
		return fmt.Errorf("无效的条形高度: %q", p.BarHeight)
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Label) == "" {
			return fmt.Errorf("第 %d 项标签不能为空", i+1)
		}
		if len([]rune(it.Label)) > maxLabelLen {
			return fmt.Errorf("第 %d 项标签超过 %d 字符", i+1, maxLabelLen)
		}
		if len([]rune(it.DisplayValue)) > maxValueLen {
			return fmt.Errorf("第 %d 项展示数值超过 %d 字符", i+1, maxValueLen)
		}
		if it.Value < 0 {
			return fmt.Errorf("第 %d 项数值不能为负: %v", i+1, it.Value)
		}
		if u := strings.TrimSpace(it.Href); u != "" && !core.IsSafeURL(u) {
			return fmt.Errorf("第 %d 项链接非法: %q", i+1, it.Href)
		}
	}
	return nil
}

var segmentColors = []string{
	"var(--sky-c-primary, #2563eb)",
	"var(--sky-c-accent, #38bdf8)",
	"var(--sky-c-success, #16a34a)",
	"var(--sky-c-warning, #f59e0b)",
	"var(--sky-c-secondary, #64748b)",
	"var(--sky-c-danger, #dc2626)",
}

//go:embed barlist.css
var barlistCSS string

func effectiveMode(v string) string {
	if strings.TrimSpace(v) == ModeSegment {
		return ModeSegment
	}
	return ModeBars
}

func computeShares(items []Item) (maxVal, totalVal float64) {
	for _, it := range items {
		if it.Value > maxVal {
			maxVal = it.Value
		}
		totalVal += it.Value
	}
	return maxVal, totalVal
}

func barHeightOrDefault(p *Props) string {
	if h := strings.TrimSpace(p.BarHeight); h != "" {
		return h
	}
	if effectiveMode(p.Mode) == ModeSegment {
		return "12px"
	}
	return "28px"
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	mode := effectiveMode(p.Mode)
	maxVal, totalVal := computeShares(p.Items)

	itemRules := make([]map[string]string, 0, len(p.Items))
	for i, it := range p.Items {
		var widthPct float64
		if mode == ModeSegment {
			if totalVal > 0 {
				widthPct = it.Value * 100 / totalVal
			}
		} else if maxVal > 0 {
			widthPct = it.Value * 100 / maxVal
		}
		itemRules = append(itemRules, map[string]string{
			"idx":   strconv.Itoa(i),
			"pct":   fmt.Sprintf("%.1f%%", widthPct),
			"color": segmentColors[i%len(segmentColors)],
		})
	}

	vars := map[string]string{
		"accent":      core.ResolvePaletteColor(p.Palette, p.AccentColor),
		"barHeight":   barHeightOrDefault(p),
		"modeBars":    core.BoolVar(mode == ModeBars),
		"modeSegment": core.BoolVar(mode == ModeSegment),
	}
	lists := map[string][]map[string]string{
		"items": itemRules,
	}
	if err := core.ApplyComponentCSSTmplLists(b, sel, barlistCSS, vars, lists); err != nil {
		core.ReportCSSCompileFailure("barlist", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-barlist-title", "label": "sky-barlist-name", "value": "sky-barlist-val"})
	core.RegisterTemplate("barlist", barlistTemplate)
}

//go:embed barlist.html
var barlistTemplate string
