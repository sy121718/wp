package seoservice

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	seoenums "go_wp/internal/module/seo/enums"
	json "go_wp/pkg/jsonx"
)

func TestWave4C_GA4DailyParsesCompactDate(t *testing.T) {
	var resp ga4APIResponse
	raw := `{"rows":[
		{"dimensionValues":[{"value":"20261120"}],"metricValues":[{"value":"10"},{"value":"8"},{"value":"20"}]},
		{"dimensionValues":[{"value":"2026-11-21"}],"metricValues":[{"value":"15"},{"value":"12"},{"value":"30"}]}
	]}`
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatal(err)
	}
	metrics, rows := ga4Daily(resp, "123")
	if len(rows) != 2 {
		t.Fatalf("应解析 2 行（YYYYMMDD 与 YYYY-MM-DD），实际 %d", len(rows))
	}
	if len(metrics) != 6 {
		t.Fatalf("应生成 6 条日指标，实际 %d", len(metrics))
	}
	if metrics[0].Day.Format("2006-01-02") != "2026-11-20" {
		t.Fatalf("YYYYMMDD 解析结果错误: %s", metrics[0].Day)
	}
}

func TestWave4C_SyncSitemapRejectsMissingSiteBeforeFetch(t *testing.T) {
	var calls atomic.Int32
	svc := &Service{
		httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		})},
		targetGuard: func(context.Context, string) error { return nil },
	}
	err := svc.SyncSitemap(context.Background(), "11111111-1111-4111-8111-111111111111", "https://example.com/sitemap.xml")
	if !errors.Is(err, seoenums.Err(seoenums.ErrCrawlInvalid)) {
		t.Fatalf("缺 siteID 应返回 ErrCrawlInvalid，实际 %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("缺 siteID 时不应发起任何外网抓取，实际 %d 次", calls.Load())
	}
}

func TestWave4C_DataForSEORejectsInvalidJSONAndMissingStatusCode(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"非 JSON", "<html>ok</html>"},
		{"缺少 status_code", `{"tasks":[]}`},
		{"业务错误码", `{"status_code":40100}`},
		{"非 200xx", `{"status_code":10000}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := connTestService(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{}}, nil
			})}, "https://dfs.example", "", "")
			res, err := svc.TestDataForSEO(context.Background(), "u", "p")
			if err == nil || res.OK {
				t.Fatalf("%s 应判为连接失败，实际 res=%+v err=%v", tc.name, res, err)
			}
		})
	}
}

func TestWave4C_RobotsEmptyDisallowEndsGroup(t *testing.T) {
	txt := `
User-agent: BotA
Disallow:

User-agent: BotB
Disallow: /secret
`
	rules := &robotsRules{groups: parseRobotsTxt(txt)}
	target, _ := url.Parse("https://example.com/secret")
	if d := rules.evaluate("BotA/1.0", target); !d.allowed {
		t.Fatalf("BotA 的空 Disallow 应结束分组，不能与 BotB 合并拦截 /secret: %+v", d)
	}
	if d := rules.evaluate("BotB/1.0", target); d.allowed {
		t.Fatalf("BotB 应被禁止抓取 /secret: %+v", d)
	}
}

func TestWave4C_CrawlSkipsOverlongURLsAndCanonical(t *testing.T) {
	longPath := "/" + strings.Repeat("a", 2050)
	doc := `<html><head><link rel="canonical" href="https://example.com` + longPath + `"></head><body>
		<a href="https://example.com` + longPath + `">too long</a>
		<a href="https://example.com/ok">ok</a>
	</body></html>`
	parsed := parseCrawlHTML(doc, "https://example.com/", "GoWP-Crawl/0.1")
	if len(parsed.Links) != 1 || parsed.Links[0].Resolved != "https://example.com/ok" {
		t.Fatalf("超长链接应被跳过，仅保留合法链接: %+v", parsed.Links)
	}
	canon := resolveCanonicalEvidence(parsed, "https://example.com/")
	if canon.Status != "invalid" || canon.URL != "" {
		t.Fatalf("超长 canonical 应判为 invalid 且不写 URL: %+v", canon)
	}

	out := runCrawlEngine(context.Background(), staticFetcher(map[string]*fetchedPage{
		"https://example.com/": {
			RequestedURL: "https://example.com/",
			FinalURL:     "https://example.com" + longPath,
			Status:       200,
			Header:       http.Header{"Content-Type": {"text/html"}},
			Body:         []byte("<html><head><title>ok</title></head><body>hi</body></html>"),
			Duration:     time.Millisecond,
		},
	}, nil), "https://example.com/", 1, 0, 0, "GoWP-Crawl/0.1", time.Now)
	if len(out.Pages) != 1 || out.Pages[0].FinalURL != "" {
		t.Fatalf("超长 FinalURL 应清空避免触发 DB CHECK 回滚: %+v", out.Pages)
	}
}

func TestWave4C_ReportAuditPagePreservesFailedStatus(t *testing.T) {
	svc := &Service{
		crawlDelay:     0,
		crawlUserAgent: "GoWP-Crawl/0.1",
		now:            time.Now,
		targetGuard:    func(context.Context, string) error { return errors.New("blocked") },
		httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{},
				Body:       io.NopCloser(strings.NewReader("User-agent: *\nDisallow: /\n")),
			}, nil
		})},
	}
	// 用 allowed targetGuard 走 robots 禁止分支
	svc.targetGuard = func(context.Context, string) error { return nil }
	output, _ := svc.reportAuditPage(context.Background(), "https://example.com/blocked")
	if output.Status != "failed" {
		t.Fatalf("被 robots 拦截的单页体检不应标为 complete/partial，实际 %q", output.Status)
	}
}

func TestWave4C_CannibalisationZeroCandidatesPreservesPartial(t *testing.T) {
	source := reportTestSource(reportPairRow("solo", "https://example.com/only", 1, 100, 5))
	source.Collection.Status = "partial"
	output, _ := reportCannibalisation(source, 20, 100)
	if output.Status != "partial" {
		t.Fatalf("零候选时 cannibalisation 应继承源批次 partial 状态，实际 %q", output.Status)
	}
}

func TestWave4C_ValidJobAmountNumeric18_6(t *testing.T) {
	if !validJobAmount("999999999999.999999", false) {
		t.Fatal("12 位整数 + 6 位小数应通过")
	}
	if validJobAmount("1000000000000", false) {
		t.Fatal("13 位整数超出 numeric(18,6) 应被拒绝")
	}
	if validJobAmount("1.1234567", false) {
		t.Fatal("7 位小数超出 numeric(18,6) 应被拒绝")
	}
}
