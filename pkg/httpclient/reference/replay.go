package reference

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tdewolff/parse/v2"
	csslex "github.com/tdewolff/parse/v2/css"

	"go_wp/pkg/httpclient"
	"golang.org/x/net/html"
)

var srcDescriptor = regexp.MustCompile(`^(?:[1-9][0-9]{0,4}w|[0-9]{1,2}(?:\.[0-9]+)?x)$`)
var privateText = regexp.MustCompile(`(?i)(?:-----BEGIN [A-Z ]*PRIVATE KEY-----|(?:authorization|set-cookie|cookie)\s*:\s*\S+|(?:api[_-]?key|access[_-]?token|password)\s*[:=]\s*\S+|\bsk-[a-zA-Z0-9_-]{24,})`)

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func (a *archive) resolveLink(raw string) string {
	if raw == "" || len(raw) > 1536 {
		return ""
	}
	u, err := a.base.Parse(raw)
	if err != nil || u.Scheme != "https" || !publicLink(u.String()) || u.RawQuery != "" || u.ForceQuery {
		return ""
	}
	return u.String()
}

func (a *archive) imageURL(key string, collect bool) string {
	if key == "" {
		return ""
	}
	index, exists := a.ids[key]
	if !exists {
		if len(a.refs) >= 256 {
			return ""
		}
		index = len(a.refs)
		a.ids[key] = index
		a.refs = append(a.refs, key)
	}
	if collect {
		return ""
	}
	marker := "#rf-" + strconv.Itoa(index)
	img, ok := a.images[key]
	if !ok || a.inline+len(img.Data) > 20<<20 {
		return "data:image/png;base64," + marker
	}
	a.inline += len(img.Data)
	return "data:" + img.MIME + ";base64," + base64.StdEncoding.EncodeToString(img.Data) + marker
}

// 用 CSS 词法单元识别 url()，注释、字符串内的假引用不能触发在线读取。
// 只允许归档生成的 data: 位图，不重放源文档内联 SVG 或转义的 URL 函数。
func (a *archive) rewrite(css string, base *url.URL, collect bool) string {
	if strings.Contains(css, "<") && strings.Contains(strings.ToLower(css), "</style") {
		return ""
	}
	l := csslex.NewLexer(parse.NewInputString(css))
	var out strings.Builder
	for {
		kind, token := l.Next()
		switch kind {
		case csslex.ErrorToken:
			return out.String()
		case csslex.BadURLToken, csslex.BadStringToken:
			out.WriteString(`""`)
		case csslex.URLToken:
			part := string(token)
			if len(part) < 6 || !strings.EqualFold(part[:4], "url(") || !strings.HasSuffix(part, ")") {
				out.WriteString("none")
				continue
			}
			raw := strings.Trim(strings.TrimSpace(part[4:len(part)-1]), "'\"")
			key := a.asset(base, raw, false)
			if key == "" {
				out.WriteString("none")
				continue
			}
			out.WriteString(`url("` + a.imageURL(key, collect) + `")`)
		case csslex.FunctionToken, csslex.StringToken:
			if bytes.ContainsAny(token, "\\\n\r\x00") || bytes.Contains(bytes.ToLower(token), []byte("data:")) || bytes.Contains(token, []byte("#rf-")) {
				out.WriteString(`""`)
				continue
			}
			out.Write(token)
		default:
			out.Write(token)
		}
	}
}

func (a *archive) srcset(raw string, collect bool) string {
	var parts []string
	if len(raw) > 8192 || strings.Contains(strings.ToLower(raw), "data:") {
		return ""
	}
	for _, part := range strings.SplitN(raw, ",", 13) {
		fields := strings.Fields(part)
		if len(fields) == 0 || len(fields) > 2 || len(fields) == 2 && !srcDescriptor.MatchString(fields[1]) {
			continue
		}
		key := a.asset(a.base, fields[0], false)
		if key == "" {
			continue
		}
		fields[0] = a.imageURL(key, collect)
		parts = append(parts, strings.Join(fields, " "))
	}
	return strings.Join(parts, ", ")
}

const replayCSP = "default-src 'none'; script-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src 'none'; frame-src 'none'; connect-src 'none'; object-src 'none'; form-action 'none'; base-uri 'none'"
const freezeCSS = "*,*::before,*::after{animation:none!important;transition:none!important;scroll-behavior:auto!important;caret-color:transparent!important}"

func (a *archive) document(ctx context.Context, online *httpclient.Client, extra string) (string, string, error) {
	root, err := html.Parse(bytes.NewReader(a.html))
	if err != nil {
		return "", "", err
	}
	// 同源 base 只改变静态资源的相对路径，不改变快照标识和授权来源。
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "base" || attr(n, "href") == "" {
			continue
		}
		u, e := a.origin.Parse(attr(n, "href"))
		if e != nil || !strings.EqualFold(u.Hostname(), a.origin.Hostname()) {
			return "", "", errArchive
		}
		if _, e := captureBase(u.String()); e != nil {
			return "", "", errArchive
		}
		a.base = u
		break
	}
	var head *html.Node
	var nodes []*html.Node
	var sheets []string
	var description string
	count := 0
	var clean func(*html.Node, int) error
	clean = func(n *html.Node, depth int) error {
		count++
		if count > 26000 || depth > 180 {
			return errArchive
		}
		if n.Type == html.TextNode {
			if n.Parent != nil && n.Parent.Data != "style" && privateText.MatchString(n.Data) {
				return errors.New("页面含敏感数据，不可用作公开参考")
			}
			return nil
		}
		if n.Type == html.CommentNode || n.Namespace != "" {
			n.Parent.RemoveChild(n)
			return nil
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "head":
				head = n
			case "base":
				n.Parent.RemoveChild(n)
				return nil
			case "meta":
				if strings.EqualFold(attr(n, "name"), "description") && !privateText.MatchString(attr(n, "content")) {
					description = clipped(attr(n, "content"), 500)
				}
				n.Parent.RemoveChild(n)
				return nil
			case "link":
				if !strings.EqualFold(attr(n, "rel"), "stylesheet") {
					n.Parent.RemoveChild(n)
					return nil
				}
				key := a.asset(a.base, attr(n, "href"), true)
				sheets = append(sheets, key)
				n.Attr = []html.Attribute{{Key: "href", Val: key}, {Key: "media", Val: attr(n, "media")}}
				nodes = append(nodes, n)
				return nil
			case "source":
				if n.Parent.Data != "picture" {
					n.Parent.RemoveChild(n)
					return nil
				}
			case "aside":
				if a.candidate && attr(n, "class") == "sky-preview-notice" && attr(n, "role") == "status" {
					n.Parent.RemoveChild(n)
					return nil
				}
			case "script", "iframe", "frame", "frameset", "object", "embed", "applet", "svg", "math", "form", "input", "textarea", "select", "option", "template", "noscript", "audio", "video", "track", "portal", "fencedframe", "noembed", "noframes", "xmp", "plaintext":
				n.Parent.RemoveChild(n)
				return nil
			}
			attrs := n.Attr[:0]
			for _, v := range n.Attr {
				switch v.Key {
				case "id", "class", "style", "lang", "dir", "role", "aria-label", "aria-roledescription", "aria-controls", "aria-expanded", "aria-hidden", "alt", "title", "media", "width", "height", "hidden", "open", "colspan", "rowspan", "data-element_type", "data-elementor-type", "data-id", "data-swiper-slide-index", "data-slide", "data-component", "data-block-id", "data-section", "data-effect", "data-imgcarousel", "data-imgcarousel-track", "data-index", "data-loop", "data-total", "data-prev", "data-next", "data-step":
				case "type":
					if n.Data != "button" {
						continue
					}
					v.Val = "button"
				case "srcset":
					if n.Data != "img" && n.Data != "source" {
						continue
					}
				case "src":
					if n.Data != "img" {
						continue
					}
					v.Val = a.asset(a.base, v.Val, false)
				case "href":
					if n.Data != "a" {
						continue
					}
					v.Val = a.resolveLink(v.Val)
					if v.Val != "" {
						if a.links == nil {
							a.links = map[string]bool{}
						}
						a.links[v.Val] = true
					}
				default:
					continue
				}
				if v.Key != "style" && v.Key != "srcset" && (len(v.Val) > 2048 || privateText.MatchString(v.Val)) {
					continue
				}
				attrs = append(attrs, v)
			}
			n.Attr = attrs
			nodes = append(nodes, n)
		}
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if e := clean(c, depth+1); e != nil {
				return e
			}
			c = next
		}
		return nil
	}
	if err = clean(root, 0); err != nil {
		return "", "", err
	}
	if head == nil {
		return "", "", errArchive
	}
	if online != nil {
		fetch, cancel := context.WithTimeout(ctx, 6*time.Second)
		a.load(fetch, online, sheets, true)
		cancel()
	}
	// 先找出全部引用，在线模式才允许向受控客户端索取这些素材。
	size := 0
	for _, n := range nodes {
		if n.Data == "link" {
			key := attr(n, "href")
			css := a.styles[key]
			if size+len(css) > cssLimit {
				css = ""
			}
			size += len(css)
			n.Data = "style"
			n.Attr = []html.Attribute{{Key: "media", Val: attr(n, "media")}, {Key: "data-rf-base", Val: key}}
			n.AppendChild(&html.Node{Type: html.TextNode, Data: css})
		}
		if online != nil {
			if n.Data == "style" && n.FirstChild != nil {
				a.rewrite(n.FirstChild.Data, a.styleBase(n), true)
			}
			if s := attr(n, "style"); s != "" {
				a.rewrite(s, a.base, true)
			}
			if n.Data == "img" {
				a.imageURL(attr(n, "src"), true)
			}
			if s := attr(n, "srcset"); s != "" {
				a.srcset(s, true)
			}
		}
	}
	if online != nil {
		fetch, cancel := context.WithTimeout(ctx, 6*time.Second)
		a.load(fetch, online, a.refs, false)
		cancel()
	}
	for _, n := range nodes {
		if n.Data == "style" && n.FirstChild != nil {
			n.FirstChild.Data = a.rewrite(n.FirstChild.Data, a.styleBase(n), false)
		}
		for i, v := range n.Attr {
			switch v.Key {
			case "style":
				n.Attr[i].Val = a.rewrite(v.Val, a.base, false)
			case "srcset":
				n.Attr[i].Val = a.srcset(v.Val, false)
			case "src":
				n.Attr[i].Val = a.imageURL(v.Val, false)
			}
		}
	}
	head.InsertBefore(&html.Node{Type: html.ElementNode, Data: "meta", Attr: []html.Attribute{{Key: "http-equiv", Val: "Content-Security-Policy"}, {Key: "content", Val: replayCSP}}}, head.FirstChild)
	style := &html.Node{Type: html.ElementNode, Data: "style"}
	style.AppendChild(&html.Node{Type: html.TextNode, Data: a.rewrite(extra, a.base, false) + "\n" + freezeCSS})
	head.AppendChild(style)
	var b strings.Builder
	err = html.Render(&b, root)
	if err != nil || b.Len() > 36<<20 {
		return "", "", errArchive
	}
	return b.String(), description, nil
}

func (a *archive) styleBase(n *html.Node) *url.URL {
	raw := attr(n, "data-rf-base")
	if raw != "" && !strings.HasPrefix(raw, "cid:") {
		if u, e := url.Parse(raw); e == nil {
			return u
		}
	}
	return a.base
}
