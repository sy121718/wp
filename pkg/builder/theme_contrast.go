package builder

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type rgbColor struct{ r, g, b float64 }

func parseCSSColor(raw string) (rgbColor, bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return rgbColor{}, false
	}
	if r, g, b, ok := parseHexColor(v); ok {
		return rgbColor{float64(r), float64(g), float64(b)}, true
	}
	if strings.HasPrefix(v, "rgb(") || strings.HasPrefix(v, "rgba(") {
		inner := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(v, "rgba("), "rgb("), ")")
		parts := strings.Split(inner, ",")
		if len(parts) < 3 {
			return rgbColor{}, false
		}
		vals := make([]float64, 3)
		for i := 0; i < 3; i++ {
			f, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(parts[i], "%")), 64)
			if err != nil {
				return rgbColor{}, false
			}
			if strings.HasSuffix(strings.TrimSpace(parts[i]), "%") {
				f = f * 255 / 100
			}
			vals[i] = clampColor(f)
		}
		return rgbColor{vals[0], vals[1], vals[2]}, true
	}
	if strings.HasPrefix(v, "hsl(") || strings.HasPrefix(v, "hsla(") {
		inner := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(v, "hsla("), "hsl("), ")")
		parts := strings.Split(inner, ",")
		if len(parts) < 3 {
			return rgbColor{}, false
		}
		h, e1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		s, e2 := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(parts[1], "%")), 64)
		l, e3 := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(parts[2], "%")), 64)
		if e1 != nil || e2 != nil || e3 != nil {
			return rgbColor{}, false
		}
		h = math.Mod(h, 360)
		if h < 0 {
			h += 360
		}
		s /= 100
		l /= 100
		c := (1 - math.Abs(2*l-1)) * s
		x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
		m := l - c/2
		var rr, gg, bb float64
		switch {
		case h < 60:
			rr, gg, bb = c, x, 0
		case h < 120:
			rr, gg, bb = x, c, 0
		case h < 180:
			rr, gg, bb = 0, c, x
		case h < 240:
			rr, gg, bb = 0, x, c
		case h < 300:
			rr, gg, bb = x, 0, c
		default:
			rr, gg, bb = c, 0, x
		}
		return rgbColor{(rr + m) * 255, (gg + m) * 255, (bb + m) * 255}, true
	}
	return rgbColor{}, false
}

func clampColor(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func relativeLuminance(c rgbColor) float64 {
	lin := func(v float64) float64 {
		s := v / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.r) + 0.7152*lin(c.g) + 0.0722*lin(c.b)
}

// ContrastRatio 计算两色的 WCAG 2.x 对比度（1~21）；任一颜色不可解析返回 0。
func ContrastRatio(fg, bg string) float64 {
	a, ok1 := parseCSSColor(fg)
	b, ok2 := parseCSSColor(bg)
	if !ok1 || !ok2 {
		return 0
	}
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// onColorFor 按 WCAG 相对亮度为前景背景选黑或白，保证对比度最大化。
func onColorFor(bg string) string {
	if _, ok := parseCSSColor(bg); !ok {
		return ""
	}
	whiteContrast := ContrastRatio("#ffffff", bg)
	blackContrast := ContrastRatio("#111111", bg)
	if whiteContrast >= blackContrast {
		return "#ffffff"
	}
	return "#111111"
}

// ThemeContrastWarning 是一条低于 WCAG AA 的实时可读性提示（不阻断保存）。
type ThemeContrastWarning struct {
	Pair   string
	Ratio  float64
	Target float64
}

// ThemeContrastWarnings 检查正文/标题/按钮/链接四组前景与背景的对比度。
func ThemeContrastWarnings(t *ThemeSettings) []ThemeContrastWarning {
	if t == nil {
		return nil
	}
	c := t.Colors
	checks := []struct {
		name string
		fg   string
		bg   string
		min  float64
	}{
		{"text/background", c.Text, c.Background, 4.5},
		{"heading/background", c.Heading, c.Background, 3.0},
		{"button", t.Button.Color, t.Button.Background, 4.5},
		{"link/background", t.Typography.Link.Color, c.Background, 4.5},
	}
	var out []ThemeContrastWarning
	for _, ck := range checks {
		if strings.TrimSpace(ck.fg) == "" || strings.TrimSpace(ck.bg) == "" {
			continue
		}
		if ratio := ContrastRatio(ck.fg, ck.bg); ratio > 0 && ratio < ck.min {
			out = append(out, ThemeContrastWarning{Pair: ck.name, Ratio: ratio, Target: ck.min})
		}
	}
	return out
}

func (w ThemeContrastWarning) String() string {
	return fmt.Sprintf("%s 对比度 %.2f:1 低于 AA %.1f:1", w.Pair, w.Ratio, w.Target)
}
