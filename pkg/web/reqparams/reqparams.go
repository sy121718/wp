package reqparams

import (
	"net/url"
	"strconv"
	"strings"

	"go_wp/pkg/web"
)

func IsHXRequest(c *web.Ctx) bool {
	if c == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(c.GetHeader("HX-Request")), "true")
}

func FieldValue(c *web.Ctx, key string) string {
	return strings.TrimSpace(c.PostFormValue(key))
}

func ParseUint(s string) uint64 {
	v, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	return v
}

func ParseStatus(s string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(s))
	return v
}

// ParseStatusPtr 解析状态字段：空串视为未传（nil）；非法非数字输入 fail-safe 降级为 &0（停用），
// 避免退化成 nil 后被调用方误判为「未传」而默认启用。
func ParseStatusPtr(s string) *int {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	v, _ := strconv.Atoi(t)
	return &v
}

func FilterBaseURL(path string, filters map[string]string) string {
	q := url.Values{}
	for k, v := range filters {
		if v != "" {
			q.Set(k, v)
		}
	}
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}

// FilterBaseURLValues 支持把多值筛选参数拼成保留全部选中值的分页基址，自动跳过空值。
func FilterBaseURLValues(path string, filters url.Values) string {
	q := url.Values{}
	for k, vals := range filters {
		for _, v := range vals {
			if strings.TrimSpace(v) != "" {
				q.Add(k, v)
			}
		}
	}
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}

func PageParams(c *web.Ctx) (page, limit int) {
	page, _ = strconv.Atoi(c.QueryValue("page"))
	limit, _ = strconv.Atoi(c.QueryValue("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}
