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

// sitemapEntriesFromActiveHTML 必须在当前发布根的写锁内调用，避免混读切换中的产物。
func sitemapEntriesFromActiveHTML(dir, baseURL string, entries []seo.SitemapEntry) ([]seo.SitemapEntry, error) {
	out := make([]seo.SitemapEntry, 0, len(entries))
	indexable := make(map[string]bool, len(entries))
	for _, entry := range entries {
		path, ok := strings.CutPrefix(entry.Loc, strings.TrimRight(baseURL, "/"))
		if !ok {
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
		file := filepath.Join(dir, filepath.FromSlash(rel), "index.html")
		f, err := os.Open(file)
		if err != nil {
			return nil, fmt.Errorf("读取已激活 Sitemap 产物 %s: %w", normalized, err)
		}
		raw, readErr := io.ReadAll(io.LimitReader(f, sitemapHTMLLimit+1))
		if err := errors.Join(readErr, f.Close()); err != nil {
			return nil, fmt.Errorf("读取已激活 Sitemap 产物 %s: %w", normalized, err)
		}
		if len(raw) > sitemapHTMLLimit {
			return nil, fmt.Errorf("已激活 Sitemap 产物 %s 超过 HTML 解析上限", normalized)
		}
		images, noindex, err := sitemapHTMLFacts(string(raw), entry.Loc)
		if err != nil {
			return nil, fmt.Errorf("解析已激活 Sitemap 产物 %s: %w", normalized, err)
		}
		if noindex {
			continue
		}
		entry.Images = images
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

func sitemapHTMLFacts(document, pageURL string) ([]string, bool, error) {
	root, err := html.Parse(strings.NewReader(document))
	if err != nil {
		return nil, false, err
	}
	base, err := url.Parse(pageURL)
	if err != nil || !(validSitemapImageURL(base) || (base.Scheme == "" && base.Host == "" && strings.HasPrefix(base.Path, "/"))) {
		return nil, false, fmt.Errorf("页面 URL 无效")
	}
	var sources []string
	noindex, hasBase := false, false
	var walk func(*html.Node, bool)
	walk = func(node *html.Node, inHead bool) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "template", "script", "style":
				return
			case "head":
				inHead = true
			case "body":
				inHead = false
			case "base":
				if inHead && !hasBase {
					if target, err := base.Parse(sitemapHTMLAttr(node, "href")); err == nil && validSitemapImageURL(target) {
						base, hasBase = target, true
					}
				}
			case "meta":
				name := strings.ToLower(sitemapHTMLAttr(node, "name"))
				if inHead && (name == "robots" || name == "googlebot") {
					for _, token := range strings.FieldsFunc(strings.ToLower(sitemapHTMLAttr(node, "content")), func(r rune) bool {
						return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
					}) {
						if token == "noindex" || token == "none" {
							noindex = true
						}
					}
				}
			case "img":
				if src := sitemapHTMLAttr(node, "src"); src != "" {
					sources = append(sources, src)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, inHead)
		}
	}
	walk(root, false)
	images := make([]string, 0, len(sources))
	for _, source := range sources {
		target, err := base.Parse(source)
		if err != nil || !validSitemapImageURL(target) {
			continue
		}
		target.Fragment = ""
		images = append(images, target.String())
	}
	return images, noindex, nil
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
	return target != nil && (target.Scheme == "http" || target.Scheme == "https") && target.Host != "" && target.User == nil
}
