package seoservice

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

type crawlCanonicalCandidate struct {
	Source string `json:"source"`
	Raw    string `json:"raw"`
}

type crawlParsedLink struct {
	Href     string
	Resolved string
	Internal bool
	Anchor   string
	NoFollow bool
}

type crawlParsedPage struct {
	Title          string
	TitlePresent   bool
	Description    string
	H1Count        int
	HeadingCount   int
	MetaRobots     []string
	Viewport       bool
	HasLang        bool
	TextCharacters int
	ScriptCount    int
	Canonicals     []crawlCanonicalCandidate
	Links          []crawlParsedLink
}

type crawlCanonicalEvidence struct {
	Status     string                    `json:"status"`
	URL        string                    `json:"url,omitempty"`
	Candidates []crawlCanonicalCandidate `json:"candidates,omitempty"`
}

// parseCrawlHTML 一次遍历提取标题、描述、canonical、robots、标题层级与可见文本。
func parseCrawlHTML(document, baseURL, userAgent string) *crawlParsedPage {
	page := &crawlParsedPage{}
	root, err := html.Parse(strings.NewReader(document))
	if err != nil {
		return page
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		base = &url.URL{}
	}
	pageHost := strings.ToLower(base.Host)
	var text strings.Builder

	var walk func(node *html.Node, inHead bool)
	walk = func(node *html.Node, inHead bool) {
		if node.Type == html.ElementNode {
			tag := strings.ToLower(node.Data)
			switch tag {
			case "head":
				inHead = true
			case "body":
				inHead = false
			case "title":
				if !page.TitlePresent {
					page.TitlePresent = true
					page.Title = normalizeCrawlSpace(textOfNode(node))
				}
			case "meta":
				handleCrawlMeta(page, node, userAgent)
			case "link":
				handleCrawlLink(page, node, inHead)
			case "base":
				if href := crawlAttr(node, "href"); href != "" {
					if resolved, err := base.Parse(href); err == nil {
						base = resolved
						pageHost = strings.ToLower(base.Host)
					}
				}
			case "a":
				handleCrawlAnchor(page, node, base, pageHost)
			case "h1", "h2", "h3", "h4", "h5", "h6":
				page.HeadingCount++
				if tag == "h1" {
					page.H1Count++
				}
			case "script":
				page.ScriptCount++
				return
			case "style", "noscript", "template":
				return
			case "html":
				if crawlAttr(node, "lang") != "" {
					page.HasLang = true
				}
			}
		}
		if node.Type == html.TextNode {
			if text.Len() < 2<<20 {
				text.WriteString(node.Data)
				text.WriteByte(' ')
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, inHead)
		}
	}
	walk(root, false)
	page.TextCharacters = utf8.RuneCountInString(strings.Join(strings.Fields(text.String()), " "))
	return page
}

func handleCrawlMeta(page *crawlParsedPage, node *html.Node, userAgent string) {
	name := strings.ToLower(strings.TrimSpace(crawlAttr(node, "name")))
	content := crawlAttr(node, "content")
	switch name {
	case "description":
		if page.Description == "" {
			page.Description = normalizeCrawlSpace(content)
		}
	case "robots":
		page.MetaRobots = append(page.MetaRobots, content)
	case "viewport":
		if strings.Contains(strings.ToLower(content), "width") {
			page.Viewport = true
		}
	default:
		if crawlAgentMatches(name, userAgent) {
			page.MetaRobots = append(page.MetaRobots, content)
		}
	}
}

func handleCrawlLink(page *crawlParsedPage, node *html.Node, inHead bool) {
	rel := strings.ToLower(crawlAttr(node, "rel"))
	isCanonical := false
	for _, token := range strings.Fields(rel) {
		if token == "canonical" {
			isCanonical = true
		}
	}
	if !isCanonical {
		return
	}
	source := "html-head"
	if !inHead {
		source = "html-body"
	}
	page.Canonicals = append(page.Canonicals, crawlCanonicalCandidate{
		Source: source, Raw: strings.TrimSpace(crawlAttr(node, "href")),
	})
}

const crawlMaxURLLen = 2000

func handleCrawlAnchor(page *crawlParsedPage, node *html.Node, base *url.URL, pageHost string) {
	if len(page.Links) >= 200 {
		return
	}
	href := strings.TrimSpace(crawlAttr(node, "href"))
	if href == "" {
		return
	}
	resolved, err := base.Parse(href)
	if err != nil || (resolved.Scheme != "http" && resolved.Scheme != "https") || resolved.Host == "" {
		return
	}
	resolved.Fragment = ""
	resolvedStr := resolved.String()
	if utf8.RuneCountInString(resolvedStr) > crawlMaxURLLen {
		return
	}
	page.Links = append(page.Links, crawlParsedLink{
		Href: href, Resolved: resolvedStr,
		Internal: strings.EqualFold(resolved.Host, pageHost),
		Anchor:   normalizeCrawlSpace(textOfNode(node)),
		NoFollow: crawlHasToken(crawlAttr(node, "rel"), "nofollow"),
	})
}

func crawlAttr(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func textOfNode(node *html.Node) string {
	var builder strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			builder.WriteString(n.Data)
		}
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "script", "style":
				return
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return builder.String()
}

func normalizeCrawlSpace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func splitCrawlDirectives(values []string) (noindex, nofollow bool) {
	for _, value := range values {
		for _, token := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
			return r == ',' || r == ';' || unicode.IsSpace(r)
		}) {
			switch token {
			case "none":
				noindex, nofollow = true, true
			case "noindex":
				noindex = true
			case "nofollow":
				nofollow = true
			}
		}
	}
	return noindex, nofollow
}

func crawlHasToken(raw, token string) bool {
	for _, value := range strings.Fields(raw) {
		if strings.EqualFold(value, token) {
			return true
		}
	}
	return false
}

func crawlAgentMatches(name, userAgent string) bool {
	if name == "" {
		return false
	}
	for _, product := range strings.Fields(userAgent) {
		product = strings.Trim(product, "();")
		product, _, _ = strings.Cut(product, "/")
		if strings.EqualFold(name, product) {
			return true
		}
	}
	return false
}

// crawlHeaderRobots 只交付当前爬虫适用的头指令；机器人作用域沿同一个头的后续逗号项延续。
func crawlHeaderRobots(values []string, userAgent string) []string {
	var selected []string
	for _, value := range values {
		applies := true
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if name, rest, scoped := strings.Cut(part, ":"); scoped {
				name = strings.ToLower(strings.TrimSpace(name))
				switch name {
				case "max-snippet", "max-image-preview", "max-video-preview", "unavailable_after":
					// 这些冒号分隔的是指令值，不是机器人名。
				default:
					if crawlRobotScopeName(name) {
						applies = crawlAgentMatches(name, userAgent)
						part = strings.TrimSpace(rest)
					}
				}
			}
			if applies && part != "" {
				selected = append(selected, part)
			}
		}
	}
	return selected
}

func crawlRobotScopeName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return true
}
