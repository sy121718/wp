package compliance

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	json "go_wp/pkg/jsonx"
	"golang.org/x/net/html"
)

// GEOIssue 仅指出待复核的内容和可定位的组件，不传递正文或结构化数据。
type GEOIssue struct {
	Kind, NodeID string
}

// InspectGEO 是站内内容自评。仅统计适用项，各项等权，不预测搜索排名或引用率。
func InspectGEO(markup []byte) (int, []GEOIssue, error) {
	root, err := html.Parse(bytes.NewReader(markup))
	if err != nil {
		return 0, nil, err
	}
	score, issues := InspectGEODocument(root)
	return score, issues, nil
}

// InspectGEODocument 只读已解析的页面，供发布检查复用同一棵 DOM 树。
func InspectGEODocument(root *html.Node) (int, []GEOIssue) {
	g := geoFacts{paragraphs: make(map[string]bool)}
	g.read(root, "", false)
	var issues []GEOIssue
	checks := 0
	check := func(ok bool, kind, id string) {
		checks++
		if !ok {
			issues = append(issues, GEOIssue{Kind: kind, NodeID: id})
		}
	}
	check(!g.restricted, "geo-index", "")
	check(g.headings == 1, "geo-entity", g.headingID)
	check(g.block.Len() > 0 && !g.duplicate, "geo-text", g.textID)
	check(g.facts, "geo-facts", g.bodyID)
	check(g.link, "geo-links", g.bodyID)
	if g.article {
		check(g.author && g.date, "geo-source", g.articleID)
	}
	if g.markup {
		if g.headings == 1 && len(g.names) == 1 {
			h, name := strings.ToLower(strings.Join(strings.Fields(g.heading.String()), " ")), strings.ToLower(strings.Join(strings.Fields(g.names[0]), " "))
			g.invalid = g.invalid || (!strings.Contains(h, name) && !strings.Contains(name, h))
		}
		check(!g.invalid, "geo-markup", "")
	}
	if g.product {
		check(!g.missingProduct, "geo-product", g.productID)
	}
	return ((checks-len(issues))*100 + checks/2) / checks, issues
}

type geoFacts struct {
	restricted, facts, link, duplicate              bool
	article, author, date                           bool
	product, missingProduct                         bool
	markup, invalid                                 bool
	headings                                        int
	bodyID, textID, headingID, articleID, productID string
	canonical                                       *url.URL
	paragraphs                                      map[string]bool
	names                                           []string
	heading, block                                  strings.Builder
}

var (
	geoClass  = regexp.MustCompile(`^sky-c-([a-zA-Z0-9_-]{1,64})$`)
	geoHidden = regexp.MustCompile(`(?i)(?:^|;)\s*(?:display\s*:\s*none|visibility\s*:\s*hidden)\s*(?:!important\s*)?(?:;|$)`)
)

func geoAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}

func geoHiddenElement(n *html.Node) bool {
	for _, a := range n.Attr {
		if a.Key == "hidden" || a.Key == "aria-hidden" && strings.EqualFold(a.Val, "true") || a.Key == "style" && geoHidden.MatchString(a.Val) {
			return true
		}
	}
	return false
}

// 只读静态 HTML，忽略导航、脚本和显式隐藏区域，不推断样式或脚本执行后的状态。
func (g *geoFacts) read(n *html.Node, id string, inHeading bool) {
	if n.Type == html.TextNode {
		text := strings.TrimSpace(n.Data)
		if text != "" {
			if inHeading {
				g.heading.WriteString(n.Data)
			} else {
				g.block.WriteString(n.Data)
			}
		}
		return
	}
	if n.Type != html.DocumentNode && n.Type != html.ElementNode || geoHiddenElement(n) {
		return
	}
	for class := range strings.FieldsSeq(geoAttr(n, "class")) {
		if class == "sky-skip-link" {
			return
		}
		if match := geoClass.FindStringSubmatch(class); match != nil {
			id = match[1]
			break
		}
	}
	switch n.Data {
	case "title", "style", "noscript", "template", "svg", "nav", "footer", "aside", "iframe":
		return
	case "script":
		if strings.EqualFold(geoAttr(n, "type"), "application/ld+json") {
			g.schema(n, id)
		}
		return
	case "meta":
		name := geoAttr(n, "name")
		if name == "" {
			name = geoAttr(n, "property")
		}
		switch strings.ToLower(name) {
		case "robots", "googlebot":
			for _, directive := range strings.FieldsFunc(strings.ToLower(geoAttr(n, "content")), func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
				switch directive {
				case "noindex", "none", "nosnippet", "max-snippet:0":
					g.restricted = true
				}
			}
		case "author":
			g.author = g.author || geoAttr(n, "content") != ""
		case "article:published_time", "article:modified_time":
			g.date = g.date || geoAttr(n, "content") != ""
		}
		return
	case "link":
		if strings.EqualFold(geoAttr(n, "rel"), "canonical") {
			if u, err := url.Parse(geoAttr(n, "href")); err == nil {
				g.canonical = u
			}
		}
		return
	case "main":
		g.bodyID = id
		if g.headings == 0 {
			g.headingID = id
		}
		if !g.duplicate {
			g.textID = id
		}
	case "article":
		g.article, g.articleID = true, id
	case "h1":
		inHeading = true
		g.heading.Reset()
	case "h2", "h3", "h4", "h5", "h6":
		return
	case "a":
		g.author = g.author || hasToken(geoAttr(n, "rel"), "author")
		g.link = g.link || g.internal(geoAttr(n, "href"))
	case "time":
		g.date = g.date || geoAttr(n, "datetime") != ""
	}
	if geoAttr(n, "itemprop") == "author" {
		g.author = true
	}
	start := g.block.Len()
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		g.read(child, id, inHeading)
	}
	switch n.Data {
	case "h1":
		if g.heading.Len() != 0 {
			g.headings++
			g.headingID = id
		}
	case "p", "li", "td", "dd", "figcaption", "blockquote":
		if g.block.Len() > start {
			g.facts = true
		}
		// 短标签、规格值等重复很常见，只提示完整段落的重复。
		if n.Data == "p" {
			text := strings.Join(strings.Fields(g.block.String()[start:]), " ")
			if utf8.RuneCountInString(text) < 20 {
				return
			}
			if g.paragraphs[text] && !g.duplicate {
				g.duplicate, g.textID = true, id
			}
			g.paragraphs[text] = true
		}
	}
}

func (g *geoFacts) internal(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Path == "" || strings.Contains(raw, "\\") || u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http" {
		return false
	}
	if u.Host != "" && (g.canonical == nil || !strings.EqualFold(u.Host, g.canonical.Host)) {
		return false
	}
	return g.canonical == nil || g.canonical.ResolveReference(u).Path != g.canonical.Path
}

func (g *geoFacts) schema(n *html.Node, id string) {
	g.markup = true
	var v any
	if n.FirstChild == nil || json.Unmarshal([]byte(n.FirstChild.Data), &v) != nil {
		g.invalid = true
		return
	}
	switch v.(type) {
	case map[string]any, []any:
	default:
		g.invalid = true
		return
	}
	for _, node := range mainEntities(v) {
		for _, kind := range typeNames(node) {
			switch kind {
			case "article", "blogposting", "newsarticle":
				g.article, g.articleID = true, id
				g.author = g.author || geoAuthor(node["author"])
				g.date = g.date || nodeString(node, "datePublished") != "" || nodeString(node, "dateModified") != ""
			case "product":
				g.product = true
				identifier := false
				for _, key := range []string{"sku", "mpn", "gtin", "gtin8", "gtin12", "gtin13", "gtin14", "productID"} {
					identifier = identifier || nodeString(node, key) != ""
				}
				if !identifier || !geoOffer(node["offers"]) {
					g.missingProduct, g.productID = true, id
				}
			default:
				continue
			}
			name := nodeString(node, "headline")
			if name == "" {
				name = nodeString(node, "name")
			}
			if name != "" {
				g.names = append(g.names, name)
			}
		}
	}
}

func geoAuthor(v any) bool {
	switch author := v.(type) {
	case string:
		return strings.TrimSpace(author) != ""
	case map[string]any:
		return nodeString(author, "name") != "" || nodeString(author, "@id") != ""
	case []any:
		for _, item := range author {
			if geoAuthor(item) {
				return true
			}
		}
	}
	return false
}

func geoOffer(v any) bool {
	switch offer := v.(type) {
	case map[string]any:
		price := nodeString(offer, "price") != "" || nodeString(offer, "lowPrice") != ""
		if _, ok := offer["price"].(float64); ok {
			price = true
		}
		return price && nodeString(offer, "priceCurrency") != "" && nodeString(offer, "availability") != ""
	case []any:
		for _, item := range offer {
			if geoOffer(item) {
				return true
			}
		}
	}
	return false
}
