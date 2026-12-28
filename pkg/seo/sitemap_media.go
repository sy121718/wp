package seo

import (
	"cmp"
	"net/url"
	"slices"
	"strings"
)

const videoNamespace = "http://www.google.com/schemas/sitemap-video/1.1"

// SitemapVideo 记录一个视频的封面、文本和可播放地址。
type SitemapVideo struct {
	Thumbnail   string `xml:"video:thumbnail_loc"`
	Title       string `xml:"video:title"`
	Description string `xml:"video:description"`
	ContentURL  string `xml:"video:content_loc,omitempty"`
	PlayerURL   string `xml:"video:player_loc,omitempty"`
}

// SitemapMediaURL 解析 HTML 媒体引用。无基址时仅接受绝对地址。
func SitemapMediaURL(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "//" || raw[0] == '#' || strings.ContainsAny(raw, "\\\r\n\t") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	u.Fragment = ""
	return u.String()
}

func normalizeSitemapVideos(page string, videos []SitemapVideo) []SitemapVideo {
	out := make([]SitemapVideo, 0, len(videos))
	for _, v := range videos {
		v.ContentURL = SitemapMediaURL(nil, v.ContentURL)
		v.PlayerURL = SitemapMediaURL(nil, v.PlayerURL)
		v.Thumbnail = SitemapMediaURL(nil, v.Thumbnail)
		v.Title = strings.TrimSpace(v.Title)
		v.Description = strings.TrimSpace(v.Description)
		if v.Thumbnail == page {
			continue
		}
		if v.ContentURL == page {
			v.ContentURL = ""
		}
		if v.PlayerURL == page {
			v.PlayerURL = ""
		}
		if v.ContentURL == "" && v.PlayerURL == "" || v.Title == "" || v.Description == "" || v.Thumbnail == "" {
			continue
		}
		if len(v.Description) > 2048 {
			desc := []rune(v.Description)
			v.Description = string(desc[:min(len(desc), 2048)])
		}
		out = append(out, v)
	}
	// 先保留同时提供文件和播放器的记录，同一媒体按两种地址分别判重。
	slices.SortFunc(out, func(a, b SitemapVideo) int {
		return cmp.Or(
			cmp.Compare(b.ContentURL, a.ContentURL),
			cmp.Compare(b.PlayerURL, a.PlayerURL),
			cmp.Compare(a.Thumbnail, b.Thumbnail),
			cmp.Compare(a.Title, b.Title),
			cmp.Compare(a.Description, b.Description),
		)
	})
	seen := make(map[string]bool, len(out))
	return slices.DeleteFunc(out, func(v SitemapVideo) bool {
		if seen[v.ContentURL] || seen[v.PlayerURL] {
			return true
		}
		if v.ContentURL != "" {
			seen[v.ContentURL] = true
		}
		if v.PlayerURL != "" {
			seen[v.PlayerURL] = true
		}
		return false
	})
}
