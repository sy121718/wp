package pubservice

import (
	"strings"
	"testing"

	"go_wp/pkg/seo"
)

func renderSitemapMedia(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	const host = "https://site.example"
	writeActiveArtifact(t, dir, "/news/demo", body)
	entries, err := sitemapEntriesFromActiveHTML(true, dir, host, []seo.SitemapEntry{seo.EntryForPath(host, "/news/demo")})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := seo.BuildSitemap(entries)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSitemapPublishedMedia(t *testing.T) {
	raw := renderSitemapMedia(t, `<head><base href="/assets/"><title>新品 &amp; 展示</title>
	<meta name="description" content="展示 &lt;外壳&gt;">
	<meta property="og:image" content="/share.jpg"></head>
	<body><picture><source srcset="phone.jpg 400w, high.jpg?c=1,2 900w">
	<img src="main.jpg" srcset="main.jpg 1x, big.jpg 2x, data:image/png;base64,XXX 3x, bad.jpg invalid"></picture>
	<video controls poster="cover.jpg"><source src="demo.mp4?a=1&amp;b=2"><source src="demo.webm"></video>
	<template><video poster="ghost.jpg" src="ghost.mp4"></video></template></body>`)
	for _, want := range []string{"https://site.example/share.jpg", "https://site.example/assets/phone.jpg", "high.jpg?c=1,2", "big.jpg", "<video:thumbnail_loc>https://site.example/assets/cover.jpg", "<video:title>新品 &amp; 展示", "<video:description>展示 &lt;外壳&gt;", "<video:content_loc>https://site.example/assets/demo.mp4?a=1&amp;b=2"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("缺少 %q，实际 %s", want, raw)
		}
	}
	if strings.Count(raw, "main.jpg") != 1 || strings.Count(raw, "<video:video>") != 1 {
		t.Fatalf("同一图片或不同码率的同一视频被重复登记 %s", raw)
	}
	for _, bad := range []string{"XXX", "bad.jpg", "ghost", "demo.webm"} {
		if strings.Contains(raw, bad) {
			t.Fatalf("不应出现 %q，实际 %s", bad, raw)
		}
	}
}

func TestSitemapVideosUseStructuredMetadataAndFacade(t *testing.T) {
	raw := renderSitemapMedia(t, `<head><title>页面标题</title><meta name="description" content="页面介绍">
	<script type="application/ld+json">{"@graph":[{"@type":"Product","subjectOf":[
	{"@type":["MediaObject","VideoObject"],"name":"实拍标题","description":"实拍内容","thumbnailUrl":["data:,A","/good.png"],"contentUrl":"/item.mp4","embedUrl":"//player.example/clip"},
	{"@type":"VideoObject","name":"遗漏摘要","thumbnailUrl":"/incomplete.jpg","contentUrl":"/incomplete.mp4"}]}]}</script>
	<script type="application/ld+json">{"@type":"VideoObject",}</script></head>
	<body><video src="/item.mp4#t=2" poster="/item.jpg"></video><video src="/other.mp4" poster="/other.jpg"></video></body>`)
	if strings.Count(raw, "<video:video>") != 1 || !strings.Contains(raw, "<video:title>实拍标题</video:title>") || !strings.Contains(raw, "<video:thumbnail_loc>https://site.example/good.png") || !strings.Contains(raw, "https://player.example/clip") || strings.Contains(raw, "other.mp4") || strings.Contains(raw, "incomplete") {
		t.Fatalf("重复视频、缺失字段或错误回退 %s", raw)
	}
	for _, tc := range []struct{ attrs, tag string }{
		{`data-video-embed="https://player.example/clip"`, "player_loc"},
		{`data-video-lightbox-kind="embed" data-video-lightbox="https://player.example/clip"`, "player_loc"},
		{`data-video-lightbox-kind="video" data-video-lightbox="https://player.example/clip"`, "content_loc"},
	} {
		raw = renderSitemapMedia(t, `<head><title>操作演示</title><meta name="description" content="设置步骤"></head><body><div class="sky-video-facade" `+tc.attrs+`><img src="/cover.jpg"></div></body>`)
		if !strings.Contains(raw, "<video:"+tc.tag+">https://player.example/clip") || strings.Count(raw, "<image:image>") != 1 {
			t.Fatalf("封面或媒体地址丢失 %s", raw)
		}
	}
}

func TestSitemapMediaRefusesUnsafeOrIncompleteSources(t *testing.T) {
	for _, body := range []string{
		`<video title="缺少描述" poster="/poster.jpg" src="/skip.mp4"></video>`,
		`<video title="无海报" aria-description="说明" src="/skip.mp4"></video>`,
		`<video title="含凭据" aria-description="说明" src="//u:p@site.example/skip.mp4" poster="/poster.jpg"></video>`,
		`<video title="无效" aria-description="说明" src="javascript:alert(1)" poster="/poster.jpg"></video>`,
		`<img src="#skip"><picture><source srcset="//u:p@host/skip.jpg 1x, blob:bad 2x, data:,skip 3x"></picture>`,
		`<video title="自指" aria-description="说明" src="/news/demo#t=1" poster="/poster.jpg"></video>`,
	} {
		raw := renderSitemapMedia(t, body)
		if strings.Contains(raw, "xmlns:video") || strings.Contains(raw, "skip") || strings.Contains(raw, "<image:loc>https://site.example/news/demo") {
			t.Fatalf("误收录 %s", raw)
		}
	}
	raw := renderSitemapMedia(t, `<meta name="robots" content="noimageindex,follow"><img src="/a.jpg"><video src="/b.mp4" poster="/a.jpg" title="演示" aria-description="设置"></video>`)
	if !strings.Contains(raw, "<loc>https://site.example/news/demo</loc>") || strings.Contains(raw, "xmlns:video") || strings.Contains(raw, "xmlns:image") {
		t.Fatalf("禁止图片索引时保留页面，不登记图片及视频封面 %s", raw)
	}
}
