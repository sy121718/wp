package jet

import (
	"regexp"
	"strings"
)

// safeURL 把任意输入归一成可以安全放进 href / src 的字符串（模板全局函数 safeURL）。
//
// 这里用白名单而不是黑名单，理由有两条：
//  1. 黑名单永远漏。浏览器解析 URL 时会先剥掉前导与内嵌的控制字符（\t、\n、\r、
//     \x00-\x20），所以 "\tjavascript:alert(1)"、"java\nscript:x" 这类变形能骗过
//     按字面量匹配的黑名单；对手只要找到一个没被列出的写法就绕过去了。
//  2. scheme 空间是开放的。ftp:、ws:、以后任何新 scheme 都不在某个固定黑名单里，
//     而站点真正需要的形状（http/https/mailto/tel + 站内相对路径 + 锚点 + 查询串）
//     是可以穷举的。所以只允许这几种，其余一律降级成 "#"。
//
// 危险协议降级为 "#" 而不是拦成空串：空的 href 会回落到当前页面（相当于刷新），
// 而 "#" 是一个明确的「什么都不做」。
func safeURL(raw any) string {
	text := strings.TrimSpace(stringify(raw))
	// 归一成浏览器实际解析的形态，判断与返回都用它：
	//  1) 剥控制字符——\t / \n / NUL 不改变最终 scheme，却是黑名单绕过的经典载体；
	//  2) 反斜杠替换成正斜杠——浏览器对 http(s) 上下文就是这么做的，所以
	//     `/\evil.com` 与 `\\evil.com` 都会被当成 `//evil.com` 的协议相对外跳。
	//     只把后者拦下、却把原文本返回，等于放行一个浏览器仍会跳外站的地址。
	judged := strings.ReplaceAll(stripURLControlChars(text), `\`, "/")
	if judged == "" {
		return ""
	}
	// 协议相对 URL（//evil.com）是跳去外站，不是站内相对路径。
	if strings.HasPrefix(judged, "//") {
		return "#"
	}
	lower := strings.ToLower(judged)
	for _, scheme := range allowedURLSchemes {
		if strings.HasPrefix(lower, scheme) {
			return judged
		}
	}
	// 站内相对路径、锚点、纯查询串都是同源目标，原样放行。
	for _, prefix := range allowedURLPrefixes {
		if strings.HasPrefix(judged, prefix) {
			return judged
		}
	}
	// 剩下的如果长得像 "scheme:" 就降级：javascript: / data: / vbscript: / file: /
	// ftp: / ws: 以及任何未知 scheme 全落在这里，保持白名单语义。
	if hasURLScheme(judged) {
		return "#"
	}
	// 无 scheme 的普通相对路径（如 admin/x）没有协议注入面，原样返回。
	return judged
}

// allowedURLSchemes 是唯一放行的绝对协议（比较前已转小写）。
var allowedURLSchemes = []string{"http://", "https://", "mailto:", "tel:"}

// allowedURLPrefixes 是站内相对路径、锚点与纯查询串的允许前缀。
var allowedURLPrefixes = []string{"/", "./", "../", "#", "?"}

var allowedRasterDataURL = regexp.MustCompile(`^data:image/(?:png|jpeg|gif|webp);base64,[A-Za-z0-9+/=]+$`)

// safeImgSrc 把任意输入归一成仅用于 <img src> 的安全地址（模板全局函数 safeImgSrc）。
//
// 除 safeURL 放行的站内路径与 http/https 外，只额外放行严格校验后的光栅 base64
// 图片（png / jpeg / gif / webp），显式拒绝 SVG 与任意 data: 载荷；
// 若校验未通过（包括被 safeURL 拦截成 "#" 的危险协议），返回空串以免图片发往 "#"。
func safeImgSrc(raw any) string {
	cleaned := stripURLControlChars(strings.TrimSpace(stringify(raw)))
	if cleaned == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(cleaned), "data:") {
		if comma := strings.IndexByte(cleaned, ','); comma > 0 {
			candidate := strings.ToLower(cleaned[:comma+1]) + cleaned[comma+1:]
			if allowedRasterDataURL.MatchString(candidate) {
				return candidate
			}
		}
		return ""
	}
	if out := safeURL(raw); out != "#" {
		return out
	}
	return ""
}

// stripURLControlChars 去掉 \x00-\x20 与 \x7f：它们不是 URL 的合法内容，
// 也是黑名单绕过的经典载体（"\tjavascript:" 摘自常见 XSS 载荷变形）。
func stripURLControlChars(s string) string {
	return strings.Map(func(r rune) rune {
		if r <= 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// hasURLScheme 判断 s 是否以 "scheme:" 开头（RFC 3986 的 scheme 字符集，
// 首字符必须是字母）。用扫描而不是 strings.Contains：查询串里的冒号
// （如 "/a?x=1:2"）已经在允许前缀里放行了，这里只看「冒号之前是不是纯 scheme」。
func hasURLScheme(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == ':':
			return i > 0
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9', c == '+', c == '-', c == '.':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return false
}
