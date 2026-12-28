package pagination

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
)

// QueryArgs 保存已按输入顺序编码的键值对。多个链接复用时不会相互修改。
type QueryArgs struct{ encoded string }

func NewQueryArgs(kv ...any) QueryArgs {
	if len(kv)%2 != 0 {
		panic(fmt.Errorf("queryArgs：参数必须成对提供"))
	}
	return QueryArgs{encoded: encodePairs("", kv)}
}

// QueryURL 先追加可选的筛选集合或共用参数，再按原顺序追加键值对，保留同名参数。
// 多选表单的 []string 和 []int64 按原顺序展开同名键，空切片不产生参数。
func QueryURL(base string, kv ...any) string {
	if strings.TrimSpace(base) == "" {
		return ""
	}
	prefix := ""
	if len(kv) > 0 {
		switch first := kv[0].(type) {
		case QueryArgs:
			prefix = first.encoded
			kv = kv[1:]
		case map[string]string:
			values := make(url.Values, len(first))
			for key, value := range first {
				values.Set(key, value)
			}
			prefix = values.Encode()
			kv = kv[1:]
		}
	}
	return appendQuery(base, encodePairs(prefix, kv))
}

func encodePairs(prefix string, kv []any) string {
	if len(kv) < 2 {
		return prefix
	}
	var b strings.Builder
	b.WriteString(prefix)
	for i := 0; i+1 < len(kv); i += 2 {
		key, ok := kv[i].(string)
		if !ok {
			panic(fmt.Errorf("QueryURL：键必须是字符串，实际 %T", kv[i]))
		}
		escaped := url.QueryEscape(key)
		emit := func(v any) {
			if b.Len() > 0 {
				b.WriteByte('&')
			}
			b.WriteString(escaped)
			b.WriteByte('=')
			b.WriteString(url.QueryEscape(DisplayString(v)))
		}
		switch v := kv[i+1].(type) {
		case []string:
			for _, item := range v {
				emit(item)
			}
		case []int64:
			for _, item := range v {
				emit(item)
			}
		default:
			emit(v)
		}
	}
	return b.String()
}

// WithQuery 仅接收已经编码的查询参数。保留参数原序、重复键和转义字节，禁止片段或未转义的属性内容。
func WithQuery(base, encoded string) string {
	if strings.TrimSpace(base) == "" {
		return ""
	}
	for _, c := range encoded {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-_.~%&=+", c) {
			continue
		}
		return "#"
	}
	if _, err := url.QueryUnescape(encoded); err != nil {
		return "#"
	}
	return appendQuery(base, encoded)
}

func appendQuery(base, encoded string) string {
	if encoded == "" {
		return base
	}
	path, fragment, _ := strings.Cut(base, "#")
	if len(path) != len(base) {
		fragment = "#" + fragment
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
		if strings.HasSuffix(path, "?") || strings.HasSuffix(path, "&") {
			sep = ""
		}
	}
	return path + sep + encoded + fragment
}

func PageBase(raw string, drop ...string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	q := u.Query()
	for _, k := range drop {
		q.Del(k)
	}
	u.RawQuery = q.Encode()
	if u.RawQuery == "" {
		return u.Path
	}
	return u.Path + "?" + u.RawQuery
}

func DisplayString(v any) string {
	if v == nil {
		return ""
	}
	switch rv := reflect.ValueOf(v); rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func:
		if rv.IsNil() {
			return ""
		}
	}
	return fmt.Sprint(v)
}
