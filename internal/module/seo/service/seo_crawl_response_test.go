package seoservice

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seomodel "go_wp/internal/module/seo/model"
	json "go_wp/pkg/jsonx"
)

func TestCrawlResponseEvidence(t *testing.T) {
	const start = "http://example.org/"
	var calls []string
	page := &fetchedPage{
		RequestedURL: start, FinalURL: "https://example.org/page", Status: 200,
		Header: http.Header{
			"Content-Type":    {"text/html"},
			"Cache-Control":   {"public, max-age=60, x-id=secret", "s-maxage=900, stale-while-revalidate=30"},
			"Cf-Cache-Status": {"HIT"},
			"X-Cache":         {"Miss from cloudfront"},
			"Set-Cookie":      {"session=secret"},
			"Server":          {"secret"},
		},
		Body: []byte("<html><body>Test</body></html>"), Duration: 123 * time.Millisecond,
	}
	out := runCrawlEngine(context.Background(), staticFetcher(map[string]*fetchedPage{start: page}, &calls),
		start, 1, 0, 0, "GoWP-Test", time.Now)
	if len(out.Pages) != 1 || len(calls) != 2 || calls[0] != start+"robots.txt" || calls[1] != start {
		t.Fatalf("采集应复用现有请求，实际 %v", calls)
	}
	raw := string(out.Pages[0].Evidence)
	for _, expected := range []string{"public, max-age=60, s-maxage=900, stale-while-revalidate=30", "HIT", "MISS"} {
		if !strings.Contains(raw, expected) {
			t.Errorf("缺少缓存证据 %s，实际 %s", expected, raw)
		}
	}
	if strings.Contains(raw, "secret") || strings.Contains(raw, "cloudfront") {
		t.Fatalf("不应存储任意响应头值 %s", raw)
	}
	rows, err := crawlResponses([]seomodel.CrawlPage{{
		FinalURL: out.Pages[0].FinalURL, StatusCode: out.Pages[0].StatusCode,
		ResponseMS: out.Pages[0].ResponseMS, Evidence: out.Pages[0].Evidence,
	}})
	if err != nil || len(rows) != 1 || !rows[0].HTTPS || rows[0].FinalURL != page.FinalURL ||
		rows[0].ResponseMS != 123 || rows[0].CFCacheStatus != "HIT" || rows[0].XCache != "MISS" {
		t.Fatalf("应读取重定向后的最终页面响应 %+v, %v", rows, err)
	}
	api, err := json.Marshal(seodto.CrawlPanelResp{Responses: rows})
	if err != nil || strings.Contains(string(api), "Responses") || strings.Contains(string(api), "example.org") {
		t.Fatalf("Open API 不应新增页面响应字段 %s, %v", api, err)
	}
}

func TestCrawlResponseHistoryAndPrivacy(t *testing.T) {
	const target = "http://user:secret@example.org/news?token=secret#secret"
	const clean = "http://example.org/news"
	if row := crawlRunRowOf(&seomodel.CrawlRun{StartURL: target}); row.StartURL != clean {
		t.Fatal("批次列表不得显示用户凭据、查询串和片段")
	}
	rows, err := crawlResponses([]seomodel.CrawlPage{
		{FinalURL: target, StatusCode: 404, Evidence: seomodel.RawJSON(`{"redirects":[]}`)},
		{FinalURL: target, StatusCode: 302, ErrorCode: "timeout"},
		{FinalURL: target, ErrorCode: "robots_disallowed"},
		{FinalURL: "file:///secret", StatusCode: 200},
		{FinalURL: target, StatusCode: 200, Evidence: seomodel.RawJSON(`{"cache":{"control":"private, max-age=secret, trace=secret","cf_status":"secret","x_cache":"MISS, HIT"}}`)},
	})
	if err != nil || len(rows) != 2 || rows[0] != (seodto.CrawlResponseRow{FinalURL: clean, StatusCode: 404}) ||
		rows[1] != (seodto.CrawlResponseRow{FinalURL: clean, StatusCode: 200, CacheControl: "private"}) {
		t.Fatalf("历史响应、错误抓取或敏感证据筛选错误 %+v, %v", rows, err)
	}
	if _, err := crawlResponses([]seomodel.CrawlPage{{FinalURL: target, StatusCode: 200, Evidence: seomodel.RawJSON(`{"cache":123}`)}}); err == nil {
		t.Fatal("缓存证据格式错误必须返回失败")
	}
	if cachePolicy(`debug="secret, public, max-age=60, test"`) != "" {
		t.Fatal("私有扩展不能伪造缓存策略")
	}
}

func TestCrawlCacheSummary(t *testing.T) {
	rows := []seodto.CrawlResponseRow{
		{StatusCode: 200, CFCacheStatus: "HIT", XCache: "MISS", ResponseMS: 10},
		{StatusCode: 200, XCache: "TCP_HIT", ResponseMS: 16},
		{StatusCode: 203, XCache: "MISS", ResponseMS: 300},
		{StatusCode: 200, CFCacheStatus: "BYPASS", XCache: "HIT"},
		{StatusCode: 200},
		{StatusCode: 200, CFCacheStatus: "EXPIRED"},
		{StatusCode: 403, CFCacheStatus: "HIT"},
		{StatusCode: 500, CFCacheStatus: "MISS"},
	}
	want := seodto.CrawlCacheSummary{Hits: 2, Misses: 1, Excluded: 3, Rate: "66.7", HitMS: 13, MissMS: 300}
	if got := crawlCacheSummary(rows); got != want {
		t.Fatalf("抓取缓存样本 %+v", got)
	}
	if got := crawlCacheSummary(rows[3:]); got.Rate != "" || got.Excluded != 3 {
		t.Fatalf("无明确证据时推断命中率 %+v", got)
	}
}
