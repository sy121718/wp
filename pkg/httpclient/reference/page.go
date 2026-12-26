package reference

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"go_wp/pkg/httpclient"
	"golang.org/x/net/html"
)

// Outline 仅收集受限的页面结构线索，不返回原始标记、资源地址或表单值。
type Outline struct {
	MobileLayout []string `json:"mobileLayout,omitempty"`
	Excerpts     []string `json:"excerpts,omitempty"`
	Mode         string   `json:"mode,omitempty"`
	Limit        string   `json:"limit,omitempty"`
	Layout       []string `json:"layout,omitempty"`
	Interactions []string `json:"interactions,omitempty"`
	Title        string   `json:"title,omitempty"`
	Description  string   `json:"description,omitempty"`
	Sections     []string `json:"sections,omitempty"`
	Headings     []string `json:"headings,omitempty"`
	Actions      []string `json:"actions,omitempty"`
}

var pageClient = httpclient.New(httpclient.Config{
	Timeout: 8 * time.Second, MaxBodyBytes: 1 << 20, MaxRedirects: -1,
	Retry: httpclient.RetryPolicy{MaxAttempts: 1},
})

func Page(ctx context.Context, raw string) (*Outline, error) {
	return inspect(ctx, pageClient, raw, os.Getenv("GOWP_CHROME"))
}

func fetchPage(ctx context.Context, client *httpclient.Client, raw string) (*Outline, error) {
	source, err := pageSource(ctx, client, raw)
	if err != nil {
		return nil, err
	}
	return parseOutline(bytes.NewReader(source))
}

func pageSource(ctx context.Context, client *httpclient.Client, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.Port() != "" && u.Port() != "443" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		strings.ContainsAny(raw, "#\\ \t\r\n") {
		return nil, errors.New("参考页面仅允许不带凭据、查询参数与片段的标准 HTTPS 地址")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/html")
	res, err := client.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	page, readErr := readPage(res)
	if err := errors.Join(readErr, res.Body.Close()); err != nil {
		return nil, err
	}
	return page, nil
}

func readPage(res *http.Response) ([]byte, error) {
	typ, params, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if res.StatusCode != http.StatusOK || err != nil || typ != "text/html" ||
		params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") {
		return nil, errors.New("参考页面未返回 UTF-8 HTML")
	}
	return io.ReadAll(res.Body)
}

func clipped(text string, n int) string {
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func parseOutline(r io.Reader) (*Outline, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, err
	}
	out := new(Outline)
	var visit func(*html.Node, *strings.Builder)
	visit = func(n *html.Node, buf *strings.Builder) {
		if n.Type == html.TextNode && buf != nil && buf.Len() < 640 {
			buf.WriteString(n.Data)
			return
		}
		if n.Type == html.ElementNode {
			var name, content, role string
			for _, a := range n.Attr {
				switch a.Key {
				case "hidden":
					return
				case "aria-hidden":
					if a.Val == "true" {
						return
					}
				case "name":
					name = a.Val
				case "content":
					content = a.Val
				case "role":
					role = a.Val
				}
			}
			switch n.Data {
			case "script", "style", "noscript", "template", "iframe", "textarea", "svg", "select":
				return
			case "meta":
				if strings.EqualFold(name, "description") && out.Description == "" {
					out.Description = clipped(content, 220)
				}
			case "header", "nav", "main", "section", "article", "aside", "footer", "form":
				if len(out.Sections) < 40 {
					out.Sections = append(out.Sections, n.Data)
				}
			case "title", "h1", "h2", "h3", "h4", "h5", "h6", "button", "a", "p":
				if buf == nil && (n.Data != "a" || role == "button") {
					buf = new(strings.Builder)
					defer func() {
						text := clipped(buf.String(), 96)
						if text == "" {
							return
						}
						switch n.Data {
						case "title":
							if out.Title == "" {
								out.Title = text
							}
						case "p":
							if len(out.Excerpts) < 6 {
								out.Excerpts = append(out.Excerpts, text)
							}
						case "button", "a":
							if len(out.Actions) < 12 {
								out.Actions = append(out.Actions, text)
							}
						default:
							if len(out.Headings) < 24 {
								out.Headings = append(out.Headings, n.Data+" "+text)
							}
						}
					}()
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child, buf)
		}
	}
	visit(doc, nil)
	if len(out.Sections)+len(out.Headings)+len(out.Actions)+len(out.Excerpts) == 0 {
		return nil, errors.New("未提取到可用页面结构")
	}
	return out, nil
}
