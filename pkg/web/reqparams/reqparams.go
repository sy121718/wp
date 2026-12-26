package reqparams

import (
	"net/url"
	"strings"
)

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
