package publish

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	json "go_wp/pkg/jsonx"
)

func TestCloudflarePurgerResolveZoneAndBuildURLs(t *testing.T) {
	p := NewCloudflarePurger(CloudflareConfig{
		Enabled:  true,
		APIToken: "tok-1",
		ZoneID:   "zone-default",
		ZoneMap: map[string]string{
			"shop.example.com": "zone-shop",
			"eu.org":           "zone-eu",
		},
		Scheme: "https",
	}, nil)

	if got := p.ResolveZone("shop.example.com"); got != "zone-shop" {
		t.Fatalf("exact match failed: %q", got)
	}
	if got := p.ResolveZone("de.eu.org:443"); got != "zone-eu" {
		t.Fatalf("suffix match failed: %q", got)
	}
	if got := p.ResolveZone("other.net"); got != "zone-default" {
		t.Fatalf("default fallback failed: %q", got)
	}

	urls := p.BuildURLs([]string{"shop.example.com"}, []string{"/", "/products/a", "/products/a/"})
	want := map[string]bool{
		"https://shop.example.com/":            true,
		"https://shop.example.com/products/a":  true,
		"https://shop.example.com/products/a/": true,
	}
	if len(urls) != len(want) {
		t.Fatalf("BuildURLs=%v want=%v", urls, want)
	}
	for _, u := range urls {
		if !want[u] {
			t.Fatalf("unexpected url %q", u)
		}
	}
}

func TestCloudflarePurgerBatchChunksRetryAndDrain(t *testing.T) {
	type callRec struct {
		zone  string
		auth  string
		files []string
	}
	var mu sync.Mutex
	var calls []callRec
	var failFirst atomic.Bool
	failFirst.Store(true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failFirst.CompareAndSwap(true, false) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"success":false}`))
			return
		}
		var body struct {
			Files []string `json:"files"`
		}
		rawReq, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(rawReq, &body)
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		zone := ""
		if len(parts) >= 2 {
			zone = parts[1]
		}
		mu.Lock()
		calls = append(calls, callRec{zone: zone, auth: r.Header.Get("Authorization"), files: body.Files})
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	p := NewCloudflarePurger(CloudflareConfig{
		Enabled:  true,
		APIToken: "secret-cf-token",
		ZoneID:   "z-main",
		Scheme:   "https",
		Debounce: 20 * time.Millisecond,
		APIBase:  srv.URL,
	}, srv.Client())

	ctx, cancel := context.WithCancel(context.Background())
	stop := p.Start(ctx)

	batch := make([]string, 0, 40)
	for i := 0; i < 35; i++ {
		batch = append(batch, fmt.Sprintf("https://shop.example.com/p/%02d", i))
	}
	batch = append(batch, "https://shop.example.com/p/00", "https://shop.example.com/p/01")
	p.Enqueue(batch...)

	time.Sleep(500 * time.Millisecond)
	cancel()
	stop()

	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 2 {
		t.Fatalf("期望拆成 2 批（30 + 5），实际 %d 批: %+v", len(calls), calls)
	}
	totalFiles := 0
	for _, c := range calls {
		if c.zone != "z-main" || c.auth != "Bearer secret-cf-token" {
			t.Fatalf("请求头或 Zone 不符: %+v", c)
		}
		if len(c.files) > cloudflareMaxFilesPerCall {
			t.Fatalf("单批超出 30 URL 上限: %d", len(c.files))
		}
		totalFiles += len(c.files)
	}
	if totalFiles != 35 {
		t.Fatalf("去重后应恰好刷新 35 个 URL，实际 %d", totalFiles)
	}
}

func TestCloudflarePurgerDisabledIsNoop(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := NewCloudflarePurger(CloudflareConfig{Enabled: false, APIBase: srv.URL}, srv.Client())
	if p.Enabled() {
		t.Fatal("未启用时 Enabled() 必须为 false")
	}
	stop := p.Start(context.Background())
	p.Enqueue("https://shop.example.com/")
	p.Flush(context.Background())
	stop()
	if called {
		t.Fatal("未启用时绝不该发出外部 HTTP 请求")
	}
}

func TestCloudflarePurgerHotReconfigure(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	p := NewCloudflarePurger(CloudflareConfig{Enabled: false, APIBase: srv.URL}, srv.Client())
	ctx, cancel := context.WithCancel(context.Background())
	stop := p.Start(ctx)

	// 初始关闭：入队不触发请求。
	p.Enqueue("https://shop.example.com/p/1")
	time.Sleep(60 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("关闭状态不应发请求，实际 %d", hits.Load())
	}

	// 运行期热开启：无需重启协程即可生效。
	p.Reconfigure(CloudflareConfig{
		Enabled:  true,
		APIToken: "live-tok",
		ZoneID:   "z-live",
		Scheme:   "https",
		Debounce: 20 * time.Millisecond,
		APIBase:  srv.URL,
	})
	p.Enqueue("https://shop.example.com/p/2")
	time.Sleep(120 * time.Millisecond)
	cancel()
	stop()

	if hits.Load() != 1 {
		t.Fatalf("热开启后期望发出 1 次刷新请求，实际 %d", hits.Load())
	}
}

func TestPurgeRequiresSuccessAcknowledgement(t *testing.T) {
	for _, tc := range []struct {
		code int
		raw  string
		ok   bool
	}{
		{200, `{"success":true}`, true},
		{202, `{"success":true,"result":{"id":"1"}}`, true},
		{200, `{"success":false,"errors":["private-raw"]}`, false},
		{200, `{}`, false},
		{204, "", false},
		{200, "private-raw", false},
		{200, `{"success":true}` + strings.Repeat(" ", 64<<10), false},
		{429, `{"success":true}`, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.code)
			if _, err := io.WriteString(w, tc.raw); err != nil {
				t.Error(err)
			}
		}))
		p := &CloudflarePurger{client: srv.Client()}
		status, err := p.requestPurge(t.Context(), srv.URL, "private-token", []byte("{}"))
		srv.Close()
		if status != tc.code || (err == nil) != tc.ok || (err != nil && strings.Contains(err.Error(), "private-")) {
			t.Fatalf("状态 %d，刷新回执判定错误 %v", status, err)
		}
	}
}
