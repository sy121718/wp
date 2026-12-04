package templates

import "regexp"

var htmlBodyEnd = regexp.MustCompile(`(?i)</body>`)

// BodyEndIndex 返回最后一个正文闭合标记在原文中的字节位置。
func BodyEndIndex(document string) int {
	matches := htmlBodyEnd.FindAllStringIndex(document, -1)
	if len(matches) == 0 {
		return -1
	}
	return matches[len(matches)-1][0]
}
