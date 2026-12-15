package utils

import "strings"

// FirstNonEmpty 返回第一个非空（去空白）字符串；全空返回空串。
func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
