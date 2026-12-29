package pubservice

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"go_wp/pkg/publish"
	"go_wp/pkg/seo"

	"golang.org/x/net/html"
)

const sitemapHTMLLimit = 16 << 20

// 仅在一次发布根写锁内共享判定，激活切换后不能沿用前一次的结果。
// 守卫损坏时先排除该产物，覆盖旧站点文件后再把错误交给刷新任务。
type siteFileAccess struct {
	public   map[string]bool
	failures []error
}

func (a *siteFileAccess) allows(file string) bool {
	dir := filepath.Dir(file)
	if allowed, ok := a.public[dir]; ok {
		return allowed
	}
	guard, err := publish.ReadGuardMeta(dir)
	if err != nil {
		a.failures = append(a.failures, fmt.Errorf("读取站点文件访问守卫 %q: %w", dir, err))
	}
	if a.public == nil {
		a.public = make(map[string]bool)
	}
	allowed := err == nil && guard == nil
	a.public[dir] = allowed
	return allowed
}

func (a *siteFileAccess) result(err error) error {
	if len(a.failures) == 0 {
		return err
	}
	return errors.Join(err, errors.Join(a.failures...))
}

// sitemapEntriesFromActiveHTML 必须在当前发布根的写锁内调用，避免混读切换中的产物。
func (a *siteFileAccess) sitemapEntriesFromActiveHTML(withMedia bool, dir, baseURL string, entries []seo.SitemapEntry) ([]seo.SitemapEntry, error) {
	out := make([]seo.SitemapEntry, 0, len(entries))
	indexable := make(map[string]bool, len(entries))
	for _, entry := range entries {
		path, ok := strings.CutPrefix(entry.Loc, strings.TrimRight(baseURL, "/"))
		if !ok || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
			return nil, fmt.Errorf("Sitemap 条目不属于当前站点: %s", entry.Loc)
		}
		normalized, err := publish.NormalizeURL(path)
		if err != nil {
			return nil, fmt.Errorf("Sitemap 路由无效: %w", err)
		}
		rel := strings.TrimPrefix(normalized, "/")
		if rel == "" {
			rel = "index"
		}
		entryDir, _, err := publish.ActiveEntryDir(dir, rel)
		if err != nil {
			return nil, fmt.Errorf("定位已激活 Sitemap 产物 %s: %w", normalized, err)
		}
		file := filepath.Join(entryDir, "index.html")
		if !a.allows(file) {
			continue
		}
		f, err := os.Open(file)
		if err != nil {
			return nil, fmt.Errorf("读取已激活 Sitemap 产物 %s: %w", normalized, err)
		}
		media, readErr := readSitemapHTML(f, entry.Loc, withMedia)
		if err := errors.Join(readErr, f.Close()); err != nil {
			return nil, fmt.Errorf("解析已激活 Sitemap 产物 %s: %w", normalized, err)
		}
		if media.noindex {
			continue
		}
		entry.Images, entry.Videos = media.images, media.videos
		out = append(out, entry)
		indexable[entry.Loc] = true
	}
	for i := range out {
		alternates := make([]seo.SitemapAlternate, 0, len(out[i].Alternates))
		for _, alternate := range out[i].Alternates {
			if indexable[alternate.Href] {
				alternates = append(alternates, alternate)
			}
		}
		out[i].Alternates = alternates
	}
	return out, nil
}

type sitemapMedia struct {
	images  []string
	videos  []seo.SitemapVideo
	noindex bool
}

func readSitemapHTML(f *os.File, pageURL string, withMedia bool) (sitemapMedia, error) {
	info, err := f.Stat()
	if err != nil {
		return sitemapMedia{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > sitemapHTMLLimit {
		return sitemapMedia{}, errors.New("产物不是常规文件或超过 HTML 解析上限")
	}
	return sitemapHTMLFacts(withMedia, io.LimitReader(f, sitemapHTMLLimit), pageURL)
}

func robotsDirectives(content string) (noIndex, noImages bool) {
	for _, token := range strings.FieldsFunc(strings.ToLower(content), func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	}) {
		switch token {
		case "noindex", "none":
			noIndex = true
		case "noimageindex":
			noImages = true
		}
	}
	return
}

func sitemapIndexing(reader io.Reader) (sitemapMedia, error) {
	z := html.NewTokenizer(reader)
	templateDepth := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			if err := z.Err(); err != io.EOF {
				return sitemapMedia{}, err
			}
			return sitemapMedia{}, nil
		case html.EndTagToken:
			tag, _ := z.TagName()
			if string(tag) == "template" && templateDepth > 0 {
				templateDepth--
			}
			if templateDepth == 0 && string(tag) == "head" {
				return sitemapMedia{}, nil
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tag, more := z.TagName()
			if string(tag) == "template" {
				templateDepth++
			}
			if templateDepth > 0 {
				continue
			}
			switch string(tag) {
			case "html", "head", "link", "title", "base", "script", "style", "noscript", "noframes", "basefont", "bgsound":
				continue
			case "meta":
				var name, content string
				var hasName, hasContent bool
				for more {
					key, value, next := z.TagAttr()
					more = next
					switch string(key) {
					case "name":
						if !hasName {
							name, hasName = strings.TrimSpace(string(value)), true
						}
					case "content":
						if !hasContent {
							content, hasContent = string(value), true
						}
					}
				}
				if strings.EqualFold(name, "robots") || strings.EqualFold(name, "googlebot") {
					if noIndex, _ := robotsDirectives(content); noIndex {
						return sitemapMedia{noindex: true}, nil
					}
				}
			default:
				return sitemapMedia{}, nil
			}
		}
	}
}

func sitemapHTMLFacts(withMedia bool, document io.Reader, pageURL string) (sitemapMedia, error) {
	var media sitemapMedia
	base, err := url.Parse(pageURL)
	if err != nil || !(validSitemapImageURL(base) || (base.Scheme == "" && base.Host == "" && strings.HasPrefix(base.Path, "/"))) {
		return media, fmt.Errorf("页面 URL 无效")
	}
	if !withMedia {
		// 基础地图只读取 head 中的索引指令，跳过正文媒体、结构化数据和 DOM 构建。
		return sitemapIndexing(document)
	}
	root, err := html.Parse(document)
	if err != nil {
		return media, err
	}
	var title, description string
	var nodes []*html.Node
	hasBase, noImages := false, false
	var walk func(*html.Node, bool)
	walk = func(node *html.Node, inHead bool) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "template", "style", "noscript":
				return
			case "script":
				if strings.EqualFold(sitemapHTMLAttr(node, "type"), "application/ld+json") {
					nodes = append(nodes, node)
				}
				return
			case "title":
				if inHead && title == "" {
					title = strings.TrimSpace(auditNodeText(node))
				}
			case "head":
				inHead = true
			case "body":
				inHead = false
			case "base":
				// 基址会复制到每个相对媒体地址，避免畸形长值被成倍放大。
				if href := sitemapHTMLAttr(node, "href"); inHead && !hasBase && href != "" && len(href) <= 8192 {
					if target, err := base.Parse(href); err == nil && validSitemapImageURL(target) {
						base, hasBase = target, true
					}
				}
			case "meta":
				name := strings.ToLower(sitemapHTMLAttr(node, "name"))
				if !inHead {
					return
				}
				if name == "description" && description == "" {
					description = sitemapHTMLAttr(node, "content")
				}
				switch strings.ToLower(sitemapHTMLAttr(node, "property")) {
				case "og:image", "og:image:url", "og:image:secure_url":
					nodes = append(nodes, node)
				}
				if name == "robots" || name == "googlebot" {
					indexOff, imagesOff := robotsDirectives(sitemapHTMLAttr(node, "content"))
					media.noindex = media.noindex || indexOff
					noImages = noImages || imagesOff
				}
			case "img", "video":
				nodes = append(nodes, node)
			case "source":
				if node.Parent != nil && node.Parent.Data == "picture" {
					nodes = append(nodes, node)
				}
			case "div":
				if sitemapHTMLAttr(node, "data-video-embed") != "" || sitemapHTMLAttr(node, "data-video-lightbox") != "" {
					nodes = append(nodes, node)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, inHead)
		}
	}
	walk(root, false)
	if !media.noindex && !noImages {
		media.collect(nodes, base, title, description)
	}
	return media, nil
}

func sitemapHTMLAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, key) {
			return strings.TrimSpace(attr.Val)
		}
	}
	return ""
}

func validSitemapImageURL(target *url.URL) bool {
	return target != nil && (target.Scheme == "http" || target.Scheme == "https") && target.Hostname() != "" && target.User == nil
}
