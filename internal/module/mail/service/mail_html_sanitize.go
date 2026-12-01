package mailservice

import (
	"regexp"
	"strings"
)

// 原始 HTML 块的白名单净化：去 script/style/iframe/object/embed、事件属性与 javascript: 协议。
// 只做保守清洗（不追求完整 HTML5 解析），保证模板保存时不会把可执行内容带进邮件。
var (
	sanitizeBlockTagRe  = regexp.MustCompile(`(?is)<\s*(script|style|iframe|object|embed|form|meta|link|base)\b[^>]*>.*?</\s*(script|style|iframe|object|embed|form|meta|link|base)\s*>`)
	sanitizeSelfCloseRe = regexp.MustCompile(`(?is)<\s*(script|style|iframe|object|embed|form|meta|link|base)\b[^>]*/?>`)
	sanitizeEventAttrRe = regexp.MustCompile(`(?is)\s+on[a-zA-Z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)
	sanitizeJSURLRe     = regexp.MustCompile(`(?is)(href|src)\s*=\s*(?:"\s*javascript:[^"]*"|'\s*javascript:[^']*'|javascript:[^\s>]+)`)
)

// SanitizeRawHTML 净化原始 HTML 块；空输入原样返回。
func SanitizeRawHTML(html string) string {
	if strings.TrimSpace(html) == "" {
		return html
	}
	out := sanitizeBlockTagRe.ReplaceAllString(html, "")
	out = sanitizeSelfCloseRe.ReplaceAllString(out, "")
	out = sanitizeEventAttrRe.ReplaceAllString(out, "")
	out = sanitizeJSURLRe.ReplaceAllString(out, `$1="#"`)
	return out
}
