package pubservice

import (
	"net/url"
	"slices"
	"testing"
)

func TestAuditClickDepthAndMutualIslands(t *testing.T) {
	origin, _ := url.Parse("https://shop.test")
	var pages []publishedPage
	for path, raw := range map[string]string{
		"/":         `<a href="/via">via</a><a rel=nofollow href="/a">hidden</a>`,
		"/via":      `<a href="/en/offer">longer</a>`,
		"/en":       `<a href="/old">shortest</a>`,
		"/en/offer": `<a href="/leaf">leaf</a>`,
		"/leaf":     `<a href="/en/offer">cycle</a>`,
		"/a":        `<a href="/b">B</a>`,
		"/b":        `<a href="/c">C</a><a href="/tail">tail</a>`,
		"/c":        `<a href="/a">A</a>`,
		"/tail":     "",
		"/orphan":   `<a href="/orphan">self</a>`,
		"/noindex":  `<meta name="robots" content="noindex"><a href="/a">skip</a>`,
	} {
		page, err := publishedPageFacts(path, origin.String(), []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, page)
	}
	read := func(homes map[string]bool, complete bool) map[string]InboundPage {
		rows, _ := publishedInbound(pages, map[string]string{"/old": "/en/offer", "/en/home": "/en"}, origin, homes, complete)
		out := map[string]InboundPage{}
		for _, r := range rows {
			out[r.Path] = r
		}
		return out
	}
	roots := map[string]bool{"/": true, "/en/home": true}
	results := read(roots, true)
	if len(results) != 10 || !results["/en"].Home || results["/en/offer"].Depth != 1 || !results["/leaf"].DepthKnown || results["/leaf"].Depth != 2 || results["/leaf"].Island {
		t.Fatalf("未按多语言首页取最短路径 %+v", results)
	}
	for _, path := range []string{"/a", "/b", "/c"} {
		row := results[path]
		if !row.Island || row.Orphan || !row.Unreachable || row.DepthKnown {
			t.Fatalf("互链环识别错误 %+v", row)
		}
	}
	if results["/tail"].Island || !results["/tail"].Unreachable || !results["/orphan"].Orphan || results["/orphan"].Island {
		t.Fatal("下游页面和无入链孤页不能算作互链孤岛")
	}
	for _, row := range read(roots, false) {
		if row.Unreachable || row.Island || row.Orphan || !row.Home && row.DepthKnown {
			t.Fatalf("未扫描完成就推断结论 %+v", row)
		}
	}
	for _, row := range read(nil, true) {
		if row.Unreachable || row.Island || row.DepthKnown {
			t.Fatalf("无可用首页时不能推断点击距离 %+v", row)
		}
	}
}

func TestAuditAnchorResolution(t *testing.T) {
	origin, _ := url.Parse("https://shop.test")
	var pages []publishedPage
	for path, raw := range map[string]string{
		"/": `<a name="old"></a><p id="local"></p>
		<a href="#old"></a><a href="#local"></a><a href="#TOP"></a><a href="#"></a><a href="#:~:text=abc"></a>
		<a href="#gone"></a><a href="#gone"></a><a href="/legacy#%E7%AB%A0%E8%8A%82"></a>
		<a href="/legacy?private=1#lost"></a><a href="/replace#lost"></a><a href="/clear#lost"></a>
		<a href="/target#case"></a><a href="/target#a+b"></a><a href="/target#n%2520x"></a>
		<a href="/remote#none"></a><a href="/loop#none"></a><a href="/omitted#none"></a>
		<a href="/interactive#computed"></a><a href="//else.test/target#missing"></a>
		<template><a href="#unmounted"></a></template><noscript><a href="#inert"></a></noscript>`,
		"/target":      `<a name="章节"></a><div id="Case"></div><span id="a+b"></span><p id="n%20x"></p>`,
		"/interactive": `<div data-site-view="feed"><a href="/target#dynamic"></a></div>`,
		"/base":        `<base href="/target"><a href="#Case"></a>`,
	} {
		page, err := publishedPageFacts(path, origin.String(), []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, page)
	}
	redirects := map[string]string{"/legacy": "/target", "/replace": "/target#Case", "/clear": "/target#", "/remote": "https://else.test/", "/loop": "/loop"}
	_, issues := publishedInbound(pages, redirects, origin, map[string]bool{"/": true}, false)
	var missing []string
	for _, issue := range issues {
		if issue.Item != AuditAnchorMissing || issue.Path != "/" {
			t.Fatalf("锚点问题来源错误 %+v", issue)
		}
		missing = append(missing, issue.Params.Href)
	}
	if !slices.Equal(missing, []string{"/#gone", "/target#lost", "/target#case"}) {
		t.Fatalf("误报或漏报 %v", missing)
	}
}
