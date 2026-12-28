package pubservice

import (
	"cmp"
	"math"
	"net/url"
	"strconv"
	"strings"

	"go_wp/pkg/jsonx"
	"go_wp/pkg/seo"

	"golang.org/x/net/html"
)

// 页头的 base 可能出现在媒体之前或之后。先读完索引指令，再按同一基址解析。
func (m *sitemapMedia) collect(nodes []*html.Node, base *url.URL, title, description string) {
	seen := make(map[string]bool)
	addImage := func(raw string) {
		if len(m.images) >= seo.SitemapImageLimit {
			return
		}
		if src := seo.SitemapMediaURL(base, raw); src != "" && !seen[src] {
			seen[src] = true
			m.images = append(m.images, src)
		}
	}
	var players []seo.SitemapVideo
	for _, n := range nodes {
		switch n.Data {
		case "meta":
			addImage(sitemapHTMLAttr(n, "content"))
		case "img", "source":
			if n.Data == "img" {
				addImage(sitemapHTMLAttr(n, "src"))
			}
			sitemapSrcset(sitemapHTMLAttr(n, "srcset"), addImage)
		case "script":
			m.addStructuredVideos(auditNodeText(n), base)
		case "video", "div":
			v := sitemapPlayer(n, base)
			addImage(v.Thumbnail)
			if v.ContentURL != "" || v.PlayerURL != "" {
				players = append(players, v)
			}
		}
	}

	// 结构化声明优先。只有单一播放器才能借用页面标题和摘要，多视频不互借元数据。
	declared := make(map[string]bool)
	for _, v := range m.videos {
		if v.ContentURL != "" {
			declared[v.ContentURL] = true
		}
		if v.PlayerURL != "" {
			declared[v.PlayerURL] = true
		}
	}
	for _, v := range players {
		if declared[v.ContentURL] || declared[v.PlayerURL] {
			continue
		}
		if len(players) == 1 && len(m.videos) == 0 {
			v.Title = cmp.Or(v.Title, title)
			v.Description = cmp.Or(v.Description, description)
		}
		if v.Title != "" && v.Description != "" && v.Thumbnail != "" {
			m.videos = append(m.videos, v)
		}
	}
}

// 一个 video 的多个 source 是备选码率，只取首个有效地址。构建器灯箱和
// 点击封面加载的播放器在静态产物中保留播放地址与图片，无需执行脚本。
func sitemapPlayer(n *html.Node, base *url.URL) seo.SitemapVideo {
	v := seo.SitemapVideo{
		Title:       cmp.Or(sitemapHTMLAttr(n, "title"), sitemapHTMLAttr(n, "aria-label")),
		Description: sitemapHTMLAttr(n, "aria-description"),
	}
	if n.Data == "video" {
		v.Thumbnail = seo.SitemapMediaURL(base, sitemapHTMLAttr(n, "poster"))
		v.ContentURL = seo.SitemapMediaURL(base, sitemapHTMLAttr(n, "src"))
		for child := n.FirstChild; child != nil && v.ContentURL == ""; child = child.NextSibling {
			if child.Type == html.ElementNode && child.Data == "source" {
				v.ContentURL = seo.SitemapMediaURL(base, sitemapHTMLAttr(child, "src"))
			}
		}
		return v
	}
	if sitemapHTMLAttr(n, "data-video-lightbox-kind") == "video" {
		v.ContentURL = seo.SitemapMediaURL(base, sitemapHTMLAttr(n, "data-video-lightbox"))
	} else {
		v.PlayerURL = seo.SitemapMediaURL(base, cmp.Or(sitemapHTMLAttr(n, "data-video-embed"), sitemapHTMLAttr(n, "data-video-lightbox")))
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == "img" {
			v.Thumbnail = seo.SitemapMediaURL(base, sitemapHTMLAttr(child, "src"))
			break
		}
	}
	return v
}

// 地址中的逗号可能属于查询参数或 data URL，不能直接以逗号切分整段。
func sitemapSrcset(raw string, add func(string)) {
	const spaces = " \t\n\f\r"
	for {
		raw = strings.TrimLeft(raw, spaces+",")
		if raw == "" {
			return
		}
		end := strings.IndexAny(raw, spaces)
		if end < 0 {
			add(strings.TrimRight(raw, ","))
			return
		}
		src := raw[:end]
		raw = raw[end:]
		if strings.HasSuffix(src, ",") {
			add(strings.TrimRight(src, ","))
			continue
		}
		desc, rest, _ := strings.Cut(raw, ",")
		raw = rest
		desc = strings.TrimSpace(desc)
		switch {
		case desc == "":
			add(src)
		case strings.HasSuffix(desc, "w"):
			if w, err := strconv.ParseUint(desc[:len(desc)-1], 10, 32); err == nil && w > 0 {
				add(src)
			}
		case strings.HasSuffix(desc, "x"):
			if x, err := strconv.ParseFloat(desc[:len(desc)-1], 64); err == nil && x > 0 && !math.IsInf(x, 0) {
				add(src)
			}
		}
	}
}

// 仅处理内联声明，不解析远端上下文或访问第三方媒体。
func (m *sitemapMedia) addStructuredVideos(script string, base *url.URL) {
	if !strings.Contains(script, "VideoObject") {
		return
	}
	var root any
	if err := jsonx.Unmarshal([]byte(script), &root); err != nil {
		return
	}
	var visit func(any, int)
	visit = func(node any, depth int) {
		if depth > 16 {
			return
		}
		switch obj := node.(type) {
		case []any:
			for _, item := range obj {
				visit(item, depth+1)
			}
		case map[string]any:
			for _, key := range []string{"@graph", "video", "mainEntity", "subjectOf"} {
				if child, ok := obj[key]; ok {
					visit(child, depth+1)
				}
			}
			for _, kind := range jsonLDStrings(obj["@type"]) {
				if kind != "VideoObject" && kind != "https://schema.org/VideoObject" && kind != "http://schema.org/VideoObject" {
					continue
				}
				title, _ := obj["name"].(string)
				desc, _ := obj["description"].(string)
				content, _ := obj["contentUrl"].(string)
				player, _ := obj["embedUrl"].(string)
				v := seo.SitemapVideo{
					Title: strings.TrimSpace(title), Description: strings.TrimSpace(desc),
					ContentURL: seo.SitemapMediaURL(base, content), PlayerURL: seo.SitemapMediaURL(base, player),
				}
				for _, raw := range jsonLDStrings(obj["thumbnailUrl"]) {
					if v.Thumbnail = seo.SitemapMediaURL(base, raw); v.Thumbnail != "" {
						break
					}
				}
				if v.Title != "" && v.Description != "" && v.Thumbnail != "" && (v.ContentURL != "" || v.PlayerURL != "") {
					m.videos = append(m.videos, v)
				}
				break
			}
		}
	}
	visit(root, 0)
}

func jsonLDStrings(raw any) []string {
	var out []string
	switch v := raw.(type) {
	case string:
		return []string{v}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}
