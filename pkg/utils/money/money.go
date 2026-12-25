package money

import (
	"math"
	"strconv"
	"strings"
)

func FormatAudit(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func FormatYuan(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// absCents 把任意 int64 分（含 math.MinInt64）安全转为符号与无符号绝对值。
func absCents(cents int64) (neg bool, abs uint64) {
	if cents < 0 {
		return true, uint64(-(cents + 1)) + 1
	}
	return false, uint64(cents)
}

// FormatCentsFixed 把整数分精确格式化为固定两位小数的元字符串（纯整数，MinInt64 安全）。
func FormatCentsFixed(cents int64) string {
	neg, abs := absCents(cents)
	whole := abs / 100
	frac := abs % 100
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	b.WriteString(strconv.FormatUint(whole, 10))
	b.WriteByte('.')
	if frac < 10 {
		b.WriteByte('0')
	}
	b.WriteString(strconv.FormatUint(frac, 10))
	return b.String()
}

// CentsToYuanText 把整数分精确格式化为去尾零的元字符串（纯整数，MinInt64 安全）。
func CentsToYuanText(cents int64) string {
	neg, abs := absCents(cents)
	whole := abs / 100
	frac := abs % 100
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	b.WriteString(strconv.FormatUint(whole, 10))
	if frac == 0 {
		return b.String()
	}
	b.WriteByte('.')
	if frac%10 == 0 {
		b.WriteString(strconv.FormatUint(frac/10, 10))
	} else {
		if frac < 10 {
			b.WriteByte('0')
		}
		b.WriteString(strconv.FormatUint(frac, 10))
	}
	return b.String()
}

// ParseYuanToCents 把非负十进制「元」字符串（最多两位小数）精确换算为整数分，不经浮点且防溢出。
func ParseYuanToCents(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return 0, false
	}
	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if intPart == "" || !isASCIIDigits(intPart) {
		return 0, false
	}
	if hasDot && (len(fracPart) == 0 || len(fracPart) > 2 || !isASCIIDigits(fracPart)) {
		return 0, false
	}
	whole, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil || whole < 0 {
		return 0, false
	}
	var frac int64
	if hasDot {
		f := fracPart
		if len(f) == 1 {
			f += "0"
		}
		frac, err = strconv.ParseInt(f, 10, 64)
		if err != nil || frac < 0 {
			return 0, false
		}
	}
	if whole > (math.MaxInt64-frac)/100 {
		return 0, false
	}
	return whole*100 + frac, true
}

// YuanFloatToCentsChecked 将浮点「元」安全四舍五入为整数分；NaN/Inf 或超出 int64 范围时返回 false。
func YuanFloatToCentsChecked(v float64) (int64, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	scaled := v * 100
	if math.IsNaN(scaled) || math.IsInf(scaled, 0) || math.Abs(scaled) >= float64(math.MaxInt64) {
		return 0, false
	}
	return int64(math.Round(scaled)), true
}

func isASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func FormatYuanOrDash(v *float64) string {
	if v == nil {
		return "—"
	}
	return FormatYuan(*v)
}
