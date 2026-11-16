package mcp

import "strings"

// EmptyOr 返回 s；s 全为空白时返回 placeholder。
// 工具文本里的空值占位由调用处给出（"-"、"—"、"（空）"各模块自有取值），这里只统一判空逻辑。
func EmptyOr(s, placeholder string) string {
	if strings.TrimSpace(s) == "" {
		return placeholder
	}
	return s
}
