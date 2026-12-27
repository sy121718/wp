package pubservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/publish"
	"golang.org/x/net/html"
)

const auditDefaultPageLimit = 1000

type publishedLink struct {
	href     string
	nofollow bool
}
type publishedPage struct {
	document            AuditDocument
	lang                string
	canonicals          []string
	base                *url.URL
	noindex, nofollow   bool
	links               []publishedLink
	resources           []PerformanceAsset
	inlineJS, inlineCSS []string
	performance         PerformancePage
}

// readAuditHTML 只读取已确定的产物文件，失败不能转换成合法零值。
func readAuditHTML(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, sitemapHTMLLimit+1))
	if err := errors.Join(readErr, f.Close()); err != nil {
		return nil, err
	}
	if len(raw) > sitemapHTMLLimit {
		return nil, fmt.Errorf("激活 HTML 超出审计上限")
	}
	return raw, nil
}

func auditTokens(value string) []string {
	return strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n' })
}

func publishedPageFacts(path, origin string, raw []byte) (publishedPage, error) {
	doc, err := ParseAuditDocument(path, bytes.NewReader(raw))
	if err != nil {
		return publishedPage{}, err
	}
	root, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return publishedPage{}, err
	}
	base, err := url.Parse(strings.TrimRight(origin, "/") + path)
	if err != nil {
		return publishedPage{}, err
	}
	page := publishedPage{document: doc, base: base, performance: PerformancePage{Path: path, HTMLBytes: int64(len(raw)), DependenciesComplete: true}}
	hasBase := false
	var walk func(*html.Node, bool)
	walk = func(n *html.Node, head bool) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "template":
				return
			case "html":
				page.lang = strings.TrimSpace(sitemapHTMLAttr(n, "lang"))
			case "head":
				head = true
			case "body":
				head = false
			case "base":
				if head && !hasBase {
					if target, e := page.base.Parse(sitemapHTMLAttr(n, "href")); e == nil && (validSitemapImageURL(target) || target.Host == "" && target.Scheme == "") {
						page.base, hasBase = target, true
					}
				}
			case "meta":
				name := strings.ToLower(sitemapHTMLAttr(n, "name"))
				if head && (name == "robots" || name == "googlebot") {
					for _, token := range auditTokens(sitemapHTMLAttr(n, "content")) {
						page.noindex = page.noindex || token == "noindex" || token == "none"
						page.nofollow = page.nofollow || token == "nofollow" || token == "none"
					}
				}
			case "a":
				if href := sitemapHTMLAttr(n, "href"); href != "" {
					page.links = append(page.links, publishedLink{href, slices.Contains(auditTokens(sitemapHTMLAttr(n, "rel")), "nofollow")})
				}
			case "script":
				typ := strings.ToLower(sitemapHTMLAttr(n, "type"))
				if typ != "" && typ != "module" && typ != "text/javascript" && typ != "application/javascript" {
					break
				}
				mode := "blocking"
				if hasAuditAttribute(n, "async") {
					mode = "async"
				} else if hasAuditAttribute(n, "defer") || typ == "module" {
					mode = "defer"
				}
				if mode == "blocking" {
					page.performance.BlockingScripts++
				} else {
					page.performance.DeferredScripts++
				}
				if src := sitemapHTMLAttr(n, "src"); src != "" {
					page.resources = append(page.resources, PerformanceAsset{URL: src, Kind: "script", Loading: mode})
				} else {
					page.inlineJS = append(page.inlineJS, auditNodeText(n))
				}
			case "style":
				page.inlineCSS = append(page.inlineCSS, auditNodeText(n))
			case "link":
				if head && slices.Contains(auditTokens(sitemapHTMLAttr(n, "rel")), "canonical") {
					page.canonicals = append(page.canonicals, sitemapHTMLAttr(n, "href"))
				}
				if slices.Contains(auditTokens(sitemapHTMLAttr(n, "rel")), "stylesheet") {
					mode := "stylesheet"
					if media := sitemapHTMLAttr(n, "media"); media != "" && !strings.EqualFold(media, "all") && !strings.EqualFold(media, "screen") {
						mode = "conditional"
					}
					page.resources = append(page.resources, PerformanceAsset{URL: sitemapHTMLAttr(n, "href"), Kind: "style", Loading: mode})
				}
			case "img":
				if sitemapHTMLAttr(n, "srcset") != "" {
					page.performance.ResponsiveSets++
					page.performance.DependenciesComplete = false
				}
				mode := "eager"
				if strings.EqualFold(sitemapHTMLAttr(n, "loading"), "lazy") {
					mode = "lazy"
					page.performance.LazyImages++
				} else {
					page.performance.EagerImages++
				}
				if strings.EqualFold(sitemapHTMLAttr(n, "fetchpriority"), "high") {
					page.performance.HighPriorityImages++
				}
				if src := sitemapHTMLAttr(n, "src"); src != "" {
					page.resources = append(page.resources, PerformanceAsset{URL: src, Kind: "image", Loading: mode})
				}
			case "source":
				if sitemapHTMLAttr(n, "srcset") != "" {
					page.performance.ResponsiveSets++
					page.performance.DependenciesComplete = false
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child, head)
		}
	}
	walk(root, false)
	page.document.Canonical = ""
	if len(page.canonicals) > 0 {
		page.document.Canonical = page.canonicals[0]
	}
	return page, nil
}

func hasAuditAttribute(n *html.Node, key string) bool {
	for _, attr := range n.Attr {
		if strings.EqualFold(attr.Key, key) {
			return true
		}
	}
	return false
}

func auditNodeText(n *html.Node) string {
	var out strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.TextNode {
			out.WriteString(child.Data)
		}
	}
	return out.String()
}

func auditInternalPath(base *url.URL, href, siteHost string) (string, bool) {
	if strings.HasPrefix(strings.TrimSpace(href), "#") {
		return "", false
	}
	target, err := base.Parse(href)
	if err != nil || target.User != nil || target.Scheme != "" && target.Scheme != "http" && target.Scheme != "https" {
		return "", false
	}
	if !strings.EqualFold(target.Host, siteHost) {
		return "", false
	}
	path, err := publish.NormalizeURL(target.Path)
	return path, err == nil
}

func resolveAuditRedirect(path string, redirects map[string]string, origin *url.URL) (string, bool) {
	seen := map[string]bool{}
	for range 16 {
		if seen[path] {
			return "", false
		}
		seen[path] = true
		target, ok := redirects[path]
		if !ok {
			return path, true
		}
		base := *origin
		base.Path = path
		var valid bool
		path, valid = auditInternalPath(&base, target, origin.Host)
		if !valid {
			return "", false
		}
	}
	return "", false
}

func publishedInbound(pages []publishedPage, redirects map[string]string, origin *url.URL, homes map[string]bool, complete bool) []InboundPage {
	indexable := map[string]bool{}
	for _, page := range pages {
		if !page.noindex {
			indexable[page.document.Path] = true
		}
	}
	sources := map[string]map[string]bool{}
	for _, page := range pages {
		if page.noindex || page.nofollow {
			continue
		}
		for _, link := range page.links {
			if link.nofollow {
				continue
			}
			path, ok := auditInternalPath(page.base, link.href, origin.Host)
			if !ok {
				continue
			}
			path, ok = resolveAuditRedirect(path, redirects, origin)
			if !ok || path == page.document.Path || !indexable[path] {
				continue
			}
			if sources[path] == nil {
				sources[path] = map[string]bool{}
			}
			sources[path][page.document.Path] = true
		}
	}
	out := make([]InboundPage, 0, len(indexable))
	for _, page := range pages {
		path := page.document.Path
		if !indexable[path] {
			continue
		}
		from := make([]string, 0, len(sources[path]))
		for source := range sources[path] {
			from = append(from, source)
		}
		slices.Sort(from)
		out = append(out, InboundPage{Path: path, Title: page.document.Title, Inbound: len(from), InboundKnown: complete, Home: homes[path], Orphan: complete && !homes[path] && len(from) == 0, Sources: from})
	}
	return out
}

func collectPublishedAudit(ctx context.Context, dir, origin string, routes []pubmodel.AuditRoute, maxPages int, homes map[string]bool) (AuditResult, error) {
	paths, redirects := []string{}, map[string]string{}
	active := map[string]bool{}
	for _, route := range routes {
		if route.RouteKind != pubmodel.RouteActive && route.RouteKind != pubmodel.RouteRedirect {
			continue
		}
		active[route.Path] = true
		if route.RouteKind == pubmodel.RouteActive {
			paths = append(paths, route.Path)
		} else {
			redirects[route.Path] = route.RedirectTarget
		}
	}
	if maxPages == 0 {
		maxPages = auditDefaultPageLimit
	}
	if maxPages < 1 || maxPages > 5000 {
		return AuditResult{}, fmt.Errorf("审计扫描上限无效")
	}
	restricted := map[string]bool{}
	coverage := AuditCoverage{Available: true, Expected: len(paths), Limit: maxPages, Complete: len(paths) <= maxPages}
	if len(paths) > maxPages {
		coverage.TruncatedBy = "page_limit"
		paths = paths[:maxPages]
	}
	pages, docs := make([]publishedPage, 0, len(paths)), make([]AuditDocument, 0, len(paths))
	var htmlBytes int64
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return AuditResult{}, err
		}
		file, ok := activeHTMLFile(dir, path)
		if !ok {
			return AuditResult{}, fmt.Errorf("激活页面缺少 HTML 产物 %q", path)
		}
		guard, guardErr := publish.ReadGuardMeta(filepath.Dir(file))
		if guardErr != nil {
			return AuditResult{}, fmt.Errorf("读取激活访问守卫 %q: %w", path, guardErr)
		}
		if guard != nil {
			restricted[path] = true
			coverage.Restricted++
			coverage.Scanned++
			continue
		}
		raw, err := readAuditHTML(file)
		if err != nil {
			return AuditResult{}, fmt.Errorf("读取激活页面 %q: %w", path, err)
		}
		htmlBytes += int64(len(raw))
		if htmlBytes > 64<<20 {
			coverage.Complete = false
			coverage.TruncatedBy = "html_budget"
			break
		}
		page, err := publishedPageFacts(path, origin, raw)
		if err != nil {
			return AuditResult{}, fmt.Errorf("解析激活页面 %q: %w", path, err)
		}
		pages, docs = append(pages, page), append(docs, page.document)
		coverage.Scanned++
		if !page.noindex {
			coverage.Indexable++
		}
	}
	base, err := url.Parse(origin)
	if err != nil {
		return AuditResult{}, err
	}
	result := newAuditResult(len(docs), AuditSite(docs, active))
	result.Coverage = coverage
	result.Routing = publishedRoutingAudit(pages, routes, base, restricted, coverage.Complete)
	result.Inbound = publishedInbound(pages, redirects, base, homes, coverage.Complete)
	publicRoutes := make(map[string]bool, len(pages))
	for _, page := range pages {
		publicRoutes[page.document.Path] = true
	}
	result.Performance = publishedPerformance(ctx, dir, pages, base, publicRoutes)
	return result, nil
}

func auditAssetFile(dir string, target *url.URL, active map[string]bool) string {
	path := strings.TrimPrefix(target.Path, "/")
	clean, ok := publish.CleanSiteRel(target.Path)
	if !ok || clean != path || !filepath.IsLocal(path) || strings.Contains(path, "\\") {
		return ""
	}
	if strings.HasPrefix(path, "_assets/") {
		root := filepath.Join(publish.SharedAssetRoot(), "_assets")
		info, err := os.Lstat(root)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return ""
		}
		return auditContainedFile(root, strings.TrimPrefix(clean, "_assets/"))
	}
	best := ""
	for entry := range active {
		prefix := strings.TrimSuffix(entry, "/") + "/"
		if strings.HasPrefix(target.Path, prefix) && len(prefix) > len(best) {
			best = prefix
		}
	}
	if best == "" {
		return ""
	}
	entry := strings.TrimSuffix(best, "/")
	if entry == "" {
		entry = "/"
	}
	file, ok := activeHTMLFile(dir, entry)
	if !ok {
		return ""
	}
	rest := strings.TrimPrefix(target.Path, best)
	if !filepath.IsLocal(rest) {
		return ""
	}
	return auditContainedFile(filepath.Dir(file), rest)
}

// 产物入口本身可以是激活软链，但其附属资源不得跳出同一真实产物目录。
func auditContainedFile(root, relative string) string {
	if !filepath.IsLocal(relative) {
		return ""
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ""
	}
	file := filepath.Join(root, filepath.FromSlash(relative))
	parent, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(realRoot, parent)
	if err != nil || rel != "." && !filepath.IsLocal(rel) {
		return ""
	}
	if realFile, err := filepath.EvalSymlinks(file); err == nil {
		rel, err = filepath.Rel(realRoot, realFile)
		if err != nil || !filepath.IsLocal(rel) {
			return ""
		}
	} else if !os.IsNotExist(err) {
		return ""
	}
	return file
}
