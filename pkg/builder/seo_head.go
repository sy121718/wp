package builder

import (
	"fmt"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"html"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"go_wp/pkg/builder/source"
	"go_wp/pkg/seo"
)

type Alternate struct {
	Lang    string
	Href    string
	Default bool
}

const (
	robotIndex    = "index"
	robotNoIndex  = "noindex"
	robotFollow   = "follow"
	robotNoFollow = "nofollow"
)

func robotsContent(index, follow string) string {
	idx := strings.ToLower(strings.TrimSpace(index))
	fol := strings.ToLower(strings.TrimSpace(follow))
	if idx == "" {
		idx = robotIndex
	}
	if fol == "" {
		fol = robotFollow
	}
	if idx == robotIndex && fol == robotFollow {
		return ""
	}
	return idx + "," + fol
}

func ogType(schemaType string) string {
	switch strings.ToLower(strings.TrimSpace(schemaType)) {
	case "article":
		return "article"
	case "product":
		return "product"
	}
	return "website"
}

func BuildSEOHead(seo SEO, pageURL, title, description, breadcrumbHome string, alternates []Alternate) string {
	return BuildSEOHeadWithSite(seo, pageURL, title, description, breadcrumbHome, alternates, "", "")
}

func ogLocale(lang string) string {
	l := strings.TrimSpace(lang)
	if l == "" {
		return ""
	}
	return strings.ReplaceAll(l, "-", "_")
}

// SEOHeadOptions 是渲染 SEO head 需要的站点和实体上下文。
type SEOHeadOptions struct {
	SiteName      string
	Lang          string
	BaseURL       string
	HasBreadcrumb bool
	Article       *source.ArticleMetadata
}

func BuildSEOHeadWithSite(seo SEO, pageURL, title, description, breadcrumbHome string, alternates []Alternate, siteName, lang string) string {
	return BuildSEOHeadWithOptions(seo, pageURL, title, description, breadcrumbHome, alternates, SEOHeadOptions{SiteName: siteName, Lang: lang})
}

// BuildSEOHeadWithOptions 按工程站点域名（BaseURL）生成绝对 canonical/hreflang/og:image；
// BaseURL 为空时回退进程级 WP_SITE_BASE_URL。
func BuildSEOHeadWithOptions(seo SEO, pageURL, title, description, breadcrumbHome string, alternates []Alternate, opts SEOHeadOptions) string {
	if title == "" {
		title = seo.Title
	}
	if description == "" {
		description = seo.Description
	}
	base := resolveSEOBase(opts.BaseURL)
	var sb strings.Builder
	esc := html.EscapeString

	canonical := absoluteURLWithBase(canonicalPublicPath(strings.TrimSpace(seo.Canonical)), base)
	if canonical == "" {
		canonical = absoluteURLWithBase(canonicalPublicPath(strings.TrimSpace(pageURL)), base)
	}
	if canonical != "" {
		fmt.Fprintf(&sb, "<link rel=\"canonical\" href=\"%s\">\n", esc(canonical))
	}
	pubURL := absoluteURLWithBase(canonicalPublicPath(strings.TrimSpace(pageURL)), base)
	if pubURL == "" {
		pubURL = canonical
	}
	ogImage := absoluteURLWithBase(strings.TrimSpace(seo.OGImage), base)
	if rb := robotsContent(seo.RobotsIndex, seo.RobotsFollow); rb != "" {
		fmt.Fprintf(&sb, "<meta name=\"robots\" content=\"%s\">\n", esc(rb))
	}
	if title != "" {
		fmt.Fprintf(&sb, "<meta property=\"og:title\" content=\"%s\">\n", esc(title))
		fmt.Fprintf(&sb, "<meta name=\"twitter:title\" content=\"%s\">\n", esc(title))
	}
	if description != "" {
		fmt.Fprintf(&sb, "<meta property=\"og:description\" content=\"%s\">\n", esc(description))
		fmt.Fprintf(&sb, "<meta name=\"twitter:description\" content=\"%s\">\n", esc(description))
	}
	if pubURL != "" {
		fmt.Fprintf(&sb, "<meta property=\"og:url\" content=\"%s\">\n", esc(pubURL))
	}
	if sn := strings.TrimSpace(opts.SiteName); sn != "" {
		fmt.Fprintf(&sb, "<meta property=\"og:site_name\" content=\"%s\">\n", esc(sn))
	}
	if loc := ogLocale(opts.Lang); loc != "" {
		fmt.Fprintf(&sb, "<meta property=\"og:locale\" content=\"%s\">\n", esc(loc))
	}
	fmt.Fprintf(&sb, "<meta property=\"og:type\" content=\"%s\">\n", ogType(seo.SchemaType))
	if ogImage != "" {
		fmt.Fprintf(&sb, "<meta property=\"og:image\" content=\"%s\">\n", esc(ogImage))
		fmt.Fprintf(&sb, "<meta name=\"twitter:image\" content=\"%s\">\n", esc(ogImage))
		fmt.Fprint(&sb, "<meta name=\"twitter:card\" content=\"summary_large_image\">\n")
	} else {
		fmt.Fprint(&sb, "<meta name=\"twitter:card\" content=\"summary\">\n")
	}
	if ld := buildJSONLD(canonical, title, description, ogImage, seo.SchemaType, seo.ProductOffer, breadcrumbHome, opts, base); ld != "" {
		sb.WriteString(ld)
		sb.WriteString("\n")
	}
	sb.WriteString(alternateLinks(normalizeAlternatesWithBase(alternates, base)))
	return strings.TrimRight(sb.String(), "\n")
}

func resolveSEOBase(base string) string {
	if v := strings.TrimRight(strings.TrimSpace(base), "/"); v != "" {
		return v
	}
	return strings.TrimRight(strings.TrimSpace(os.Getenv(siteBaseURLEnv)), "/")
}

func siteBasePathWithBase(base string) string {
	base = resolveSEOBase(base)
	if base == "" {
		return ""
	}
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return strings.TrimRight(u.Path, "/")
}

func absoluteURLWithBase(raw, base string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	lower := strings.ToLower(u)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(u, "//") {
		return u
	}
	base = resolveSEOBase(base)
	if base == "" {
		return u
	}
	return seo.JoinURL(base, u)
}

func canonicalPublicPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if path == "/index" || path == "/index.html" {
		return "/"
	}
	if strings.HasSuffix(path, "/index") {
		parent := strings.TrimSuffix(path, "/index")
		if parent == "" {
			return "/"
		}
		return parent
	}
	if strings.HasSuffix(path, "/index.html") {
		parent := strings.TrimSuffix(path, "/index.html")
		if parent == "" {
			return "/"
		}
		return parent
	}
	return path
}

func normalizeAlternatesWithBase(alternates []Alternate, base string) []Alternate {
	if len(alternates) == 0 {
		return nil
	}
	out := make([]Alternate, 0, len(alternates))
	for _, a := range alternates {
		a.Href = absoluteURLWithBase(canonicalPublicPath(a.Href), base)
		out = append(out, a)
	}
	return out
}

func alternateLinks(alternates []Alternate) string {
	valid := make([]Alternate, 0, len(alternates))
	for _, a := range alternates {
		if strings.TrimSpace(a.Lang) == "" || strings.TrimSpace(a.Href) == "" {
			continue
		}
		valid = append(valid, a)
	}
	if len(valid) < 2 {
		return ""
	}

	main := make([]Alternate, 0, len(valid))
	xdefault := ""
	for _, a := range valid {
		if a.Default && xdefault == "" {
			xdefault = a.Href
		}
		main = append(main, a)
	}
	for i := 1; i < len(main); i++ {
		for j := i; j > 0 && main[j].Lang < main[j-1].Lang; j-- {
			main[j], main[j-1] = main[j-1], main[j]
		}
	}
	var sb strings.Builder
	esc := html.EscapeString
	for _, a := range main {
		fmt.Fprintf(&sb, "<link rel=\"alternate\" hreflang=\"%s\" href=\"%s\">\n", esc(a.Lang), esc(a.Href))
	}
	if xdefault != "" {
		fmt.Fprintf(&sb, "<link rel=\"alternate\" hreflang=\"x-default\" href=\"%s\">\n", esc(xdefault))
	}
	return sb.String()
}

const schemaOrgContext = "https://schema.org"

const siteBaseURLEnv = "WP_SITE_BASE_URL"

const siteSearchQueryParam = "q"

func siteRoot(canonical, base string) string {
	base = resolveSEOBase(base)
	if base != "" {
		if u, err := url.Parse(base); err == nil && u.Scheme != "" && u.Host != "" {
			return strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/")
		}
	}
	u, err := url.Parse(strings.TrimSpace(canonical))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func isHomeCanonical(canonical, base string) bool {
	c := strings.TrimSpace(canonical)
	if c == "" {
		return false
	}
	if strings.HasPrefix(c, "/") {
		return c == "/"
	}
	u, err := url.Parse(c)
	if err != nil || u.Opaque != "" {
		return false
	}
	base = resolveSEOBase(base)
	if base != "" {
		if bu, berr := url.Parse(base); berr == nil {
			prefix := strings.TrimRight(bu.Path, "/")
			if prefix != "" {
				p := strings.TrimRight(u.Path, "/")
				if strings.HasPrefix(p, prefix) {
					u.Path = strings.TrimPrefix(p, prefix)
				}
			}
		}
	}
	return u.Path == "" || u.Path == "/"
}

func homeSiteRoot(canonical, name, base string) string {
	if strings.TrimSpace(name) == "" || !isHomeCanonical(canonical, base) {
		return ""
	}
	root := siteRoot(canonical, base)
	if root == "" {
		return ""
	}
	return root + "/"
}

func organizationNode(home, name, logo string) map[string]any {
	node := map[string]any{
		"@type": "Organization",
		"@id":   home + "#organization",
		"name":  name,
		"url":   home,
	}
	if logo != "" {
		node["logo"] = logo
	}
	return node
}

func websiteNode(home, name string) map[string]any {
	return map[string]any{
		"@type": "WebSite",
		"@id":   home + "#website",
		"name":  name,
		"url":   home,
		"potentialAction": map[string]any{
			"@type": "SearchAction",
			"target": map[string]any{
				"@type":       "EntryPoint",
				"urlTemplate": home + "?" + siteSearchQueryParam + "={search_term_string}",
			},
			"query-input": "required name=search_term_string",
		},
	}
}

var schemaTypeMap = map[string]string{
	"website": "WebSite", "article": "Article", "product": "Product", "itemlist": "ItemList",
}

// 仅接受日历日或显式带时区的时间，保持来源的精度和时区。
var articleTimestamp = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)

func articleDate(raw string) (string, time.Time) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", time.Time{}
	}
	layout := time.DateOnly
	if articleTimestamp.MatchString(value) {
		layout = time.RFC3339Nano
	}
	t, err := time.Parse(layout, value)
	if err != nil || t.IsZero() || t.Year() == 0 {
		return "", time.Time{}
	}
	return value, t
}

func addArticleMetadata(doc map[string]any, canonical string, article source.ArticleMetadata) {
	if canonical != "" {
		doc["mainEntityOfPage"] = map[string]string{"@type": "WebPage", "@id": canonical}
	}
	if name := strings.TrimSpace(article.Author); name != "" {
		// 公开署名无法区分个人和机构。
		doc["author"] = map[string]string{"name": name}
	}
	published, p := articleDate(article.PublishedAt)
	if published != "" {
		doc["datePublished"] = published
	}
	modified, m := articleDate(article.UpdatedAt)
	if modified == "" {
		return
	}
	// 一端没有时分秒时只比较日历日，不假定午夜或服务器时区。
	if published != "" {
		earlier := m.Before(p)
		if len(published) == len(time.DateOnly) || len(modified) == len(time.DateOnly) {
			earlier = modified[:len(time.DateOnly)] < published[:len(time.DateOnly)]
		}
		if earlier {
			return
		}
	}
	doc["dateModified"] = modified
}

func buildJSONLD(url, title, description, image, schemaType string, offer *ProductOfferLD, breadcrumbHome string, opts SEOHeadOptions, base string) string {
	if title == "" && description == "" {
		return ""
	}
	typeName := "WebPage"
	if v, ok := schemaTypeMap[strings.ToLower(strings.TrimSpace(schemaType))]; ok {
		typeName = v
	}
	doc := map[string]any{
		"@context": schemaOrgContext,
		"@type":    typeName,
	}
	if title != "" {
		doc["name"] = title
		// Product 不使用 headline（Product 结构化数据无此属性）。
		if typeName != "Product" {
			doc["headline"] = title
		}
	}
	if description != "" {
		doc["description"] = description
	}
	if url != "" {
		doc["url"] = url
	}
	if image != "" {
		doc["image"] = image
	}
	if typeName == "Article" && opts.Article != nil {
		addArticleMetadata(doc, url, *opts.Article)
	}
	if offer != nil && strings.EqualFold(schemaType, "product") {
		if offer.SKU != "" {
			doc["sku"] = offer.SKU
		}
		if offer.Price != "" {
			entry := map[string]any{
				"@type":         "Offer",
				"price":         offer.Price,
				"priceCurrency": seoDefaultString(offer.PriceCurrency, i18n.GetDefaultCurrency()),
				"url":           url,
			}
			if status := strings.TrimSpace(offer.Availability); status != "" {
				entry["availability"] = schemaOrgContext + "/" + status
			}
			doc["offers"] = entry
		}
		if offer.RatingCount > 0 && offer.RatingValue > 0 {
			doc["aggregateRating"] = map[string]any{
				"@type":       "AggregateRating",
				"ratingValue": offer.RatingValue,
				"reviewCount": offer.RatingCount,
			}
		}
	}
	if !opts.HasBreadcrumb {
		if crumbs := breadcrumbList(url, breadcrumbHome, base); len(crumbs) > 1 {
			doc["breadcrumb"] = map[string]any{
				"@type":           "BreadcrumbList",
				"itemListElement": crumbs,
			}
		}
	}

	orgName := strings.TrimSpace(opts.SiteName)
	if orgName == "" {
		orgName = title
	}
	if home := homeSiteRoot(url, orgName, base); home != "" {
		graph := make([]any, 0, 3)
		graph = append(graph, organizationNode(home, orgName, image))
		if typeName == "WebSite" {

			for k, v := range websiteNode(home, orgName) {
				doc[k] = v
			}
		} else {
			graph = append(graph, websiteNode(home, orgName))
		}
		graph = append(graph, doc)
		doc = map[string]any{"@context": schemaOrgContext, "@graph": graph}
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	return "<script type=\"application/ld+json\">" + string(b) + "</script>"
}

func breadcrumbList(rawURL, homeName, baseURL string) []map[string]any {
	homeName = strings.TrimSpace(homeName)
	if homeName == "" {
		homeName = "Home"
	}
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Opaque != "" {
		return nil
	}

	hostBase := ""
	if u.Host != "" {
		hostBase = "//" + u.Host
		if u.Scheme != "" {
			hostBase = u.Scheme + ":" + hostBase
		}
	}

	escapedPath := u.EscapedPath()
	baseURL = resolveSEOBase(baseURL)
	if baseURL != "" {
		if bu, berr := url.Parse(baseURL); berr == nil {
			prefix := strings.TrimRight(bu.EscapedPath(), "/")
			if prefix != "" && strings.HasPrefix(escapedPath, prefix) {
				escapedPath = strings.TrimPrefix(escapedPath, prefix)
			}
		}
	}
	parts := strings.Split(strings.TrimPrefix(escapedPath, "/"), "/")

	prefixPath := siteBasePathWithBase(baseURL)
	out := []map[string]any{{"@type": "ListItem", "position": 1, "name": homeName, "item": hostBase + prefixPath + "/"}}

	cur := hostBase + prefixPath
	for _, p := range parts {
		cur += "/" + p
		if p == "" {
			continue
		}
		name, _ := url.PathUnescape(p)
		out = append(out, map[string]any{
			"@type": "ListItem", "position": len(out) + 1, "name": name, "item": cur,
		})
	}
	return out
}

func seoDefaultString(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}
