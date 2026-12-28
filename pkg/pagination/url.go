package pagination

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
)

// QueryURL 先追加可选的筛选参数集合，再按原顺序追加键值对，保留同名参数。
func QueryURL(base string, kv ...any) string {
	if strings.TrimSpace(base) == "" {
		return ""
	}
	var b strings.Builder
	sep := ""
	if len(kv) > 0 {
		if filters, ok := kv[0].(map[string]string); ok {
			kv = kv[1:]
			if len(filters) > 0 {
				values := make(url.Values, len(filters))
				for key, value := range filters {
					values.Set(key, value)
				}
				b.WriteString(sep)
				b.WriteString(values.Encode())
				sep = "&"
			}
		}
	}
	for i := 0; i+1 < len(kv); i += 2 {
		key, ok := kv[i].(string)
		if !ok {
			panic(fmt.Errorf("QueryURL：键必须是字符串（页码参数名），实际 %T（值 %v）", kv[i], kv[i]))
		}
		b.WriteString(sep)
		sep = "&"
		b.WriteString(url.QueryEscape(key))
		b.WriteByte('=')
		b.WriteString(url.QueryEscape(DisplayString(kv[i+1])))
	}
	return appendQuery(base, b.String())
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
