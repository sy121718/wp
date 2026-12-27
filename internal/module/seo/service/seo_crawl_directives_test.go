package seoservice

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestCrawlRobotsDirectives(t *testing.T) {
	for _, tc := range []struct {
		name          string
		meta          string
		head          []string
		index, follow bool
	}{
		{"none", `<meta name="ROBOTS" content="NONE">`, nil, true, true},
		{"空白分隔", "<meta name=\"robots\" content=\"noindex\r\nnofollow\">", nil, true, true},
		{"限制优先", `<meta name="robots" content="noindex"><meta name="robots" content="index,follow">`, nil, true, false},
		{"当前机器人", `<meta name="gowp-crawl" content="NoFollow">`, nil, false, true},
		{"其他机器人", `<meta name="googlebot" content="none">`, []string{"bingbot: noindex, nofollow"}, false, false},
		{"当前机器人响应头", ``, []string{"GoWP-Crawl: none"}, true, true},
		{"作用域延续", ``, []string{"googlebot: noindex, nofollow", "nofollow"}, false, true},
		{"切换机器人", ``, []string{"googlebot: noindex, GoWP-Crawl: nofollow"}, false, true},
		{"带值指令", ``, []string{"max-snippet: 0, noindex", "max-image-preview: large, nofollow"}, true, true},
		{"带日期逗号指令", ``, []string{"unavailable_after: Wed, 03 Dec 2025 13:09:53 GMT, noindex"}, true, false},
		{"其他机器人带值指令", ``, []string{"googlebot: noindex, max-snippet: 0, nofollow"}, false, false},
		{"无关meta", `<meta name="description" content="noindex,nofollow">`, nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed := parseCrawlHTML(`<html><head>`+tc.meta+`</head><body></body></html>`, "https://example.com/", "GoWP-Crawl/0.1")
			values := append(parsed.MetaRobots, crawlHeaderRobots(tc.head, "GoWP-Crawl/0.1")...)
			index, follow := splitCrawlDirectives(values)
			if index != tc.index || follow != tc.follow {
				t.Fatalf("noindex/nofollow = %v/%v，期望 %v/%v", index, follow, tc.index, tc.follow)
			}
		})
	}
}

func TestCrawlNoFollowSchedulingKeepsLinkEvidence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		meta   string
		head   []string
		rel    string
		follow bool
	}{
		{"普通链接", "", nil, "", true},
		{"noindex仍跟链", `<meta name="robots" content="noindex">`, nil, "", true},
		{"页面nofollow", `<meta name="robots" content="nofollow">`, nil, "", false},
		{"页面none", `<meta name="robots" content="none">`, nil, "", false},
		{"响应头nofollow", "", []string{"GoWP-Crawl: nofollow"}, "", false},
		{"其他机器人不限当前抓取", `<meta name="googlebot" content="nofollow">`, []string{"googlebot: none"}, "", true},
		{"链接nofollow", "", nil, "external NoFollow ugc", false},
		{"属性不是子串匹配", "", nil, "not-nofollow", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start, next := "https://example.com/", "https://example.com/next"
			header := http.Header{"Content-Type": {"text/html"}}
			for _, value := range tc.head {
				header.Add("X-Robots-Tag", value)
			}
			var calls []string
			pages := map[string]*fetchedPage{
				start: {RequestedURL: start, FinalURL: start, Status: 200, Header: header,
					Body: []byte(`<html><head><title>Start</title>` + tc.meta + `</head><body><a href="/next" rel="` + tc.rel + `">Next</a></body></html>`)},
				next: {RequestedURL: next, FinalURL: next, Status: 200,
					Header: http.Header{"Content-Type": {"text/html"}}, Body: []byte(`<html><head><title>Next</title></head></html>`)},
			}
			out := runCrawlEngine(context.Background(), staticFetcher(pages, &calls), start, 5, 1, 0, "GoWP-Crawl/0.1", time.Now)
			if got := slices.Contains(calls, next); got != tc.follow {
				t.Fatalf("后续请求=%v，期望 %v；实际请求 %v", got, tc.follow, calls)
			}
			if len(out.Links) != 1 || out.Links[0].ToURL != next || out.Links[0].Anchor != "Next" {
				t.Fatalf("跟链策略不能丢失链接审计证据：%+v", out.Links)
			}
		})
	}
}
