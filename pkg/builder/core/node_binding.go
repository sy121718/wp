package core

import (
	"fmt"
	"strconv"
	"strings"
)

// 动态绑定路径解析：支持点分嵌套（item.product.title）、方括号下标
// （item.images[0].url）、点分下标（item.images.0）与 '*' 切片遍历。

// SplitBindingPath 把绑定路径拆成段：'a[0].b' → ["a","0","b"]。
func SplitBindingPath(path string) []string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil
	}
	var out []string
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			out = append(out, buf.String())
			buf.Reset()
		}
	}
	for i := 0; i < len(trimmed); i++ {
		switch trimmed[i] {
		case '.':
			flush()
		case '[':
			flush()
			rest := trimmed[i+1:]
			end := strings.IndexByte(rest, ']')
			if end < 0 {
				buf.WriteString(trimmed[i:])
				i = len(trimmed)
				continue
			}
			if seg := strings.TrimSpace(rest[:end]); seg != "" {
				out = append(out, seg)
			}
			i += end + 1
		default:
			buf.WriteByte(trimmed[i])
		}
	}
	flush()
	return out
}

// ResolvePathValue 沿路径取值；支持 map[string]any / map[string]string / []any / []string。
// 遇到 '*' 段时对切片每个元素展开并收集结果。
func ResolvePathValue(root any, path string) (any, bool) {
	segs := SplitBindingPath(path)
	if len(segs) == 0 {
		return root, root != nil
	}
	return resolveSegments(root, segs)
}

func resolveSegments(v any, segs []string) (any, bool) {
	if len(segs) == 0 {
		return v, true
	}
	seg := segs[0]
	rest := segs[1:]
	if seg == "*" {
		switch list := v.(type) {
		case []any:
			out := make([]any, 0, len(list))
			for _, el := range list {
				if got, ok := resolveSegments(el, rest); ok {
					out = append(out, got)
				}
			}
			if len(out) == 0 {
				return nil, false
			}
			return out, true
		case []string:
			out := make([]any, 0, len(list))
			for _, el := range list {
				if got, ok := resolveSegments(el, rest); ok {
					out = append(out, got)
				}
			}
			if len(out) == 0 {
				return nil, false
			}
			return out, true
		}
	}
	switch x := v.(type) {
	case map[string]any:
		next, ok := x[seg]
		if !ok {
			return nil, false
		}
		return resolveSegments(next, rest)
	case map[string]string:
		next, ok := x[seg]
		if !ok {
			return nil, false
		}
		return resolveSegments(next, rest)
	case []any:
		idx, err := strconv.Atoi(seg)
		if err != nil || idx < 0 || idx >= len(x) {
			return nil, false
		}
		return resolveSegments(x[idx], rest)
	case []string:
		idx, err := strconv.Atoi(seg)
		if err != nil || idx < 0 || idx >= len(x) {
			return nil, false
		}
		return resolveSegments(x[idx], rest)
	case []map[string]any:
		idx, err := strconv.Atoi(seg)
		if err != nil || idx < 0 || idx >= len(x) {
			return nil, false
		}
		return resolveSegments(x[idx], rest)
	default:
		return nil, false
	}
}

// FieldValueText 把解析出的值转成可写入 props 的文本。
func FieldValueText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []any:
		if len(t) == 0 {
			return ""
		}
		return FieldValueText(t[0])
	case []string:
		if len(t) == 0 {
			return ""
		}
		return t[0]
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case int32:
		return strconv.FormatInt(int64(t), 10)
	case bool:
		if t {
			return "是"
		}
		return "否"
	default:
		return fmt.Sprint(t)
	}
}
