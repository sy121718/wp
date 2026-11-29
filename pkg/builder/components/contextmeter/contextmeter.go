package contextmeter

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.contextmeter"

const defaultMax = 100

// maxSegments 是分段数量上限：超过这个数量视觉上无法分辨，
// 也避免一段恶意配置把 CSS 规则撑到失控。
const maxSegments = 12

// segmentColors 是按顺序循环的分段兜底色：先主色，再语义色。
// 每段颜色按固定顺序取值，超过五色再从头循环；不用随机色保证确定性构建。
var segmentColors = []string{
	"var(--sky-c-primary, #2563eb)",
	"var(--sky-c-success, #059669)",
	"var(--sky-c-warning, #f59e0b)",
	"var(--sky-c-danger, #dc2626)",
	"var(--sky-c-info, #2563eb)",
}

type Segment struct {
	// Label 是可访问名称（读屏逐段播报），Value 是占比计算的分子。
	Label string
	Value int
}

type Props struct {
	// Segments 用「标签:数值」逗号分隔，如 "Chat:42,Files:20"。
	Segments string `json:"segments,omitempty" ct:"text,maxlen=300,sec=content,label=分段配置"`

	Label string `json:"label,omitempty" ct:"text,maxlen=100,sec=content,label=标题"`

	Max int `json:"max,omitempty" ct:"int,min=1,max=1000000000,sec=content,label=总量上限"`

	// Compact 为真时只保留色条，隐藏标题与标签文字。
	Compact bool `json:"compact,omitempty" ct:"bool,sec=style,label=紧凑模式"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "上下文用量条",
		Hint:            "按类别分段的占比条",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"segments": "Chat:42,Files:20",
			"label":    "上下文用量",
			"max":      100,
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
		Translatable:  []string{"label"},
	},
}

// effectiveMax 给总量上限取兜底值：小于等于 0（含缺省零值）时按 100 算。
func effectiveMax(p *Props) int {
	if p.Max <= 0 {
		return defaultMax
	}
	return p.Max
}

// parseSegments 把「标签:数值」逗号分隔串拆成段。
// 冒号按最后一个取，标签里允许出现冒号（如 "Q&A:42"）；
// 空项跳过，数值必须是非负整数，段数有上限，总和不得越过总量上限。
func parseSegments(raw string, max int) ([]Segment, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	items := strings.Split(raw, ",")
	out := make([]Segment, 0, len(items))
	total := 0
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		sep := strings.LastIndex(item, ":")
		if sep <= 0 {
			return nil, fmt.Errorf("分段 %q 缺少标签或数值（应为「标签:数值」）", item)
		}
		label := strings.TrimSpace(item[:sep])
		valueText := strings.TrimSpace(item[sep+1:])
		value, err := strconv.Atoi(valueText)
		if err != nil || value < 0 {
			return nil, fmt.Errorf("分段 %q 的数值非法: %q（须为非负整数）", label, valueText)
		}
		// 先判剩余额度再加：既拦下总和越界，也避免极端大数相加溢出。
		if value > max-total {
			return nil, fmt.Errorf("分段总和超过上限 %d", max)
		}
		total += value
		out = append(out, Segment{Label: label, Value: value})
		if len(out) > maxSegments {
			return nil, fmt.Errorf("分段数量超过上限 %d", maxSegments)
		}
	}
	return out, nil
}

func validateExtra(p *Props, nodeID string) (err error) {
	if p.Max < 0 {
		return fmt.Errorf("总量上限不能为负: %d", p.Max)
	}
	if _, err := parseSegments(p.Segments, effectiveMax(p)); err != nil {
		return fmt.Errorf("分段配置非法: %w", err)
	}
	return nil
}

//go:embed contextmeter.css
var contextmeterCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	segments, err := parseSegments(p.Segments, effectiveMax(p))
	if err != nil {
		panic(fmt.Sprintf("contextmeter 分段解析失败: %v", err))
	}
	segments = clampSegments(segments, effectiveMax(p))

	// 每段一条规则，颜色按固定顺序循环；宽度是数值 / 上限的百分比。
	items := make([]map[string]string, 0, len(segments))
	for i, s := range segments {
		items = append(items, map[string]string{
			"index": strconv.Itoa(i + 1),
			"width": fmt.Sprintf("%d%%", s.Value*100/effectiveMax(p)),
			"color": segmentColors[i%len(segmentColors)],
		})
	}
	lists := map[string][]map[string]string{"segments": items}
	vars := map[string]string{
		"compact": core.BoolVar(p.Compact),
	}
	if err := core.ApplyComponentCSSTmplLists(b, sel, contextmeterCSS, vars, lists); err != nil {
		panic(fmt.Sprintf("contextmeter 组件样式解析失败: %v", err))
	}
}

// clampSegments 把总和超过上限的段按顺序夹到上限内，
// 让渲染与校验口径一致（validateExtra 拒绝越界，历史数据仍按夹住的值展示）。
func clampSegments(segments []Segment, max int) []Segment {
	remaining := max
	out := make([]Segment, 0, len(segments))
	for _, s := range segments {
		if s.Value > remaining {
			s.Value = remaining
		}
		remaining -= s.Value
		out = append(out, s)
	}
	return out
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("contextmeter", contextmeterTemplate)
}

//go:embed contextmeter.jet
var contextmeterTemplate string
