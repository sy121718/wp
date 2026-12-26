package reference

import (
	"context"
	"errors"
	stdhtml "html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"go_wp/pkg/httpclient"
	"go_wp/pkg/httpclient/ssrf"
	json "go_wp/pkg/jsonx"
	"golang.org/x/net/html"
)

type Results struct {
	Provider string    `json:"provider"`
	Degraded bool      `json:"degraded"`
	Articles []Article `json:"articles"`
}

var searchClient = httpclient.New(httpclient.Config{Timeout: 6 * time.Second, MaxBodyBytes: 1 << 20, MaxRedirects: -1, Retry: httpclient.RetryPolicy{MaxAttempts: 1}})
var unavailable = errors.New("没有可用的公开检索结果")

func Search(ctx context.Context, q string) (*Results, error) {
	return search(ctx, searchClient, strings.TrimSpace(os.Getenv("GOWP_AI_SEARCH_URL")), q)
}

// 只向管理员指定的服务发送关键词。配置错误或无结果时绝不自动切换其他供应商。
func search(ctx context.Context, client *httpclient.Client, endpoint, q string) (*Results, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil || !publicLink(endpoint) || u.Scheme != "https" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return nil, unavailable
		}
		u.RawQuery = url.Values{"q": {q}, "format": {"json"}}.Encode()
		rows, err := searchRequest(ctx, client, u.String(), true)
		if err != nil {
			return nil, err
		}
		return &Results{Provider: "SearXNG", Articles: rows}, nil
	}
	// 直达公开搜索页面。不追踪结果地址，不重试挑战或认证请求。
	rows, err := searchRequest(ctx, client, "https://cn.bing.com/search?q="+url.QueryEscape(q), false)
	if err == nil {
		return &Results{Provider: "Bing", Articles: rows}, nil
	}
	rows, err = wikipedia(ctx, client, q)
	if err != nil {
		return nil, unavailable
	}
	return &Results{Provider: "Wikipedia", Articles: rows, Degraded: true}, nil
}

func publicLink(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || len(raw) > 1536 || strings.ContainsAny(raw, "\\ \r\n\t") || (u.Scheme != "http" && u.Scheme != "https") || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip := net.ParseIP(host); ip != nil {
		return !ssrf.IsForbiddenIP(ip)
	}
	// 浏览器还接受缩写 IP 和十六进制 IP，拒绝没有正常域名后缀的数字地址。
	last := host[strings.LastIndex(host, ".")+1:]
	if len(last) == 0 || last[0] >= '0' && last[0] <= '9' {
		return false
	}
	return strings.Contains(host, ".") && !strings.ContainsAny(host, ":%") && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".localhost")
}

func searchRequest(ctx context.Context, client *httpclient.Client, raw string, custom bool) ([]Article, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "go_wp/1.0 (public reference lookup)")
	res, err := client.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	typ, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || res.StatusCode != http.StatusOK {
		return nil, unavailable
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	var rows []Article
	if custom && typ == "application/json" {
		var result struct {
			Results []struct {
				Title   string `json:"title"`
				URL     string `json:"url"`
				Content string `json:"content"`
			} `json:"results"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			return nil, err
		}
		for _, item := range result.Results {
			rows = append(rows, Article{Title: item.Title, Source: item.URL, Snippet: item.Content})
		}
	} else if !custom && typ == "text/html" {
		rows = parsePublicResults(string(body))
	}
	seen := map[string]bool{}
	out := make([]Article, 0, 5)
	clean := func(s string, n int) string { return clipped(stdhtml.UnescapeString(tags.ReplaceAllString(s, "")), n) }
	for _, item := range rows {
		if seen[item.Source] || !publicLink(item.Source) {
			continue
		}
		u, _ := url.Parse(item.Source)
		if strings.HasSuffix(u.Hostname(), ".bing.com") && strings.HasPrefix(u.Path, "/ck/") {
			continue
		}
		item.Title = clean(item.Title, 120)
		if item.Title == "" {
			continue
		}
		item.Snippet = clean(item.Snippet, 230)
		seen[item.Source] = true
		out = append(out, item)
		if len(out) == 5 {
			break
		}
	}
	if len(out) == 0 {
		return nil, unavailable
	}
	return out, nil
}

func parsePublicResults(source string) []Article {
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return nil
	}
	var rows []Article
	text := func(n *html.Node) string {
		var b strings.Builder
		for child := range n.Descendants() {
			if child.Type == html.TextNode {
				b.WriteString(child.Data)
			}
		}
		return b.String()
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "li" {
			continue
		}
		result := false
		for _, a := range n.Attr {
			if a.Key == "class" && strings.Contains(" "+a.Val+" ", " b_algo ") {
				result = true
			}
		}
		if !result {
			continue
		}
		var item Article
		for child := range n.Descendants() {
			if child.Type != html.ElementNode {
				continue
			}
			if child.Data == "a" && child.Parent.Data == "h2" && item.Title == "" {
				item.Title = text(child)
				for _, a := range child.Attr {
					if a.Key == "href" {
						item.Source = a.Val
					}
				}
			}
			if child.Data == "p" && item.Snippet == "" {
				item.Snippet = text(child)
			}
		}
		rows = append(rows, item)
		if len(rows) >= 20 {
			break
		}
	}
	return rows
}
