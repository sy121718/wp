package seoservice

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func staticFetcher(pages map[string]*fetchedPage, calls *[]string) crawlFetcher {
	return func(_ context.Context, target string, _ int64) (*fetchedPage, error) {
		if calls != nil {
			*calls = append(*calls, target)
		}
		if page, ok := pages[target]; ok {
			return page, nil
		}
		if strings.HasSuffix(target, "/robots.txt") {
			return &fetchedPage{
				RequestedURL: target, FinalURL: target, Status: http.StatusNotFound,
				Header: http.Header{}, Body: []byte(""), Duration: time.Millisecond,
			}, nil
		}
		return &fetchedPage{
			RequestedURL: target, FinalURL: target, Status: http.StatusNotFound,
			Header:   http.Header{"Content-Type": {"text/html"}},
			Body:     []byte("<html><head><title>404</title></head><body></body></html>"),
			Duration: time.Millisecond,
		}, nil
	}
}

func findingIDs(findings []crawlRuleFinding) map[string]bool {
	out := make(map[string]bool, len(findings))
	for _, finding := range findings {
		out[finding.RuleID] = true
	}
	return out
}

// TestCrawlRedirectFixture 钉住重定向链进入规则证据，而不是只保留最终状态码。
func TestCrawlRedirectFixture(t *testing.T) {
	start := "https://example.com/old"
	html := `<html lang="en"><head><title>Example page</title><meta name="description" content="desc"><meta name="viewport" content="width=device-width"><link rel="canonical" href="https://example.com/new"></head><body><h1>Hello</h1></body></html>`
	page := &fetchedPage{
		RequestedURL: start, FinalURL: "https://example.com/new", Status: 200,
		Header: http.Header{"Content-Type": {"text/html"}}, Body: []byte(html),
		Redirects: []redirectHop{{From: start, Status: 301, Location: "https://example.com/new"}},
		Duration:  time.Millisecond,
	}
	out := runCrawlEngine(context.Background(), staticFetcher(map[string]*fetchedPage{start: page}, nil),
		start, 5, 0, 0, "GoWP-Crawl/0.1", time.Now)
	if out.Status != "completed" {
		t.Fatalf("状态 = %q，want completed", out.Status)
	}
	if len(out.Pages) != 1 || out.Pages[0].FinalURL != "https://example.com/new" {
		t.Fatalf("最终 URL 未保留: %+v", out.Pages)
	}
	if !findingIDs(out.Findings)["seoRedirect"] {
		t.Fatalf("重定向规则未命中: %+v", out.Findings)
	}
}

// TestCrawlRobotsDisallowFixture 钉住 robots 禁止时不会请求页面。
func TestCrawlRobotsDisallowFixture(t *testing.T) {
	start := "https://example.com/private"
	var calls []string
	fetcher := staticFetcher(map[string]*fetchedPage{
		"https://example.com/robots.txt": {
			RequestedURL: "https://example.com/robots.txt", FinalURL: "https://example.com/robots.txt",
			Status: 200, Header: http.Header{}, Body: []byte("User-agent: *\nDisallow: /private\n"),
		},
	}, &calls)
	out := runCrawlEngine(context.Background(), fetcher, start, 5, 0, 0, "GoWP-Crawl/0.1", time.Now)
	if len(out.Pages) != 1 || out.Pages[0].ErrorCode != "robots_disallowed" {
		t.Fatalf("robots 页面证据 = %+v", out.Pages)
	}
	if !findingIDs(out.Findings)["seoRobotsNo"] {
		t.Fatalf("robots 规则未命中: %+v", out.Findings)
	}
	for _, call := range calls {
		if call == start {
			t.Fatalf("robots 禁止后仍请求了页面: %v", calls)
		}
	}
}

// TestCrawlJSDependentFixture 钉住只靠脚本渲染的页面不会被当成内容完整。
func TestCrawlJSDependentFixture(t *testing.T) {
	start := "https://example.com/app"
	html := `<html><head><script>window.__DATA__ = {}</script></head><body><div id="app"></div></body></html>`
	page := &fetchedPage{
		RequestedURL: start, FinalURL: start, Status: 200,
		Header: http.Header{"Content-Type": {"text/html"}}, Body: []byte(html),
		Duration: time.Millisecond,
	}
	out := runCrawlEngine(context.Background(), staticFetcher(map[string]*fetchedPage{start: page}, nil),
		start, 5, 0, 0, "GoWP-Crawl/0.1", time.Now)
	if !findingIDs(out.Findings)["seoJsContent"] {
		t.Fatalf("JS 依赖规则未命中: %+v", out.Findings)
	}
	if !findingIDs(out.Findings)["seoNoTitle"] {
		t.Fatalf("缺标题规则未命中: %+v", out.Findings)
	}
}

// TestCrawlErrorPageFixture 钉住错误页保留真实状态码，不伪装成正常页面。
func TestCrawlErrorPageFixture(t *testing.T) {
	start := "https://example.com/missing"
	page := &fetchedPage{
		RequestedURL: start, FinalURL: start, Status: 404,
		Header:   http.Header{"Content-Type": {"text/html"}},
		Body:     []byte(`<html><head><title>Not found</title></head><body></body></html>`),
		Duration: time.Millisecond,
	}
	out := runCrawlEngine(context.Background(), staticFetcher(map[string]*fetchedPage{start: page}, nil),
		start, 5, 0, 0, "GoWP-Crawl/0.1", time.Now)
	if len(out.Pages) != 1 || out.Pages[0].StatusCode != 404 {
		t.Fatalf("错误页状态丢失: %+v", out.Pages)
	}
	if !findingIDs(out.Findings)["seoHttp4xx"] {
		t.Fatalf("4xx 规则未命中: %+v", out.Findings)
	}
}

// TestIndexConservation 钉住 indexed + not_indexed 与原因分布的守恒关系。
func TestIndexConservation(t *testing.T) {
	reasons := []indexReasonInput{
		{Reason: "duplicate", Count: 2},
		{Reason: "not-crawled", Count: 3},
	}
	if sum, err := validateIndexCounts(10, 5, reasons); err != nil || sum != 5 {
		t.Fatalf("守恒校验应通过: sum=%d err=%v", sum, err)
	}
	if _, err := validateIndexCounts(10, 5, []indexReasonInput{{Reason: "x", Count: 4}}); err == nil {
		t.Fatal("原因分布与未收录数不一致时必须拒绝")
	}
	if _, err := validateIndexCounts(10, 0, nil); err != nil {
		t.Fatalf("零未收录应允许空原因: %v", err)
	}
}

// TestSitemapIndexRoot 钉住 sitemapindex 与 urlset 两种根元素都能解析。
func TestSitemapIndexRoot(t *testing.T) {
	index, err := parseSitemapDocument([]byte(`<?xml version="1.0"?><sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><sitemap><loc>https://example.com/a.xml</loc></sitemap></sitemapindex>`))
	if err != nil || len(index.Sitemaps) != 1 {
		t.Fatalf("sitemapindex 解析失败: %+v %v", index, err)
	}
	urlset, err := parseSitemapDocument([]byte(`<?xml version="1.0"?><urlset><url><loc>https://example.com/</loc></url></urlset>`))
	if err != nil || len(urlset.URLs) != 1 {
		t.Fatalf("urlset 解析失败: %+v %v", urlset, err)
	}
}
