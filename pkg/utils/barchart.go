package utils

import (
	"math"
	"strings"
)

const (
	barChartWidth    = 900
	barChartAxisY    = 135.0
	barChartGap      = 2
	barChartMaxWidth = 68
	barChartLabelMax = 7
)

// BarChartPoint 描述服务端预计算好的单日/单周期 SVG 柱图几何坐标（900x180 画布，基线 Y=135）。
type BarChartPoint struct {
	Label         string
	AxisLabel     string
	Value         float64
	ValueText     string
	Secondary     float64
	SecondaryText string
	HeightPct     int
	SecondaryPct  int
	X             int
	BarWidth      int
	BarY          float64
	BarHeight     float64
	SecX          int
	SecWidth      int
	SecY          float64
	SecHeight     float64
	LabelX        int
	LabelAnchor   string
	ShowLabel     bool
}

// ClampPct 返回 [0, 100] 区间内的百分比，分母非正时返回 0。
func ClampPct(part, total float64) float64 {
	if total <= 0 || part <= 0 {
		return 0
	}
	pct := part * 100 / total
	if pct > 100 {
		return 100
	}
	return math.Round(pct*10) / 10
}

// ShareBarWidth 返回横向对比条的 SVG 宽度（0..100），正值保底 4% 避免极细值不可见。
func ShareBarWidth(value, max float64) float64 {
	if max <= 0 || value <= 0 {
		return 0
	}
	pct := value * 100 / max
	if pct < 4 {
		return 4
	}
	if pct > 100 {
		return 100
	}
	return math.Round(pct*10) / 10
}

// StackedSegmentLayout 将多个非负分量归一为 [0, 100] SVG 堆叠条的每段宽度与横坐标起点。
func StackedSegmentLayout(values []float64) (widths, offsets []float64) {
	n := len(values)
	widths = make([]float64, n)
	offsets = make([]float64, n)
	if n == 0 {
		return widths, offsets
	}
	var total float64
	for _, v := range values {
		if v > 0 {
			total += v
		}
	}
	if total <= 0 {
		return widths, offsets
	}
	var cur float64
	for i, v := range values {
		offsets[i] = math.Round(cur*10) / 10
		if v <= 0 {
			continue
		}
		w := v * 100 / total
		cur += w
		widths[i] = math.Round(w*10) / 10
	}
	return widths, offsets
}

func chartHeightPct(val, maxVal float64) int {
	if maxVal <= 0 || val <= 0 {
		return 0
	}
	pct := int(math.Round(val * 100 / maxVal))
	if pct < 4 {
		return 4
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func shortAxisLabel(label string) string {
	s := strings.TrimSpace(label)
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		return s[5:10]
	}
	return s
}

// LayoutBarChart 为 900x180 SVG 趋势图计算柱宽、位置、高度与稀疏横轴标签。
func LayoutBarChart(points []BarChartPoint) []BarChartPoint {
	n := len(points)
	if n == 0 {
		return nil
	}
	out := make([]BarChartPoint, n)
	copy(out, points)

	hasSecondary := false
	var maxPrimary, maxSecondary float64
	for _, p := range out {
		if p.Value > maxPrimary {
			maxPrimary = p.Value
		}
		if p.Secondary > 0 || p.SecondaryText != "" {
			hasSecondary = true
		}
		if p.Secondary > maxSecondary {
			maxSecondary = p.Secondary
		}
	}
	// 同轴展示双金额指标（如销售额与净利润）时共用较高峰值保持比例真实；
	// 若单组仅第二组非零或量级接近，取二者极大值作为统一满量程。
	scaleMax := maxPrimary
	if hasSecondary && maxSecondary > scaleMax {
		scaleMax = maxSecondary
	}

	step := barChartWidth / n
	if step < 1 {
		step = 1
	}
	slotWidth := step - barChartGap
	if slotWidth < 2 {
		slotWidth = 2
	}
	if slotWidth > barChartMaxWidth {
		slotWidth = barChartMaxWidth
	}
	labelEvery := (n + barChartLabelMax - 1) / barChartLabelMax
	lastThinned := ((n - 1) / labelEvery) * labelEvery

	for i := range out {
		if out[i].AxisLabel == "" {
			out[i].AxisLabel = shortAxisLabel(out[i].Label)
		}
		hp := chartHeightPct(out[i].Value, scaleMax)
		out[i].HeightPct = hp
		h := float64(hp) * barChartAxisY / 100.0
		out[i].BarHeight = math.Round(h*10) / 10
		out[i].BarY = math.Round((barChartAxisY-h)*10) / 10

		slotX := i*step + (step-slotWidth)/2
		if hasSecondary && slotWidth >= 6 {
			w1 := (slotWidth - 1) / 2
			w2 := slotWidth - 1 - w1
			if w1 < 2 {
				w1 = 2
			}
			if w2 < 2 {
				w2 = 2
			}
			out[i].X = slotX
			out[i].BarWidth = w1
			out[i].SecX = slotX + w1 + 1
			out[i].SecWidth = w2
			sp := chartHeightPct(out[i].Secondary, scaleMax)
			out[i].SecondaryPct = sp
			sh := float64(sp) * barChartAxisY / 100.0
			out[i].SecHeight = math.Round(sh*10) / 10
			out[i].SecY = math.Round((barChartAxisY-sh)*10) / 10
		} else {
			out[i].X = slotX
			out[i].BarWidth = slotWidth
		}

		out[i].ShowLabel = i%labelEvery == 0 || (i == n-1 && i-lastThinned >= labelEvery/2)
		anchor := "middle"
		if n > 1 && i == 0 {
			anchor = "start"
		} else if n > 1 && i == n-1 {
			anchor = "end"
		}
		out[i].LabelAnchor = anchor
		switch anchor {
		case "start":
			out[i].LabelX = slotX
		case "end":
			out[i].LabelX = slotX + slotWidth
		default:
			out[i].LabelX = slotX + slotWidth/2
		}
	}
	return out
}
