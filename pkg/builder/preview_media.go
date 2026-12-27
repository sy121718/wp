package builder

import (
	"bytes"
	"net/netip"
	"net/url"
	"path"
	"strings"

	"go_wp/pkg/web/safepath"
	"golang.org/x/net/html"
)

// previewUploadURL 让本机开发环境跨端口预览同一份上传文件。只剥离回环源，
// 不将外部图床、任意站内路径或可二次解码的路径转成工作台同源请求。
func previewUploadURL(raw string) string {
	if !strings.Contains(raw, "/storage/") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return raw
	}
	host := u.Hostname()
	if !strings.EqualFold(host, "localhost") {
		ip, err := netip.ParseAddr(host)
		if err != nil || ip.Zone() != "" || !ip.IsLoopback() {
			return raw
		}
	}
	if !strings.HasPrefix(u.EscapedPath(), "/storage/") || !safepath.IsSameOriginPath(u.Path) ||
		path.Clean(u.Path) != u.Path || strings.Contains(u.Path, "%") || strings.Contains(strings.ToLower(u.RawPath), "%2f") {
		return raw
	}
	u.Scheme, u.Host = "", ""
	return u.String()
}

// srcset 的地址可带逗号（如查询参数）。先取地址，再跳过宽度或像素密度描述。
func previewSrcset(value string) string {
	const spaces = " \t\r\n\f"
	var out strings.Builder
	start := 0
	for i := 0; i < len(value); {
		if strings.IndexByte(spaces+",", value[i]) >= 0 {
			i++
			continue
		}
		end := i
		for end < len(value) && strings.IndexByte(spaces, value[end]) < 0 {
			end++
		}
		raw := strings.TrimRight(value[i:end], ",")
		if local := previewUploadURL(raw); local != raw {
			out.WriteString(value[start:i])
			out.WriteString(local)
			start = i + len(raw)
		}
		i = end
		if value[end-1] != ',' {
			for i < len(value) && value[i] != ',' {
				i++
			}
		}
	}
	if start == 0 {
		return value
	}
	out.WriteString(value[start:])
	return out.String()
}

// previewMediaMarkup 在节点绑定、卡片循环和响应式变体都已展开后，只处理媒体属性。
// 直接拷贝其余原文，脚本、正文、导航链接和 iframe 不参与地址转换。
func previewMediaMarkup(markup string) string {
	if !strings.Contains(markup, "/storage/") || !strings.Contains(markup, "://") {
		return markup
	}
	z := html.NewTokenizer(strings.NewReader(markup))
	var out strings.Builder
	start, offset := 0, 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := z.Raw()
		offset += len(raw)
		if (kind != html.StartTagToken && kind != html.SelfClosingTagToken) || !bytes.Contains(raw, []byte("/storage/")) {
			continue
		}
		token := z.Token()
		changed := false
		for i, attr := range token.Attr {
			var value string
			switch {
			case attr.Key == "srcset" && (token.Data == "img" || token.Data == "source"):
				value = previewSrcset(attr.Val)
			case attr.Key == "src" && (token.Data == "img" || token.Data == "source" || token.Data == "video" || token.Data == "audio" || token.Data == "track"),
				attr.Key == "poster" && token.Data == "video",
				attr.Key == "data-quick-image", attr.Key == "data-pg-src", attr.Key == "data-pg-wall-open",
				attr.Key == "data-variant-image", attr.Key == "data-bg-video-src":
				value = previewUploadURL(attr.Val)
			default:
				continue
			}
			if value != attr.Val {
				token.Attr[i].Val = value
				changed = true
			}
		}
		if changed {
			out.WriteString(markup[start : offset-len(raw)])
			out.WriteString(token.String())
			start = offset
		}
	}
	if start == 0 {
		return markup
	}
	out.WriteString(markup[start:])
	return out.String()
}
