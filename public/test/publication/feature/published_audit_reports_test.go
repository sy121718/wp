package feature

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/publish"
	"golang.org/x/net/html"
)

func writePublishedAuditHTML(t *testing.T, chain *seoAuditChain, siteID, path, raw string) string {
	t.Helper()
	rel := strings.TrimPrefix(path, "/")
	if rel == "" {
		rel = "index"
	}
	file := filepath.Join(chain.ArtifactRoot, "public", "active", "spaces", siteID, rel, "index.html")
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	return file
}

func publishedAuditRows(t *testing.T, body, attribute string) map[string]string {
	t.Helper()
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	var text func(*html.Node) string
	text = func(n *html.Node) string {
		if n.Type == html.TextNode {
			return n.Data
		}
		var b strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.WriteString(text(c))
		}
		return b.String()
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for _, a := range n.Attr {
			if a.Key == attribute {
				rows[a.Val] = text(n)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return rows
}

func TestPublishedAuditReportsRenderScopedGraphAndPerformance(t *testing.T) {
	chain := newSEOAuditChain(t)
	paths := []string{"/", "/en", "/target", "/isolated", "/isle-a", "/isle-b", "/hidden", "/guarded", "/reserved", "/disabled"}
	if err := seedSeoAuditRoutes(t, chain.DB, seoAuditProjectA, seoAuditSiteA, paths...); err != nil {
		t.Fatal(err)
	}
	if err := seedSeoAuditRoutes(t, chain.DB, seoAuditProjectA, seoAuditSiteC, "/isolated", "/from-c"); err != nil {
		t.Fatal(err)
	}
	if err := chain.DB.Exec(`UPDATE projects SET settings=jsonb_set(settings,'{langURLMode}','"all_prefix"'::jsonb) WHERE id=?`, seoAuditProjectA).Error; err != nil {
		t.Fatal(err)
	}
	if err := chain.DB.Exec(`UPDATE sites SET enabled_langs=ARRAY['zh-CN','en-US'] WHERE id=?`, seoAuditSiteA).Error; err != nil {
		t.Fatal(err)
	}
	if err := chain.DB.Exec(`UPDATE page_routes SET route_kind='reserved' WHERE site_id=? AND path='/reserved'`, seoAuditSiteA).Error; err != nil {
		t.Fatal(err)
	}
	if err := chain.DB.Exec(`UPDATE page_routes SET enabled=false WHERE site_id=? AND path='/disabled'`, seoAuditSiteA).Error; err != nil {
		t.Fatal(err)
	}
	if err := chain.DB.Exec(`INSERT INTO page_routes(project_id,site_id,path,route_kind,redirect_target,update_time) VALUES(?,?,'/legacy','redirect','/target',now())`, seoAuditProjectA, seoAuditSiteA).Error; err != nil {
		t.Fatal(err)
	}
	main := `import "./child.js"; export const a=1;`
	child := `export const b=2;`
	assetRoot := filepath.Join(publish.SharedAssetRoot(), "_assets", "js")
	if err := os.MkdirAll(assetRoot, 0755); err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string]string{"published.js": main, "child.js": child} {
		if err := os.WriteFile(filepath.Join(assetRoot, name), []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
	}
	base := `<html><head><title>Page</title><meta name="description" content="desc"><link rel="canonical" href="/target"></head><body>`
	writePublishedAuditHTML(t, chain, seoAuditSiteA, seoAuditAPathAbout, base+`<a href="/target">target</a></body></html>`)
	writePublishedAuditHTML(t, chain, seoAuditSiteA, "/", base+`<a href="/legacy#missing">legacy</a><a href="#no-such-anchor">jump</a><a href="/guarded#hidden">private</a><a href="/isolated" rel="nofollow">skip</a><script defer src="/_assets/js/published.js"></script><img src="https://cdn.example/x.png" alt="x"></body></html>`)
	writePublishedAuditHTML(t, chain, seoAuditSiteA, "/en", base+`<a href="`+seoAuditAPathAbout+`">Info</a></body></html>`)
	writePublishedAuditHTML(t, chain, seoAuditSiteA, "/isle-a", base+`<a href="/isle-b">Next</a></body></html>`)
	writePublishedAuditHTML(t, chain, seoAuditSiteA, "/isle-b", base+`<a href="/isle-a">Back</a></body></html>`)
	for _, path := range []string{"/target", "/isolated"} {
		writePublishedAuditHTML(t, chain, seoAuditSiteA, path, base+`</body></html>`)
	}
	writePublishedAuditHTML(t, chain, seoAuditSiteA, "/hidden", strings.Replace(base, `</head>`, `<meta name="robots" content="noindex"></head>`, 1)+`<a href="/isolated">not public</a></body></html>`)
	guarded := writePublishedAuditHTML(t, chain, seoAuditSiteA, "/guarded", base+`<a href="/isolated">members only</a></body></html>`)
	if err := os.WriteFile(filepath.Join(filepath.Dir(guarded), publish.GuardMetaFileName), []byte(`{"type":"members"}`), 0644); err != nil {
		t.Fatal(err)
	}
	run := func(limit string) seoAuditRawResponse {
		return doSeoAudit(t, chain.Engine, seoAuditRequest{ContentType: "application/x-www-form-urlencoded", Body: "project=" + seoAuditProjectA + "&siteId=" + seoAuditSiteA + limit, Cookie: chain.Super.Cookie, CSRF: chain.Super.CSRFToken})
	}
	res := run("")
	assertSeoAuditHTML(t, "公开报告", res, http.StatusOK)
	if !strings.Contains(res.Body, "data-published-audit") || !strings.Contains(res.Body, "data-audit-performance") {
		t.Fatalf("没有接入真实渲染：%s", res.Body)
	}
	rows := publishedAuditRows(t, res.Body, "data-audit-path")
	if strings.Contains(rows["/"], "孤立页") || strings.Contains(rows["/en"], "孤立页") || !strings.Contains(rows["/en"], "首页") {
		t.Fatalf("多语言首页误报：%v", rows)
	}
	if !strings.Contains(rows["/isolated"], "孤立页") || !strings.Contains(rows["/target"], "已有入链") {
		t.Fatalf("入链事实错误：%v", rows)
	}
	for _, path := range []string{"/hidden", "/guarded", "/legacy", "/reserved", "/disabled", "/from-c"} {
		if _, ok := rows[path]; ok {
			t.Fatalf("范围串入：%s %v", path, rows)
		}
	}
	if !strings.Contains(rows[seoAuditAPathAbout], "1 次") || !strings.Contains(rows["/target"], "1 次") || !strings.Contains(rows["/isle-a"], "互链孤岛") || !strings.Contains(rows["/isle-b"], "首页不可达") || strings.Contains(rows["/isolated"], "互链孤岛") {
		t.Fatalf("点击深度或互链孤岛不正确 %v", rows)
	}
	if strings.Count(res.Body, "目标页面缺少对应锚点") != 2 || !strings.Contains(res.Body, "/target#missing") || !strings.Contains(res.Body, "/#no-such-anchor") || strings.Contains(res.Body, "/guarded#hidden") {
		t.Fatal("同页、重定向后或受限锚点检查不符")
	}
	perf := publishedAuditRows(t, res.Body, "data-perf-path")
	if !strings.Contains(perf["/"], fmt.Sprint(len(main)+len(child))) || !strings.Contains(perf["/"], "外部资源未读取") {
		t.Fatalf("传递依赖或未知丢失：%s", perf["/"])
	}
	partial := run("&maxPages=1")
	assertSeoAuditHTML(t, "部分覆盖", partial, http.StatusOK)
	if !strings.Contains(partial.Body, "覆盖不完整") || strings.Contains(publishedAuditRows(t, partial.Body, "data-audit-path")["/"], "孤立页") {
		t.Fatal("不完整覆盖被判成完整孤立报告")
	}
	for _, max := range []string{"0", "5001", "-1"} {
		bad := run("&maxPages=" + max)
		if max == "0" {
			assertSeoAuditHTML(t, "默认上限", bad, http.StatusOK)
		} else {
			assertSeoAuditHTML(t, "拒绝非法上限", bad, http.StatusBadRequest)
		}
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(guarded), publish.GuardMetaFileName), []byte(`{broken`), 0644); err != nil {
		t.Fatal(err)
	}
	broken := run("")
	assertSeoAuditHTML(t, "损坏守卫", broken, http.StatusInternalServerError)
	if strings.Contains(broken.Body, "data-published-audit") || strings.Contains(broken.Body, chain.ArtifactRoot) {
		t.Fatal("损坏守卫返回假报告或泄漏路径")
	}
}
