package pageaudit

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go_wp/pkg/jsonx"
)

func writeAsset(t *testing.T, root, name string, size int64) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(file, size); err != nil {
		t.Fatal(err)
	}
}

func inspect(t *testing.T, in Input) Report {
	t.Helper()
	r, err := Inspect(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if r.Checks <= 0 || r.HTMLBytes != len(in.HTML) || r.GEO < 0 || r.GEO > 100 || r.Issues == nil ||
		r.Passed == slices.ContainsFunc(r.Issues, func(i Issue) bool { return i.Blocking }) {
		t.Fatalf("报告字段不一致 %+v", r)
	}
	return r
}

func requireKind(t *testing.T, r Report, kind string) Issue {
	t.Helper()
	for _, i := range r.Issues {
		if i.Kind == kind {
			return i
		}
	}
	t.Fatalf("未报告 %s %+v", kind, r)
	return Issue{}
}

func TestPublishedResources(t *testing.T) {
	media, assets := t.TempDir(), t.TempDir()
	writeAsset(t, media, "photos/a.webp", 41)
	writeAsset(t, media, "photos/b.jpg", 42)
	writeAsset(t, assets, "_assets/js/runtime-0123456789abcdef.js", 43)
	static := http.FS(fstest.MapFS{"font/a.woff2": {Data: []byte("abcd")}, "style.css": {Data: []byte("body{}")}})
	markup := `<!DOCTYPE html><html lang="zh-CN"><head><title>商品</title>
    <meta name="viewport" content="width=device-width"><meta name="description" content="商品目录">
    <link rel="preload" as="font" href="/static/font/a.woff2?v=1">
    <link rel="stylesheet" href="/static/style.css">
    <link rel="icon" href="/favicon.ico">
    <style>@font-face{src:url('/static/font/a.woff2')} .hero{background:url(https://media.example/shop/storage/photos/a.webp)}</style>
    </head><body><main><h1>烘焙</h1><p>中度烘焙</p><a href="/catalog">目录</a>
    <picture><source srcset="data:image/png;base64,bQ== 1x, /storage/photos/b.jpg?size=w,h 2x">
    <img src="/storage/photos/a.webp#preview" alt="" srcset="/storage/photos/a.webp, /storage/photos/b.jpg 2x"></picture>
    <template><img src="/storage/absent.jpg"></template>
    </main><script defer src="/_assets/js/runtime-0123456789abcdef.js"></script></body></html>`
	in := Input{HTML: []byte(markup), Path: "/%E5%BA%97/", MediaBase: "https://media.example/shop/storage/",
		Static: static, StorageRoot: media, AssetRoot: assets}
	r := inspect(t, in)
	if !r.Passed || r.Resources != 5 || r.ResourceBytes != 41+42+43+4+6 || len(r.Issues) != 0 || r.GEO != 100 {
		t.Fatalf("本地静态产物、媒体基址或去重异常 %+v", r)
	}
	raw, err := jsonx.Marshal(r)
	if err != nil || !strings.Contains(string(raw), `"issues":[]`) {
		t.Fatalf("空问题列表序列化异常 %s %v", raw, err)
	}
}

func TestAdvisoriesAndPrivacy(t *testing.T) {
	media := t.TempDir()
	writeAsset(t, media, "big.jpg", 2<<20)
	r := inspect(t, Input{StorageRoot: media, HTML: []byte(`<main class="sky-c-banner A">
        <img src="/storage/big.jpg?token=secret">
        <script src="https://third.example/secret.js?q=secret"></script>
        <p>正文隐私</p></main>`)})
	if !r.Passed || r.Resources != 1 || r.ResourceBytes != 2<<20 {
		t.Fatalf("建议不应阻断 %+v", r)
	}
	for _, kind := range []string{"alt", "image", "blocking", "external", "payload", "lang", "viewport", "title", "heading", "description", "geo-links"} {
		issue := requireKind(t, r, kind)
		if (kind == "alt" || kind == "image" || kind == "blocking" || kind == "external") && issue.NodeID != "banner" {
			t.Fatalf("节点定位不正确 %+v", issue)
		}
	}
	data, err := jsonx.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{media, "正文隐私", "secret", "third.example", "token"} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("诊断泄露敏感信息 %s", data)
		}
	}
}

func TestRejectUnsafeAndMissingResources(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	writeAsset(t, dir, "a.jpg", 10)
	writeAsset(t, dir, "empty.png", 0)
	writeAsset(t, dir, "large.png", maxFile+1)
	writeAsset(t, dir, "notes.txt", 10)
	writeAsset(t, outside, "outside.jpg", 30)
	if err := os.Symlink(filepath.Join(outside, "outside.jpg"), filepath.Join(dir, "link.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{
		"/storage/../storage/a.jpg", "/storage/%2e%2e/storage/a.jpg", "/storage/%252e%252e/a.jpg", "/storage%2fa.jpg",
		"/storage//a.jpg", "/storage/%5ca.jpg", "/storage/%00.jpg", "/storage/empty.png", "/storage/large.png", "/storage/notes.txt",
		"/storage/link.jpg", "/storage/linked/outside.jpg", "/static/link.jpg", "/static/linked/outside.jpg",
		"/_assets/js/bad.js", "/_assets/js/runtime-aaaaaaaaaaaaaaaa.js", "/private/data.txt", "file:///etc/passwd",
		"https://user:pass@media.example/storage/a.jpg", "https://media.example/storage/missing.jpg?token=secret",
		"https://media.example/storage/%2e%2e/storage/a.jpg",
	} {
		t.Run(url, func(t *testing.T) {
			r := inspect(t, Input{StorageRoot: dir, Static: http.Dir(dir), MediaBase: "https://media.example/storage",
				HTML: []byte(`<div class="sky-c-main"><img src="` + url + `" alt=""></div>`)})
			issue := requireKind(t, r, "network")
			if r.Passed || !issue.Blocking || issue.NodeID != "main" || strings.ContainsAny(issue.Resource, "/?#") || r.Resources != 0 {
				t.Fatalf("不安全或缺失的资源处理不当 %+v", r)
			}
		})
	}
}

func TestReferenceForms(t *testing.T) {
	for _, m := range []string{
		`<style>/* 注释 */a{background:url("/storage/no.jpg")}</style>`,
		`<style>@import "/static/no.css";</style>`,
		`<div style="background-image:url( /storage/no.jpg )"></div>`,
		`<img srcset="data:image/png;base64,bQ== 1x, /storage/no.jpg 2x" alt="">`,
		`<link rel="preload" as="image" imagesrcset="/storage/no.jpg 1x">`,
		`<video poster="/storage/no.jpg"></video>`, `<video><source src="/storage/no.webm"></video>`,
		`<audio src="/storage/no.mp3"></audio>`,
	} {
		r := inspect(t, Input{HTML: []byte(m)})
		if r.Passed || !requireKind(t, r, "network").Blocking {
			t.Fatalf("缺失资源未阻断 %s %+v", m, r)
		}
	}
}

func TestInvalidInput(t *testing.T) {
	for _, in := range []Input{
		{}, {HTML: []byte("  \n")}, {HTML: make([]byte, maxHTML+1)},
		{HTML: []byte("<p>测试</p>"), Path: "//example.com"},
		{HTML: []byte("<p>测试</p>"), Path: "/path/%2f/a"},
		{HTML: []byte("<p>测试</p>"), Path: "/path/../a"},
		{HTML: []byte("<p>测试</p>"), MediaBase: "file:///tmp"},
		{HTML: []byte("<p>测试</p>"), MediaBase: "https://media.example/storage?q=1"},
	} {
		if r, err := Inspect(t.Context(), in); !errors.Is(err, ErrInput) || r.Passed {
			t.Fatalf("非法输入未拒绝 %v %v", r, err)
		}
	}
}

func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r, err := Inspect(ctx, Input{HTML: []byte("<p>测试</p>")}); !errors.Is(err, context.Canceled) || r.Passed {
		t.Fatalf("取消后不应返回通过结果 %v %v", r, err)
	}
}

func TestLimitsKeepBlockingDiagnosis(t *testing.T) {
	var html strings.Builder
	for i := 0; i < maxResources+1; i++ {
		fmt.Fprintf(&html, `<img src="https://third.invalid/%d.png">`, i)
	}
	r := inspect(t, Input{HTML: []byte(html.String())})
	if r.Passed || len(r.Issues) != maxIssues || !requireKind(t, r, "network").Blocking {
		t.Fatalf("资源数量上限未阻断 %+v", r)
	}
	media := t.TempDir()
	html.Reset()
	for i := 0; i < maxTotal/maxFile; i++ {
		name := fmt.Sprintf("%d.jpg", i)
		writeAsset(t, media, name, maxFile)
		fmt.Fprintf(&html, `<img src="/storage/%s" alt="">`, name)
	}
	r = inspect(t, Input{HTML: []byte(html.String()), StorageRoot: media})
	if r.Passed || r.ResourceBytes > maxTotal || !requireKind(t, r, "network").Blocking {
		t.Fatalf("资源体积上限未阻断 %+v", r)
	}
}

func BenchmarkInspect(b *testing.B) {
	in := Input{
		HTML: []byte(`<!doctype html><html lang="zh"><head><title>目录</title><meta name="viewport" content="width=device-width">
            <meta name="description" content="商品"><style>.item{background:url('/static/hero.webp')}</style></head>
            <body><main><h1>目录</h1><a href="/about">关于</a>` +
			strings.Repeat(`<section class="sky-c-card"><img src="/static/hero.webp" alt=""><h2>烘焙</h2><p>中度烘焙</p></section>`, 200) +
			`</main></body></html>`),
		Static: http.FS(fstest.MapFS{"hero.webp": {Data: []byte("example")}}),
	}
	b.SetBytes(int64(len(in.HTML)))
	b.ReportAllocs()
	for b.Loop() {
		if report, err := Inspect(b.Context(), in); err != nil || !report.Passed {
			b.Fatalf("检查未通过 %+v %v", report, err)
		}
	}
}

func TestRelativeAndVideoAssets(t *testing.T) {
	media := t.TempDir()
	writeAsset(t, media, "demo.mov", 123)
	writeAsset(t, media, "demo.vtt", 10)
	r := inspect(t, Input{
		HTML: []byte(`<video><source src="demo.mov"><track src="/storage/demo.vtt" default></video>`),
		Path: "/storage/preview", StorageRoot: media,
	})
	if !r.Passed || r.ResourceBytes != 133 || r.Resources != 2 {
		t.Fatalf("视频资源应按页面目录解析 %+v", r)
	}
}

type openingFS func(name string) (http.File, error)

func (open openingFS) Open(name string) (http.File, error) { return open(name) }

type brokenClose struct{ http.File }

func (f brokenClose) Close() error {
	return errors.Join(f.File.Close(), errors.New("模拟关闭失败"))
}

func TestResourceCancellationAndFileErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	in := Input{HTML: []byte(`<img src="/static/hero.jpg" alt="">`)}
	in.Static = openingFS(func(name string) (http.File, error) {
		cancel()
		return nil, os.ErrPermission
	})
	if r, err := Inspect(ctx, in); !errors.Is(err, context.Canceled) || r.Passed {
		t.Fatalf("资源检查途中取消，返回 %+v %v", r, err)
	}
	in.Static = openingFS(func(name string) (http.File, error) {
		file, err := http.FS(fstest.MapFS{"hero.jpg": {Data: []byte("example")}}).Open(name)
		if err != nil {
			return nil, err
		}
		return brokenClose{file}, nil
	})
	if r := inspect(t, in); r.Passed || !requireKind(t, r, "network").Blocking {
		t.Fatalf("关闭失败未阻断 %+v", r)
	}
}

func TestUnreadableMedia(t *testing.T) {
	dir := t.TempDir()
	writeAsset(t, dir, "private.jpg", 12)
	file := filepath.Join(dir, "private.jpg")
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	// 特权用户可能仍有读权限，以当前运行身份的实际打开结果为准。
	f, err := os.Open(file)
	if err == nil {
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	r := inspect(t, Input{HTML: []byte(`<img src="/storage/private.jpg" alt="">`), StorageRoot: dir})
	if r.Passed != (err == nil) {
		t.Fatalf("文件打开权限与检查结论不一致 %+v %v", r, err)
	}
}
