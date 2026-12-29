package routers

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pipeline "go_wp/internal/builder/publish"
	analyticsservice "go_wp/internal/module/analytics/service"
	project "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder"
	"go_wp/pkg/publish"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func sampleCanvasDoc(groups int) []byte {
	chunks := make([]string, groups)
	for i := range groups {
		chunks[i] = fmt.Sprintf(`{"id":"c%[1]d","type":"core.container","props":{"tag":"section","layout":{"engine":"flex"}},"children":[
   {"id":"h%[1]d","type":"core.heading","props":{"text":"栏目%[1]d","tag":"h2"}},
   {"id":"t%[1]d","type":"core.text","props":{"text":"这是一段用来测试中文和英文混排的商品介绍，颜色、尺寸、型号及发货信息。Product info #%[1]d"}},
   {"id":"d%[1]d","type":"core.divider","props":{"thickness":"1px"}},
   {"id":"s%[1]d","type":"core.spacer","props":{"height":{"desktop":"24px"}}}
  ]}`, i)
	}
	return []byte(`{"settings":{"layout":{"mode":"full"},"seo":{"title":"画布测试"}},"root":[` + strings.Join(chunks, ",") + `]}`)
}

func canvasDoc(t testing.TB, in []byte, mode builder.CompileMode, cache builder.NodeArtifactCache, extra ...builder.CompileOption) string {
	t.Helper()
	p, e := builder.ParsePage(in)
	if e != nil {
		t.Fatal(e)
	}
	set, e := pipeline.ComponentSet()
	if e != nil {
		t.Fatal(e)
	}
	opts := append(pipeline.ClientAssetOptions(), builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithProjectID("p-test"), builder.WithSiteID("site-a"), builder.WithCurrentPath("/demo"), builder.WithLanguage("zh-CN"))
	if mode == builder.CompileModePreview {
		opts = append(opts, builder.WithCanvasSlotFrames(), builder.WithNodeStyles())
	}
	if cache != nil {
		opts = append(opts, builder.WithNodeCache(cache))
	}
	opts = append(opts, extra...)
	c, e := builder.Compile(p, opts...)
	if e != nil {
		t.Fatal(e)
	}
	doc, e := pipeline.RenderCompiledDocument(c, mode)
	if e != nil {
		t.Fatal(e)
	}
	return doc
}

func TestCanvasFootprint(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	for _, groups := range []int{1, 20, 100} {
		in := sampleCanvasDoc(groups)
		for _, mode := range []builder.CompileMode{builder.CompileModePreview, builder.CompileModePublish} {
			doc := canvasDoc(t, in, mode, nil)
			if !strings.Contains(doc, fmt.Sprintf("Product info #%d", groups-1)) || doc != canvasDoc(t, in, mode, nil) {
				t.Fatal("输出字节有差异或缺失")
			}
			gz, e := publish.GzipDeterministic([]byte(doc))
			if e != nil {
				t.Fatal(e)
			}
			start := time.Now()
			br, e := publish.BrotliHTML([]byte(doc))
			if e != nil {
				t.Fatal(e)
			}
			// 只对这组固定的纯文本样页设回归上限，预览保留编辑所需的节点信息。
			maxBytes := map[int]int{1: 10000, 20: 26000, 100: 95000}[groups]
			if mode == builder.CompileModePublish && (len(doc) > maxBytes || len(br) > len(gz) || len(gz) > map[int]int{1: 3300, 20: 5200, 100: 13000}[groups]) {
				t.Errorf("样页体积超出预算 nodes=%d raw=%d gzip=%d br=%d", groups*5, len(doc), len(gz), len(br))
			}
			t.Logf("nodes=%d preview=%t raw=%d gz=%d br=%d brMs=%.1f", groups*5, mode == builder.CompileModePreview, len(doc), len(gz), len(br), float64(time.Since(start))/1e6)
		}
	}
	files, e := filepath.Glob(filepath.Join(publish.SharedAssetRoot(), "_assets/js/*"))
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range files {
		stat, e := os.Stat(f)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("asset=%s bytes=%d", filepath.Base(f), stat.Size())
	}
}

func BenchmarkCanvasProfile(b *testing.B) {
	b.Setenv("GO_WP_ARTIFACT_ROOT", b.TempDir())
	for _, groups := range []int{1, 20, 100} {
		in := sampleCanvasDoc(groups)
		for _, kind := range []string{"preview", "publish", "warmPublish"} {
			b.Run(fmt.Sprintf("%s/n%d", kind, groups*5), func(b *testing.B) {
				mode := builder.CompileModePublish
				if kind == "preview" {
					mode = builder.CompileModePreview
				}
				var c builder.NodeArtifactCache
				if kind == "warmPublish" {
					c = builder.NewMemoryNodeCache(256)
				}
				want := canvasDoc(b, in, mode, nil)
				if canvasDoc(b, in, mode, c) != want {
					b.Fatal("热身字节不同")
				}
				if c != nil {
					counters := c.(builder.NodeCacheCounters)
					if canvasDoc(b, in, mode, c) != want || counters.Hits() == 0 {
						b.Fatal("样页无缓存命中或输出变化")
					}
				}
				b.ReportAllocs()
				for b.Loop() {
					if out := canvasDoc(b, in, mode, c); out != want {
						b.Fatal("字节不同")
					}
				}
			})
		}
	}
}

func makeProfileSite(t testing.TB) (*web.Router, []byte, []byte, []byte) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	plain := []byte(canvasDoc(t, sampleCanvasDoc(100), builder.CompileModePublish, nil))
	a, e := publish.NewArtifact(plain, &publish.Manifest{ManifestSchemaVersion: publish.ManifestSchemaVersion, PageDocumentSchemaVersion: 1, SourceID: "doc-test", SourceType: publish.SourceTypePage, CanonicalPath: "/demo", SourceHash: "h", BuildInputHash: "h"})
	if e != nil {
		t.Fatal(e)
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	loc, e := store.PutArtifact(a)
	if e != nil {
		t.Fatal(e)
	}
	pub, e := publish.PublicationStoreForSpace(publish.ActiveRoot(), "site-a")
	if e != nil {
		t.Fatal(e)
	}
	if e = pub.Activate("/demo", loc); e != nil {
		t.Fatal(e)
	}
	h := projectservice.NewHostRegistry()
	if !h.Replace(1, map[string]project.HostBinding{"shop.example.com": {ProjectID: "p-test", SiteID: "site-a", PrimaryHost: "shop.example.com", PublicationSpace: "site-a"}}) {
		t.Fatal("快照装载失败")
	}
	signer := analyticsservice.NewService(nil, nil, strings.Repeat("a", 32))
	asm := &assembly{hostRegistry: h, signVitalVersion: signer.SignVitalVersion}
	r := web.New(nil)
	r.NoRoute(web.Chain(asm.siteFaceChain(""), func(c *web.Ctx) { c.AbortWithStatus(http.StatusNotFound) })...)
	return r, plain, a.Entries["index.html.gz"], a.Entries["index.html.br"]
}

func getProfilePage(r *web.Router, host, enc, tag string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "https://"+host+"/demo", nil)
	if enc != "" {
		req.Header.Set("Accept-Encoding", enc)
	}
	if tag != "" {
		req.Header.Set("If-None-Match", tag)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestVisitorProfile(t *testing.T) {
	r, plain, gz, br := makeProfileSite(t)
	if len(gz) == 0 || len(br) == 0 {
		t.Fatal("没有压缩产物")
	}
	base := jet.PageRenderStats().Total
	if w := getProfilePage(r, "other.example.com", "gzip", ""); w.Code != 404 {
		t.Fatalf("未知域名 %d", w.Code)
	}
	var version string
	tags := map[string]string{}
	for _, enc := range []string{"", "br", "gzip", "br, gzip"} {
		w := getProfilePage(r, "shop.example.com", enc, "")
		want := plain
		coding := ""
		if strings.Contains(enc, "br") {
			want, coding = br, "br"
		} else if enc == "gzip" {
			want, coding = gz, "gzip"
		}
		if w.Header().Get("Content-Encoding") != coding {
			t.Fatal("响应编码错误", enc, w.Header())
		}
		tag := w.Header().Get("ETag")
		if other, ok := tags[tag]; ok && other != coding {
			t.Errorf("不同编码复用标识 %q 和 %q", other, coding)
		}
		tags[tag] = coding
		hit := getProfilePage(r, "shop.example.com", enc, tag)
		marker := w.Header().Get("Server-Timing")
		if !strings.HasPrefix(marker, `gwpub;desc="`) || marker != hit.Header().Get("Server-Timing") || version != "" && marker != version {
			t.Fatal("公开页面及条件请求的实测版本标记缺失或不一致")
		}
		version = marker
		t.Logf("accept=%q response=%q code=%d bytes=%d cache=%q etag=%s hit=%d hitBody=%d", enc, w.Header().Get("Content-Encoding"), w.Code, w.Body.Len(), w.Header().Get("Cache-Control"), tag, hit.Code, hit.Body.Len())
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), want) || tag == "" || hit.Code != 304 || hit.Body.Len() != 0 {
			t.Fatal("访客响应不符")
		}
	}
	if jet.PageRenderStats().Total != base {
		t.Fatal("触发了页面渲染器")
	}
}

// 在响应出口只统计字节数，避免将模拟客户端的响应缓冲归入服务端。请求构造计入。
type wireCounter struct {
	h         http.Header
	status, n int
}

func (w *wireCounter) Header() http.Header { return w.h }

func (w *wireCounter) WriteHeader(status int) { w.status = status }

func (w *wireCounter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	w.n += len(p)
	return len(p), nil
}

func BenchmarkVisitorProfile(b *testing.B) {
	r, plain, gz, br := makeProfileSite(b)
	tag := getProfilePage(r, "shop.example.com", "br", "").Header().Get("ETag")
	for _, c := range []struct {
		name, enc, etag string
		code, size      int
	}{{"plain", "", "", 200, len(plain)}, {"gzip", "gzip", "", 200, len(gz)}, {"br", "gzip, br", "", 200, len(br)}, {"conditional", "gzip, br", tag, 304, 0}} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			base := jet.PageRenderStats().Total
			for b.Loop() {
				req := httptest.NewRequest("GET", "https://shop.example.com/demo", nil)
				if c.enc != "" {
					req.Header.Set("Accept-Encoding", c.enc)
				}
				if c.etag != "" {
					req.Header.Set("If-None-Match", c.etag)
				}
				w := &wireCounter{h: make(http.Header)}
				r.ServeHTTP(w, req)
				if w.status != c.code || w.n != c.size {
					b.Fatalf("响应错误 %d %d", w.status, w.n)
				}
			}
			if jet.PageRenderStats().Total != base {
				b.Fatal("触发了页面渲染器")
			}
		})
	}
}

// 更新同一路径的实体和集合，验证静态子树复用不会冻结商品或文章数据。
type profileSource string

func (s profileSource) ResolveString(field string) (string, error) {
	if field != "product.name" {
		return "", fmt.Errorf("未知样本字段 %s", field)
	}
	return string(s), nil
}

func (s profileSource) ResolveCollection(_ context.Context, source string, _ map[string]string) ([]map[string]any, error) {
	items := make([]map[string]any, 12)
	for i := range items {
		name := fmt.Sprintf("%s-%d", s, i)
		switch source {
		case "content:product":
			items[i] = map[string]any{"name": name, "priceRange": "398.00", "defaultImage": "/storage/tea.webp", "categoryName": "工具"}
		case "content:article":
			items[i] = map[string]any{"title": name, "slug": fmt.Sprintf("article-%d", i), "excerpt": "一篇样本文档"}
		default:
			return nil, fmt.Errorf("未知样本集合 %s", source)
		}
	}
	return items, nil
}

func TestPublishedPageShapes(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	const hero = `{"id":"hero","type":"core.container","props":{"advanced":{"minHeight":{"desktop":"460px"}},"visual":{"bgType":{"desktop":"image"},"bgImage":{"desktop":"/storage/cover.jpg"}}}}`
	const photo = `{"id":"gallery","type":"core.gallery","props":{"mode":"carousel","items":[{"url":"https://cdn.example.test/storage/tea.webp","alt":"商品"},{"url":"https://cdn.example.test/storage/box.webp","alt":"包装"}]}}`
	const title = `{"id":"title","type":"core.heading","props":{"tag":"h1"},"bindings":{"text":{"field":"product.name"}}}`
	const listing = `{"id":"list","type":"core.productList","props":{"collectionSource":"content:product","collectionLimit":12}}`
	const posts = `{"id":"articles","type":"core.articleList","props":{"collectionSource":"content:article","collectionLimit":12}}`
	for _, tc := range []struct {
		name, root string
		high       int
	}{
		{"首页", hero + "," + posts, 1},
		{"商品详情", title + "," + photo, 1},
		{"商品集合", listing, 0},
		{"文章列表", posts, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := []byte(`{"settings":{"layout":{"mode":"full"},"seo":{"title":"发布样页"}},"root":[` + tc.root + `]}`)
			cache := builder.NewMemoryNodeCache(16)
			for _, source := range []profileSource{"初版", "修订版"} {
				opts := []builder.CompileOption{builder.WithContentResolver(source), builder.WithCollectionResolver(source)}
				doc := canvasDoc(t, in, builder.CompileModePublish, cache, opts...)
				if !strings.Contains(doc, string(source)) || doc != canvasDoc(t, in, builder.CompileModePublish, nil, opts...) {
					t.Fatal("更新内容未呈现或缓存改变页面")
				}
				if high := strings.Count(doc, `fetchpriority="high"`); high != tc.high {
					t.Fatalf("首屏高优先级数量 %d", high)
				}
				br, err := publish.BrotliHTML([]byte(doc))
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("raw=%d br=%d", len(doc), len(br))
				if len(doc) > 96<<10 || len(br) > 16<<10 {
					t.Fatalf("样本页面文档超出预算")
				}
			}
		})
	}
}
