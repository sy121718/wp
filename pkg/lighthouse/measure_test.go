package lighthouse

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
)

func TestMeasureRejectsInvalidTarget(t *testing.T) {
	for _, target := range []string{"http://127.0.0.1/", "//host", "/../", "/%2e%2e/", "/a?key=b", "/a#secret", "/a\\b", "/a%2fb", "/x//y"} {
		if _, err := Measure(t.Context(), Input{HTML: []byte("draft"), Path: target}); !errors.Is(err, ErrInput) {
			t.Fatalf("非法路径 %q 未拦截 %v", target, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Measure(ctx, Input{HTML: []byte("draft"), Path: "/"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("未响应调用方取消 %v", err)
	}
}

func TestProxyOnlyServesLocalSnapshot(t *testing.T) {
	dir := t.TempDir()
	storage := filepath.Join(dir, "storage")
	if err := os.Mkdir(storage, 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"storage/image.png", "private.png", "storage/private.txt"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "private.png"), filepath.Join(storage, "link.png")); err != nil {
		t.Fatal(err)
	}
	p := &proxy{in: Input{HTML: []byte("draft"), Path: "/", StorageRoot: storage}}
	for _, tc := range []struct {
		method, target string
		status         int
	}{
		{"GET", origin + "/", 200},
		{"POST", origin + "/analytics/collect", 204},
		{"GET", origin + "/storage/image.png?size=1", 200},
		{"GET", origin + "/storage/missing.webp", 404},
		{"GET", origin + "/storage/link.png", 404},
		{"GET", origin + "/storage/private.txt", 403},
		{"GET", origin + "/storage/%2e%2e/private.png", 403},
		{"GET", origin + "/_assets/js/stolen.js", 403},
		{"GET", origin + "/api/site/cart", 403},
		{"GET", origin + ":8080/", 403},
		{"GET", "http://127.0.0.1:9999/", 403},
		{"GET", "http://other.test/", 403},
		{"CONNECT", "other.test:443", 403},
	} {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.target, nil))
		if rec.Code != tc.status {
			t.Errorf("%s %s 返回 %d", tc.method, tc.target, rec.Code)
		}
	}
}

func requireTools(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" || os.Geteuid() == 0 || testing.Short() {
		t.Skip("需非 root Linux 用户和命名空间")
	}
	for _, name := range []string{"lighthouse", "google-chrome", "node", "unshare", "ip", "setpriv", "socat"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("缺少 %s: %v", name, err)
		}
	}
}

// 真实 CLI 使用与生产相同的网络和进程隔离，检查网络请求和宿主机真实接收次数。
func TestMeasureChrome(t *testing.T) {
	requireTools(t)
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer other.Close()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	script, err := publish.EnsureRuntimeAsset("document.querySelector('h1').textContent='运行时已加载';navigator.sendBeacon('/analytics/collect','pv');")
	if err != nil {
		t.Fatal(err)
	}
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="240"><rect width="320" height="240" fill="blue"/></svg>`
	in := Input{
		Path: "/news/view", MediaBase: "https://media.example.test/storage",
		StorageRoot: t.TempDir(), AssetRoot: publish.SharedAssetRoot(),
		Static: http.FS(fstest.MapFS{"style.css": &fstest.MapFile{Data: []byte("h1{color:blue}")}}),
		HTML: []byte(`<!doctype html><html lang="zh-CN"><head><title>页面检测</title><link rel="stylesheet" href="../static/style.css"></head><body>
		<h1>页面检测</h1><div class="sky-c-hero"><img src="https://media.example.test/storage/picture.svg"></div><img src="/storage/missing.png">
		<img src="` + other.URL + `/private.png"><img src="https://blocked.invalid/blocked.png">
		<script defer src="` + script + `"></script></body></html>`),
	}
	if err := os.WriteFile(filepath.Join(in.StorageRoot, "picture.svg"), []byte(svg), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	defer cancel()
	data, err := Measure(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 0 {
		t.Fatal("草稿请求泄漏到其他本机端口")
	}
	checked, err := Parse(data, in.HTML)
	if err != nil || !checked.Incomplete {
		t.Fatalf("真实报告缺失或错误放行了不完整页面 %+v %v", checked, err)
	}
	t.Logf("故障页面分类分 %v", checked.Scores)
	for _, expected := range []struct{ category, kind, node string }{
		{"accessibility", "image-alt", "hero"}, {"seo", "image-alt", "hero"},
		{"seo", "meta-description", ""}, {"best-practices", "errors-in-console", ""},
	} {
		found := false
		for _, issue := range checked.Issues {
			if issue.Category == expected.category && issue.Kind == expected.kind && (expected.node == "" || issue.NodeID == expected.node) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("真实报告遗漏诊断 %+v 实际 %+v", expected, checked.Issues)
		}
	}
	var report struct {
		Audits struct {
			Network struct {
				Details struct {
					Items []struct {
						URL        string
						StatusCode int
					}
				}
			} `json:"network-requests"`
		}
		Categories map[string]struct{ Score *float64 }
	}
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("lighthouseVersion")) {
		t.Fatal("未生成有效报告")
	}
	for _, id := range categoryIDs {
		raw := report.Categories[id].Score
		if raw == nil || checked.Scores[id] != int(math.Round(*raw*100)) {
			t.Errorf("分类分与原生报告不一致 %s", id)
		}
	}
	resources := map[string]int{}
	for _, req := range report.Audits.Network.Details.Items {
		if strings.Contains(req.URL, "data:") {
			continue
		}
		resources[req.URL] = req.StatusCode
	}
	t.Logf("检测请求 %+v", resources)
	for u, code := range map[string]int{
		origin + in.Path: 200, origin + script: 200, origin + "/static/style.css": 200, origin + "/storage/picture.svg": 200,
		origin + "/storage/missing.png": 404, other.URL + "/private.png": 403, "https://blocked.invalid/blocked.png": -1, origin + "/analytics/collect": 204,
	} {
		if got, ok := resources[u]; !ok || got != code {
			t.Errorf("%s 状态错误 %d, 存在 %v", u, got, ok)
		}
	}
}

func TestProxyPublicationEncoding(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	script := strings.Repeat("console.log('shared')\n", 100)
	url, err := publish.EnsureRuntimeAsset(script)
	if err != nil {
		t.Fatal(err)
	}
	body := bytes.Repeat([]byte("<p>页面内容</p>"), 100)
	p, err := newProxy(Input{Path: "/", HTML: body, AssetRoot: publish.SharedAssetRoot()})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ accept, encoding, suffix string }{
		{"gzip, br", "br", ".br"},
		{"gzip, br;q=0.2", "gzip", ".gz"},
		{"br;q=0", "", ""},
	} {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("GET", origin+url, nil)
		r.Header.Set("Accept-Encoding", tc.accept)
		p.ServeHTTP(rec, r)
		want, err := os.ReadFile(filepath.Join(p.in.AssetRoot, url+tc.suffix))
		if err != nil {
			t.Fatal(err)
		}
		if rec.Header().Get("Content-Encoding") != tc.encoding || rec.Header().Get("Cache-Control") != immutable || !bytes.Equal(rec.Body.Bytes(), want) {
			t.Errorf("发布脚本编码不一致 %q %+v", tc.accept, rec.Header())
		}
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", origin+"/", nil)
	r.Header.Set("Accept-Encoding", "gzip, br")
	p.ServeHTTP(rec, r)
	want, err := publish.BrotliHTML(body)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Header().Get("Content-Encoding") != "br" || !bytes.Equal(rec.Body.Bytes(), want) {
		t.Fatal("主文档预压缩不一致")
	}
}

type notifiedFS struct {
	http.FileSystem
	opened chan struct{}
}

func (f notifiedFS) Open(name string) (http.File, error) {
	select {
	case f.opened <- struct{}{}:
	default:
	}
	return f.FileSystem.Open(name)
}

func TestCancelChrome(t *testing.T) {
	requireTools(t)
	// Chrome 的 Unix 套接字路径上限较短，避免 t.TempDir 的函数名再嵌套一层。
	dir, err := os.MkdirTemp("", "lh-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("TMPDIR", dir)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f := notifiedFS{http.FS(fstest.MapFS{}), make(chan struct{}, 1)}
	in := Input{HTML: []byte(`<h1>检测中</h1><img src="/static/ready.png">`), Static: f}
	done := make(chan error, 1)
	go func() { _, err := Measure(ctx, in); done <- err }()
	select {
	case <-f.opened:
	case err := <-done:
		t.Fatalf("尚未开始检测就退出 %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("浏览器未进入检测")
	}
	waiting, stop := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer stop()
	if _, err := Measure(waiting, in); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("等待检测未响应超时 %v", err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("取消错误 %v", err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("取消未终止检测")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("临时目录残留 %+v %v", files, err)
	}
}

func TestReportSizeLimit(t *testing.T) {
	var out report
	if _, ok := any(&out).(io.ReaderFrom); ok {
		t.Fatal("从子进程复制时可能绕过报告大小限制")
	}
	if _, err := out.Write(make([]byte, maxReport+1)); err == nil || out.buf.Len() != 0 {
		t.Fatal("超限报告被写入")
	}
}

func TestMeasureValidPage(t *testing.T) {
	requireTools(t)
	in := Input{Path: "/demo/", HTML: []byte(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>消息发布说明</title><meta name="description" content="介绍站点页面的发布说明。"><link rel="canonical" href="https://shop.example.org/demo/"></head><body><main><h1>消息发布说明</h1><p>在内容列表页面选定草稿即可开始发布。</p></main></body></html>`)}
	data, err := Measure(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Parse(data, in.HTML)
	if err != nil || r.Incomplete || len(r.Scores) != 4 {
		t.Fatalf("完整页面检测失败 %+v %v", r, err)
	}
	t.Logf("完整页面分类分 %v", r.Scores)
	var lhr result
	if err := json.Unmarshal(data, &lhr); err != nil {
		t.Fatal(err)
	}
	// 这里检查隔离环境不会误报，不能据此断定公网已启用 HTTPS 或 robots.txt 配置有效。
	https, robots := lhr.Audits["is-on-https"], lhr.Audits["robots-txt"]
	if https.Score == nil || *https.Score != 1 || robots.ScoreDisplayMode != "notApplicable" {
		t.Errorf("本地主机和未提供 robots 的预期发生变化，HTTPS %s，robots %s", https.ScoreDisplayMode, robots.ScoreDisplayMode)
	}
	for _, issue := range r.Issues {
		if issue.Kind == "is-on-https" || issue.Kind == "robots-txt" || issue.Kind == "canonical" {
			t.Errorf("隔离检测不应误判公开地址 %+v", issue)
		}
	}
}
