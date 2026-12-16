package seoservice

import (
	"bytes"
	"compress/gzip"
	"net/url"
	"testing"
	"time"
)

func TestEvaluateCrawlPageRules(t *testing.T) {
	t.Run("网络错误提前返回错误规则", func(t *testing.T) {
		parsed := &crawlParsedPage{}
		_, findings := evaluateCrawlPage(parsed, "https://example.com/a", nil, 0, 0, 0, "timeout")
		if len(findings) != 1 || findings[0].RuleID != "seoTimeout" || findings[0].Severity != "high" {
			t.Fatalf("timeout 规则输出异常: %+v", findings)
		}
	})

	t.Run("4xx 与缺失标题/desc/H1/lang/viewport/JS 空渲染", func(t *testing.T) {
		parsed := &crawlParsedPage{
			TitlePresent:   false,
			H1Count:        0,
			TextCharacters: 12,
			ScriptCount:    3,
		}
		canon, findings := evaluateCrawlPage(parsed, "https://example.com/miss", nil, 404, 2, 2500, "")
		if canon.Status != "missing" {
			t.Fatalf("预期 canonical missing，实际 %q", canon.Status)
		}
		got := map[string]bool{}
		for _, f := range findings {
			got[f.RuleID] = true
		}
		for _, want := range []string{"seoHttp4xx", "seoRedirect", "seoSlowPage", "seoNoTitle", "seoNoDesc", "seoNoH1", "seoNoLang", "seoNoViewport", "seoJsContent"} {
			if !got[want] {
				t.Errorf("缺少预期诊断规则 %q，实际=%+v", want, got)
			}
		}
	})

	t.Run("多 H1 与多 canonical 冲突判定", func(t *testing.T) {
		parsed := &crawlParsedPage{
			Title:        "Valid Page Title For SEO Check",
			TitlePresent: true,
			Description:  "Valid meta description that explains what this page offers cleanly.",
			H1Count:      2,
			Viewport:     true,
			HasLang:      true,
			Canonicals: []crawlCanonicalCandidate{
				{Source: "html-head", Raw: "/a"},
				{Source: "html-head", Raw: "https://example.com/b"},
			},
		}
		canon, findings := evaluateCrawlPage(parsed, "https://example.com/a", nil, 200, 0, 120, "")
		if canon.Status != "conflicting" {
			t.Fatalf("多条不同 canonical 应判为 conflicting，实际 %q", canon.Status)
		}
		foundMultiH1 := false
		for _, f := range findings {
			if f.RuleID == "seoMultiH1" {
				foundMultiH1 = true
			}
		}
		if !foundMultiH1 {
			t.Fatalf("多 H1 应触发 seoMultiH1，实际 %+v", findings)
		}
	})

	if !sameCrawlURL("https://example.com/a#sec", "https://example.com/a") {
		t.Fatal("sameCrawlURL 应忽略 fragment 差异")
	}
}

func TestSitemapDecodingAndParsing(t *testing.T) {
	xmlRaw := []byte(`<?xml version="1.0" encoding="UTF-8"?><urlset><url><loc>/blog/hello</loc><lastmod>2026-12-01</lastmod></url></urlset>`)
	plain, err := decodeSitemapBody(xmlRaw)
	if err != nil || !bytes.Equal(plain, xmlRaw) {
		t.Fatalf("普通 XML 解码异常: err=%v", err)
	}

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(xmlRaw)
	_ = zw.Close()

	unzipped, err := decodeSitemapBody(gz.Bytes())
	if err != nil || !bytes.Equal(unzipped, xmlRaw) {
		t.Fatalf("gzip XML 解码异常: err=%v", err)
	}
	if _, err := decodeSitemapBody([]byte{0x1f, 0x8b, 0x00, 0x01}); err == nil {
		t.Fatal("损坏的 gzip 流应报错")
	}

	doc, err := parseSitemapDocument(unzipped)
	if err != nil || len(doc.URLs) != 1 || doc.URLs[0].Loc != "/blog/hello" {
		t.Fatalf("urlset 解析异常: doc=%+v err=%v", doc, err)
	}
	if _, err := parseSitemapDocument([]byte(`<html/>`)); err == nil {
		t.Fatal("非 sitemap 根节点应报错")
	}

	if loc, ok := resolveSitemapLoc("https://example.com/sitemap.xml", doc.URLs[0].Loc); !ok || loc != "https://example.com/blog/hello" {
		t.Fatalf("相对 loc 解析失败: loc=%q ok=%v", loc, ok)
	}
	if ts := parseLastmod("2026-12-01T15:04:05Z"); ts == nil || !ts.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("lastmod 解析异常: %v", ts)
	}
	if parseLastmod("not-a-date") != nil {
		t.Fatal("非法 lastmod 应返回 nil")
	}
}

func TestRobotsTxtParseAndEvaluate(t *testing.T) {
	txt := `
User-agent: *
Disallow: /admin/
Disallow: /checkout
Allow: /checkout/help
Crawl-delay: 1.5

User-agent: Googlebot
Allow: /
Disallow: /private/
`
	rules := &robotsRules{groups: parseRobotsTxt(txt)}
	targetBlocked, _ := url.Parse("https://example.com/checkout?step=1")
	d1 := rules.evaluate("OtherBot/1.0", targetBlocked)
	if d1.allowed || d1.delay != 1500*time.Millisecond {
		t.Fatalf("* 通配规则评估异常: %+v", d1)
	}

	targetAllowed, _ := url.Parse("https://example.com/checkout/help")
	d2 := rules.evaluate("OtherBot/1.0", targetAllowed)
	if !d2.allowed {
		t.Fatalf("更长的 Allow 规则应胜出: %+v", d2)
	}

	targetGoogle, _ := url.Parse("https://example.com/admin/dashboard")
	if d3 := rules.evaluate("Googlebot/2.1", targetGoogle); !d3.allowed {
		t.Fatalf("Googlebot 专属组应允许 /admin/dashboard: %+v", d3)
	}
	targetGooglePrivate, _ := url.Parse("https://example.com/private/secret")
	if d4 := rules.evaluate("Googlebot/2.1", targetGooglePrivate); d4.allowed || d4.String() != "disallow:/private/" {
		t.Fatalf("Googlebot 专属组应拦截 /private/: %+v", d4)
	}
}
