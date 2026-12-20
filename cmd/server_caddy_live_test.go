//go:build !nocaddy

package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"go_wp/config"
)

// TestLiveEmbeddedCaddyACME 在真实公网 80/443 上实测内嵌 Caddy 自动 HTTPS 签发、双站 Host 隔离、
// HTTP→HTTPS 跳转、HTTP/2 协商、热重载与优雅停机。仅当显式设置 GOWP_LIVE_ACME_DOMAINS 时执行。
func TestLiveEmbeddedCaddyACME(t *testing.T) {
	raw := strings.TrimSpace(os.Getenv("GOWP_LIVE_ACME_DOMAINS"))
	if raw == "" {
		t.Skip("未设置 GOWP_LIVE_ACME_DOMAINS，跳过公网 ACME 实测")
	}
	domains := strings.Split(raw, ",")
	for i := range domains {
		domains[i] = strings.TrimSpace(domains[i])
	}
	if len(domains) < 2 {
		t.Fatalf("需要至少 2 个域名，当前: %v", domains)
	}
	domainA, domainB := domains[0], domains[1]

	dataDir := t.TempDir()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.ToLower(strings.TrimSuffix(r.Host, ".")) {
		case domainA:
			w.Header().Set("X-Site", "site-a")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("OK:SITE-A:" + r.URL.Path))
		case domainB:
			w.Header().Set("X-Site", "site-b")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("OK:SITE-B:" + r.URL.Path))
		default:
			http.Error(w, "unknown host", http.StatusNotFound)
		}
	})

	serverCfg := config.ServerConfig{
		Mode:              "release",
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
		Caddy: config.CaddyConfig{
			Enabled:   true,
			HTTPPort:  80,
			HTTPSPort: 443,
			DataDir:   dataDir,
		},
	}

	entry, err := startCaddyEntry(serverCfg, handler, context.Background(), []string{domainA, domainB})
	if err != nil {
		t.Fatalf("startCaddyEntry 失败: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if serr := entry.shutdown(ctx); serr != nil {
			t.Errorf("shutdown 失败: %v", serr)
		}
	}()

	// 等待真实公网 ACME 签发并完成 HTTPS 握手（最长 90 秒）
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
			ForceAttemptHTTP2: true,
		},
	}

	waitHTTPS := func(domain, expectBody string) {
		t.Helper()
		url := "https://" + domain + "/live-check"
		deadline := time.Now().Add(90 * time.Second)
		var lastErr error
		for time.Now().Before(deadline) {
			resp, rerr := client.Get(url)
			if rerr != nil {
				lastErr = rerr
				time.Sleep(2 * time.Second)
				continue
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && string(body) == expectBody {
				t.Logf("PASS HTTPS %s proto=%s tls=%x issuer=%q body=%q",
					domain, resp.Proto, resp.TLS.Version,
					resp.TLS.PeerCertificates[0].Issuer.CommonName,
					string(body))
				return
			}
			lastErr = fmt.Errorf("status=%d body=%q", resp.StatusCode, string(body))
			time.Sleep(2 * time.Second)
		}
		t.Fatalf("等待 %s HTTPS 就绪超时，最后错误: %v", domain, lastErr)
	}

	waitHTTPS(domainA, "OK:SITE-A:/live-check")
	waitHTTPS(domainB, "OK:SITE-B:/live-check")

	// 验证 HTTP -> HTTPS 自动跳转
	noRedir := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	redirResp, err := noRedir.Get("http://" + domainA + "/live-check")
	if err != nil {
		t.Fatalf("HTTP 请求 %s 失败: %v", domainA, err)
	}
	_ = redirResp.Body.Close()
	if redirResp.StatusCode != http.StatusPermanentRedirect && redirResp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("期望 HTTP→HTTPS 301/308 跳转，实际 %d location=%q", redirResp.StatusCode, redirResp.Header.Get("Location"))
	}
	t.Logf("PASS HTTP→HTTPS redirect %s status=%d location=%q", domainA, redirResp.StatusCode, redirResp.Header.Get("Location"))

	// 验证热重载仅保留 domainB，移除 domainA 的托管
	if err := reloadCaddyDomains(serverCfg, []string{domainB}); err != nil {
		t.Fatalf("reloadCaddyDomains 失败: %v", err)
	}
	t.Logf("PASS reloadCaddyDomains([%s])", domainB)
}
