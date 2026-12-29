package core

import (
	"bytes"
	"fmt"
	json "go_wp/pkg/jsonx"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ResponsiveString 只保存端级覆盖；空端依次继承桌面、平板。
type ResponsiveString struct {
	Desktop string `json:"desktop,omitempty" l10n:"-"`
	Tablet  string `json:"tablet,omitempty" l10n:"-"`
	Mobile  string `json:"mobile,omitempty" l10n:"-"`
}

// UnmarshalJSON 兼容存量单值字符串写法（如 "13px" / "center"）与三端对象写法。
func (r *ResponsiveString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*r = ResponsiveString{}
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*r = ResponsiveString{Desktop: s}
		return nil
	}
	type rawResponsiveString ResponsiveString
	var raw rawResponsiveString
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return err
	}
	*r = ResponsiveString(raw)
	return nil
}

func (r ResponsiveString) Values() []string { return []string{r.Desktop, r.Tablet, r.Mobile} }
func (r ResponsiveString) Effective(index int) string {
	values := r.Values()
	if index > 2 {
		index = 2
	}
	for i := index; i >= 0; i-- {
		if values[i] != "" {
			return values[i]
		}
	}
	return ""
}

var geometryLengthRe = regexp.MustCompile(`^(-?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+))(px|%|em|rem|vw|vh|vmin|vmax|svh|dvh|lvh|svw|dvw|lvw|ch|ex)?$`)

func validGeometryLength(v string, negative bool, keywords string) bool {
	if v == "" {
		return true
	}
	if strings.Contains("|"+keywords+"|", "|"+v+"|") {
		return true
	}
	n, _, ok := ParseGeometryLength(v)
	return ok && (negative || n >= 0)
}

// ParseGeometryLength 解析几何字段的数值和单位，关键字、空值以及非零无单位值不属于长度。
func ParseGeometryLength(v string) (number float64, unit string, ok bool) {
	if len(v) > 20 {
		return 0, "", false
	}
	m := geometryLengthRe.FindStringSubmatch(v)
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsInf(n, 0) || math.IsNaN(n) || (m[2] == "" && n != 0) {
		return 0, "", false
	}
	return n, m[2], true
}
func validateGeometry(a *AdvancedProps) error {
	for _, field := range []struct {
		name    string
		value   ResponsiveString
		allowed map[string]bool
	}{{"定位", a.Position, allowedPosition}, {"水平方向", a.OffsetXDir, allowedOffsetXDir}, {"垂直方向", a.OffsetYDir, allowedOffsetYDir}} {
		for _, v := range field.value.Values() {
			if v != "" && !field.allowed[v] {
				return fmt.Errorf("无效的%s: %q", field.name, v)
			}
		}
	}
	for _, field := range []struct {
		name     string
		value    ResponsiveString
		negative bool
		keywords string
	}{{"水平偏移", a.OffsetX, true, "auto"}, {"垂直偏移", a.OffsetY, true, "auto"}, {"宽度", a.Width, false, "auto|min-content|max-content|fit-content"}, {"高度", a.Height, false, "auto|min-content|max-content|fit-content"}, {"最小宽度", a.MinWidth, false, "auto|min-content|max-content|fit-content"}, {"最小高度", a.MinHeight, false, "auto|min-content|max-content|fit-content"}, {"最大宽度", a.MaxWidth, false, "none|min-content|max-content|fit-content"}, {"最大高度", a.MaxHeight, false, "none|min-content|max-content|fit-content"}} {
		for _, v := range field.value.Values() {
			if !validGeometryLength(v, field.negative, field.keywords) {
				return fmt.Errorf("无效的%s: %q", field.name, v)
			}
		}
	}
	for _, v := range a.AspectRatio.Values() {
		if v != "" && v != "auto" {
			if _, _, ok := ParseRatio(v); !ok {
				return fmt.Errorf("无效的宽高比: %q", v)
			}
		}
	}
	// 字号与行高共用排版长度校验，允许无单位行高和 clamp。
	for _, field := range []struct {
		name  string
		value ResponsiveString
	}{{"字号", a.FontSize}, {"行高", a.LineHeight}} {
		for _, v := range field.value.Values() {
			if v != "" && !isTypographyValue(v) {
				return fmt.Errorf("无效的%s: %q", field.name, v)
			}
		}
	}
	// 颜色类字段只接受安全 CSS 值（含 var()/主题变量），拒绝注入。
	for _, field := range []struct {
		name  string
		value ResponsiveString
	}{{"文字颜色", a.Color}, {"背景颜色", a.BackgroundColor}, {"覆盖层颜色", a.Overlay}} {
		for _, v := range field.value.Values() {
			if v != "" && !isSafeColorValue(v) {
				return fmt.Errorf("无效的%s: %q", field.name, v)
			}
		}
	}
	return nil
}

// isSafeColorValue 校验一等颜色字段：允许 CSS 命名色 / #hex / rgb()/rgba()/hsl()/hsla()
// / transparent / currentColor / var(...)，最长 120 字符。与 IsSafeCSSValue 同一套注入防线，
// 但额外允许括号内的逗号（rgba 的分量）—— 上面已按括号解析，这里只做白名单前缀判定。
func isSafeColorValue(v string) bool {
	if v == "" || len(v) > 120 || !IsSafeCSSValue(v) {
		return false
	}
	if strings.HasPrefix(v, "var(") && strings.HasSuffix(v, ")") {
		return true
	}
	if v == "transparent" || v == "currentColor" || v == "inherit" {
		return true
	}
	if strings.HasPrefix(v, "#") || colorFuncRe.MatchString(v) {
		return true
	}
	// 纯命名色（red / rebeccapurple 等）由 SafeValueRe 放行字母，且不能含分号等分隔符。
	return namedColorRe.MatchString(v)
}

var (
	colorFuncRe  = regexp.MustCompile(`^(?:rgba?|hsla?|color-mix)\([^;<>]*\)$`)
	namedColorRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)
)

// widthCap 给写死的正数像素宽度加视口封顶：min(100%, 设计宽度)。
//
// 多端硬规则要求宽度写 min(100%, 设计宽度)：作者填的 1260px 是设计尺寸，
// 不是「窄视口也这么宽」的许可。窄视口下不封顶会撑宽文档、整页出现横向滚动条。
// 0px（如 Flex/Grid 子项常见的 min-width: 0px 收缩声明）本身不超视口，且包上 100%
// 会在未定宽父容器的内在尺寸阶段引入循环百分比；百分比与其它单位已随视口或字号缩放，均原样保留。
func widthCap(prop, value string) string {
	if prop != "width" && prop != "min-width" {
		return value
	}
	v := strings.ToLower(strings.TrimSpace(value))
	if n, unit, ok := ParseGeometryLength(v); !ok || unit != "px" || n <= 0 {
		return value
	}
	return "min(100%, " + v + ")"
}

func geometryDeclarations(a *AdvancedProps) (out [3][]string) {
	for i := range 3 {
		var decl []string
		position := a.Position.Effective(i)
		if v := a.Position.Values()[i]; v != "" && allowedPosition[v] {
			decl = append(decl, "position: "+v)
			if v == "static" {
				decl = append(decl, "left: auto", "right: auto", "top: auto", "bottom: auto")
			}
		}
		if position != "" && position != "static" && allowedPosition[position] {
			for _, axis := range []struct {
				offset, dir  ResponsiveString
				first, other string
			}{{a.OffsetX, a.OffsetXDir, "left", "right"}, {a.OffsetY, a.OffsetYDir, "top", "bottom"}} {
				if axis.offset.Values()[i] == "" && axis.dir.Values()[i] == "" && a.Position.Values()[i] == "" {
					continue
				}
				v := axis.offset.Effective(i)
				dir := axis.dir.Effective(i)
				if dir == "both" {
					if v == "" {
						v = "0px"
					}
					if !validGeometryLength(v, true, "auto") {
						continue
					}
					decl = append(decl, axis.first+": "+v, axis.other+": "+v)
					continue
				}
				if v == "" || !validGeometryLength(v, true, "auto") {
					continue
				}
				side, other := axis.first, axis.other
				if dir == other {
					side, other = other, side
				}
				decl = append(decl, side+": "+v, other+": auto")
			}
		}
		for _, field := range []struct {
			prop     string
			value    ResponsiveString
			keywords string
		}{{"width", a.Width, "auto|min-content|max-content|fit-content"}, {"height", a.Height, "auto|min-content|max-content|fit-content"}, {"min-width", a.MinWidth, "auto|min-content|max-content|fit-content"}, {"min-height", a.MinHeight, "auto|min-content|max-content|fit-content"}, {"max-width", a.MaxWidth, "none|min-content|max-content|fit-content"}, {"max-height", a.MaxHeight, "none|min-content|max-content|fit-content"}} {
			if v := field.value.Values()[i]; v != "" && validGeometryLength(v, false, field.keywords) {
				decl = append(decl, field.prop+": "+widthCap(field.prop, v))
			}
		}
		if v := a.AspectRatio.Values()[i]; v != "" {
			if v == "auto" {
				decl = append(decl, "aspect-ratio: auto")
			} else if w, h, ok := ParseRatio(v); ok {
				decl = append(decl, fmt.Sprintf("aspect-ratio: %d / %d", w, h))
			}
		}
		// 一等视觉字段按端级值输出；空端不出声明，由 CSS 级联继承上一端。
		for _, field := range []struct {
			prop  string
			value ResponsiveString
		}{
			{"font-size", a.FontSize}, {"line-height", a.LineHeight}, {"color", a.Color},
			{"background-color", a.BackgroundColor},
		} {
			if v := field.value.Values()[i]; v != "" {
				decl = append(decl, field.prop+": "+v)
			}
		}
		if len(decl) > 0 {
			decl = append(decl, "box-sizing: border-box")
			out[i] = decl
		}
	}
	return out
}
