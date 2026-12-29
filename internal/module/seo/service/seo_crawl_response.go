package seoservice

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	seodto "go_wp/internal/module/seo/dto"
	seomodel "go_wp/internal/module/seo/model"
	json "go_wp/pkg/jsonx"
)

type crawlCache struct {
	Control  string `json:"control,omitempty"`
	CFStatus string `json:"cf_status,omitempty"`
	XCache   string `json:"x_cache,omitempty"`
}

// 只取最终响应的标准指令和明确状态，省略私有扩展、节点名和无法确定顺序的多级缓存。
func crawlCacheHeaders(header http.Header) crawlCache {
	return crawlCache{
		Control:  cachePolicy(strings.Join(header.Values("Cache-Control"), ", ")),
		CFStatus: cacheSignal(strings.Join(header.Values("CF-Cache-Status"), ",")),
		XCache:   cacheSignal(strings.Join(header.Values("X-Cache"), ",")),
	}
}

func cachePolicy(raw string) string {
	// 带引号的扩展值也可含逗号，无法按逗号安全分隔时不展示。
	if len(raw) > 1024 || strings.ContainsRune(raw, '"') {
		return ""
	}
	var directives []string
	for part := range strings.SplitSeq(strings.ToLower(raw), ",") {
		item := strings.TrimSpace(part)
		switch item {
		case "public", "private", "no-cache", "no-store", "no-transform", "must-revalidate", "proxy-revalidate", "immutable", "must-understand":
			directives = append(directives, item)
		default:
			key, value, _ := strings.Cut(item, "=")
			switch key {
			case "max-age", "s-maxage", "stale-if-error", "stale-while-revalidate":
				if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
					directives = append(directives, key+"="+strconv.FormatUint(seconds, 10))
				}
			}
		}
	}
	return strings.Join(directives, ", ")
}

func cacheSignal(raw string) string {
	if len(raw) > 256 || strings.ContainsRune(raw, ',') {
		return ""
	}
	status, _, _ := strings.Cut(strings.ToUpper(strings.TrimSpace(raw)), " ")
	switch status {
	case "HIT", "MISS", "BYPASS", "DYNAMIC", "STALE", "EXPIRED", "REVALIDATED", "UPDATING", "TCP_HIT", "TCP_MISS":
		return status
	}
	return ""
}

func crawlEvidenceURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	return u.String()
}

func crawlResponses(pages []seomodel.CrawlPage) ([]seodto.CrawlResponseRow, error) {
	var responses []seodto.CrawlResponseRow
	for _, page := range pages {
		// 抓取中途失败时状态码可能来自上一跳，不能与最终 URL 配对。
		if page.ErrorCode != "" || page.StatusCode < 100 || page.StatusCode > 599 {
			continue
		}
		finalURL := crawlEvidenceURL(page.FinalURL)
		if finalURL == "" {
			continue
		}
		var evidence struct {
			Cache crawlCache `json:"cache"`
		}
		if err := json.Unmarshal(page.Evidence, &evidence); err != nil {
			return nil, fmt.Errorf("读取抓取页面响应证据失败: %w", err)
		}
		responses = append(responses, seodto.CrawlResponseRow{
			FinalURL: finalURL, HTTPS: strings.HasPrefix(finalURL, "https://"),
			StatusCode: page.StatusCode, ResponseMS: page.ResponseMS,
			CacheControl:  cachePolicy(evidence.Cache.Control),
			CFCacheStatus: cacheSignal(evidence.Cache.CFStatus),
			XCache:        cacheSignal(evidence.Cache.XCache),
		})
	}
	return responses, nil
}
