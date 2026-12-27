package pubservice

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/publish"
)

func auditWritePage(t *testing.T, dir, path, body string) {
	t.Helper()
	rel := strings.TrimPrefix(path, "/")
	if rel == "" {
		rel = "index"
	}
	file := filepath.Join(dir, rel, "index.html")
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestPublishedInboundUsesIndexableFollowablePagesAndRedirects(t *testing.T) {
	dir := t.TempDir()
	bodies := map[string]string{
		"/":         `<html><head><title>Home</title></head><body><a href="/r">B</a><a href="/r">again</a><a href="/orphan" rel="nofollow">skip</a><a href="https://other.test/orphan">other</a><template><a href="/orphan">inert</a></template></body></html>`,
		"/a":        `<html><head><title>A</title></head><body><a href="https://site.test/r2?x=1#part">B</a><a href="/loop">loop</a></body></html>`,
		"/b":        `<html><head><title>B</title></head><body><a href="/b#part">self</a></body></html>`,
		"/orphan":   `<html><head><title>Orphan</title></head><body><a href="/orphan">self</a></body></html>`,
		"/hidden":   `<html><head><meta name="robots" content="noindex"></head><body><a href="/orphan">skip</a></body></html>`,
		"/nofollow": `<html><head><meta name="robots" content="nofollow"></head><body><a href="/orphan">skip</a></body></html>`,
	}
	routes := []pubmodel.AuditRoute{}
	for _, path := range []string{"/", "/a", "/b", "/hidden", "/nofollow", "/orphan"} {
		auditWritePage(t, dir, path, bodies[path])
		routes = append(routes, pubmodel.AuditRoute{Path: path, RouteKind: pubmodel.RouteActive})
	}
	routes = append(routes, pubmodel.AuditRoute{Path: "/r", RouteKind: pubmodel.RouteRedirect, RedirectTarget: "/r2"}, pubmodel.AuditRoute{Path: "/r2", RouteKind: pubmodel.RouteRedirect, RedirectTarget: "https://site.test/b"}, pubmodel.AuditRoute{Path: "/loop", RouteKind: pubmodel.RouteRedirect, RedirectTarget: "/loop"})
	result, err := collectPublishedAudit(context.Background(), dir, "https://site.test", routes, 0, map[string]bool{"/": true})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Coverage.Complete || result.Coverage.Expected != 6 || result.Coverage.Indexable != 5 {
		t.Fatalf("覆盖不一致：%+v", result.Coverage)
	}
	rows := map[string]InboundPage{}
	for _, row := range result.Inbound {
		rows[row.Path] = row
	}
	if _, ok := rows["/hidden"]; ok {
		t.Fatal("noindex 被计入可索引内容")
	}
	if _, ok := rows["/r"]; ok {
		t.Fatal("redirect 被计成内容页")
	}
	if rows["/b"].Inbound != 2 || !slices.Equal(rows["/b"].Sources, []string{"/", "/a"}) {
		t.Fatalf("重定向后来源去重错误：%+v", rows["/b"])
	}
	if !rows["/orphan"].Orphan || rows["/orphan"].Inbound != 0 || !rows["/orphan"].InboundKnown {
		t.Fatalf("孤立判定错误：%+v", rows["/orphan"])
	}
	if rows["/"].Orphan || !rows["/"].Home {
		t.Fatalf("首页误报：%+v", rows["/"])
	}
	partial, err := collectPublishedAudit(context.Background(), dir, "https://site.test", routes, 2, map[string]bool{"/": true})
	if err != nil {
		t.Fatal(err)
	}
	if partial.Coverage.Complete || partial.Coverage.Scanned != 2 {
		t.Fatalf("部分覆盖未声明：%+v", partial.Coverage)
	}
	for _, row := range partial.Inbound {
		if row.InboundKnown || row.Orphan {
			t.Fatalf("不完整覆盖不能断言孤立：%+v", row)
		}
	}
}

func TestPublishedPerformanceReadsTransitiveAssetsAndDeduplicatesSite(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", root)
	dir := filepath.Join(publish.ActiveRoot(), "spaces", "site")
	files := map[string]string{
		"/_assets/js/main.js":      `import "./dep.js"; export const open = () => import("./later.js");`,
		"/_assets/js/dep.js":       `import "./main.js"; export const a=1;`,
		"/_assets/js/later.js":     `import "./later-dep.js"; export const later=2;`,
		"/_assets/js/later-dep.js": `export const dependency=3;`,
		"/_assets/css/main.css":    `@import "./more.css"; .x { background:url("../img/a.png") }`,
		"/_assets/css/more.css":    `.b{color:blue}`,
		"/_assets/img/a.png":       "image-payload",
	}
	for path, raw := range files {
		file := filepath.Join(publish.SharedAssetRoot(), path)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
	}
	inline := `window.ready=true;`
	htmlA := `<html><head><script defer src="/_assets/js/main.js"></script><script>` + inline + `</script><link rel="stylesheet" href="/_assets/css/main.css"></head><body><img loading="lazy" src="/_assets/img/a.png"><img fetchpriority="high" src="https://cdn.test/a.png"><img src="/_assets/img/missing.png"></body></html>`
	htmlB := `<html><head><script type="module" src="/_assets/js/main.js"></script></head><body><img src="/_assets/img/a.png"></body></html>`
	auditWritePage(t, dir, "/", htmlA)
	auditWritePage(t, dir, "/b", htmlB)
	routes := []pubmodel.AuditRoute{{Path: "/", RouteKind: pubmodel.RouteActive}, {Path: "/b", RouteKind: pubmodel.RouteActive}}
	result, err := collectPublishedAudit(context.Background(), dir, "https://site.test", routes, 0, map[string]bool{"/": true})
	if err != nil {
		t.Fatal(err)
	}
	js := int64(len(files["/_assets/js/main.js"]) + len(files["/_assets/js/dep.js"]) + len(files["/_assets/js/later.js"]) + len(files["/_assets/js/later-dep.js"]))
	css := int64(len(files["/_assets/css/main.css"]) + len(files["/_assets/css/more.css"]))
	image := int64(len(files["/_assets/img/a.png"]))
	if result.Performance.JSBytes != js+int64(len(inline)) || result.Performance.CSSBytes != css || result.Performance.ImageBytes != image {
		t.Fatalf("站点去重字节错误：%+v", result.Performance)
	}
	a, b := result.Performance.Pages[0], result.Performance.Pages[1]
	if a.JSBytes != js+int64(len(inline)) || b.JSBytes != js || a.ImageBytes+b.ImageBytes != 2*image {
		t.Fatalf("页面与去重口径混淆：%+v / %+v", a, b)
	}
	if a.Unknown != 2 || result.Performance.Unknown != 2 || result.Performance.DependenciesComplete || !b.DependenciesComplete {
		t.Fatalf("未知资源被伪装为0：%+v", result.Performance)
	}
	if a.LazyImages != 1 || a.EagerImages != 2 || a.HighPriorityImages != 1 || a.DeferredScripts != 1 || a.BlockingScripts != 1 || a.DynamicImports != 1 {
		t.Fatalf("加载声明未消费：%+v", a)
	}
	seen := map[string]PerformanceAsset{}
	for _, asset := range a.Assets {
		seen[asset.URL] = asset
	}
	if !seen["https://site.test/_assets/js/later.js"].DynamicCandidate || !seen["https://site.test/_assets/js/later-dep.js"].DynamicCandidate || seen["https://site.test/_assets/js/dep.js"].DynamicCandidate {
		t.Fatalf("动态候选及其子依赖被当成初始加载：%+v", seen)
	}
	if seen["https://cdn.test/a.png"].State != "external" || seen["https://cdn.test/a.png"].SizeKnown || seen["https://site.test/_assets/img/missing.png"].State != "missing" {
		t.Fatalf("外部或缺失分类错误：%+v", seen)
	}
}

func TestPublishedPerformanceKeepsInlineAndResponsiveSelectionSeparate(t *testing.T) {
	page, err := publishedPageFacts("/", "https://site.test", []byte(`<html><body><img src="data:image/png;base64,AA=="><picture><source srcset="https://cdn.test/a.webp 1x, https://cdn.test/b.webp 2x"><img src="https://cdn.test/a.jpg" srcset="https://cdn.test/a.jpg 1x"></picture></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse("https://site.test")
	result := publishedPerformance(context.Background(), t.TempDir(), []publishedPage{page}, base, map[string]bool{"/": true})
	if result.InlineResources != 1 || result.Unknown != 1 || result.ResponsiveSets != 2 || result.DependenciesComplete {
		t.Fatalf("内联与未知候选混淆：%+v", result)
	}
	for _, asset := range result.Assets {
		if asset.State == "inline" && asset.SizeKnown {
			t.Fatal("内联资源不能表达为已知图片字节0")
		}
	}
}

func TestPublishedAuditMissingHTMLFailsAndDynamicPathIsUnknown(t *testing.T) {
	dir := t.TempDir()
	_, err := collectPublishedAudit(context.Background(), dir, "", []pubmodel.AuditRoute{{Path: "/missing", RouteKind: pubmodel.RouteActive}}, 0, nil)
	if err == nil {
		t.Fatal("缺失产物不能假成功")
	}
	if deps := parseAuditDependencies(`const p=location.hash; import(p);`, "script"); deps.complete {
		t.Fatal("动态路径不能宣称静态依赖完整")
	}
	base, _ := url.Parse("https://site.test/")
	if _, ok := auditInternalPath(base, "file:///etc/passwd", base.Host); ok {
		t.Fatal("非法协议被当作内部链接")
	}
}

func TestPublishedAuditExcludesGuardsAndRejectsEscapingAssets(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", root)
	dir := filepath.Join(publish.ActiveRoot(), "spaces", "a")
	for _, path := range []string{"/", "/private"} {
		auditWritePage(t, dir, path, `<html><head><title>page</title></head><body><a href="/">home</a></body></html>`)
	}
	guardFile := filepath.Join(dir, "private", publish.GuardMetaFileName)
	if err := os.WriteFile(guardFile, []byte(`{"type":"members"}`), 0644); err != nil {
		t.Fatal(err)
	}
	routes := []pubmodel.AuditRoute{{Path: "/", RouteKind: pubmodel.RouteActive}, {Path: "/private", RouteKind: pubmodel.RouteActive}}
	result, err := collectPublishedAudit(context.Background(), dir, "http://site.test", routes, 0, map[string]bool{"/": true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Coverage.Restricted != 1 || result.Coverage.Scanned != 2 || len(result.Inbound) != 1 || len(result.Performance.Pages) != 1 {
		t.Fatalf("守卫页进入公开报告：%+v", result)
	}
	if err := os.WriteFile(guardFile, []byte(`{broken`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := collectPublishedAudit(context.Background(), dir, "", routes, 0, nil); err == nil {
		t.Fatal("损坏守卫不能视为公开页面")
	}
	shared := filepath.Join(publish.SharedAssetRoot(), "_assets", "js")
	if err := os.MkdirAll(shared, 0755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "secret.js")
	if err := os.WriteFile(outside, []byte("secret-payload"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(shared, "escape.js")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(shared, "jump")); err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://site.test")
	for _, raw := range []string{"http://site.test/_assets/%2e%2e/secret.js", "http://site.test/_assets/js/escape.js", "http://site.test/_assets/js/jump/secret.js"} {
		budget := int64(1024)
		got := inspectAuditAsset(dir, PerformanceAsset{URL: raw, Kind: "script"}, origin, map[string]bool{"/": true}, &budget)
		if got.fact.SizeKnown || got.fact.Bytes != 0 {
			t.Fatalf("读取越界资源：%s %+v", raw, got.fact)
		}
	}
}
