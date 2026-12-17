package database

import (
	"database/sql/driver"
	"fmt"
	"strings"
)

// TextArray 是 PostgreSQL text[] 字面量值，供模型字段实现 sql.Scanner / driver.Valuer。
type TextArray []string

func (a TextArray) Value() (driver.Value, error) {
	if a == nil {
		return "{}", nil
	}
	return EncodeTextArray(a), nil
}

func (a *TextArray) Scan(src any) error {
	if src == nil {
		*a = TextArray{}
		return nil
	}
	var raw string
	switch v := src.(type) {
	case string:
		raw = v
	case []byte:
		raw = string(v)
	default:
		return fmt.Errorf("TextArray: 不支持的来源类型 %T", src)
	}
	parsed, err := DecodeTextArray(raw)
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

// EncodeTextArray 把字符串切片编码为 PostgreSQL text[] 字面量。
func EncodeTextArray(values []string) string {
	if len(values) == 0 {
		return "{}"
	}
	parts := make([]string, 0, len(values))
	for _, v := range values {
		esc := strings.ReplaceAll(v, "\\", "\\\\")
		esc = strings.ReplaceAll(esc, "\"", "\\\"")
		parts = append(parts, "\""+esc+"\"")
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// DecodeTextArray 解析 PostgreSQL text[] 字面量。
func DecodeTextArray(raw string) (TextArray, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "{}" {
		return TextArray{}, nil
	}
	if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}") {
		return nil, fmt.Errorf("TextArray: 非法数组字面量 %q", raw)
	}
	body := s[1 : len(s)-1]
	out := TextArray{}
	var cur strings.Builder
	inQuote, escaped, started := false, false, false
	for _, r := range body {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case r == '"':
			inQuote = !inQuote
			started = true
		case r == ',' && !inQuote:
			out = append(out, cur.String())
			cur.Reset()
			started = false
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if inQuote {
		return nil, fmt.Errorf("TextArray: 数组字面量引号未闭合: %q", raw)
	}
	if started || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out, nil
}
