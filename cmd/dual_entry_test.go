package main

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"go_wp/config"
)

func TestListenAddrPolicy(t *testing.T) {
	const local, public = "127.0.0.1:8080", ":8080"
	for _, tc := range []struct {
		mode, env   string
		allowPublic bool
		want        string
	}{
		{"debug", "", false, local},
		{"test", "", false, local},
		{" Debug ", "production", false, local},
		{"debug", "", true, public},
		{"test", "local", true, public},
		{"release", "", false, public},
		{"release", "production", false, public},
		{"release", "dev", false, local},
		{"release", "development", false, local},
		{"release", "test", false, local},
		{"release", "local", false, local},
		{"release", "dev", true, public},
	} {
		t.Setenv("GOWP_ENV", tc.env)
		cfg := config.ServerConfig{Mode: tc.mode, Port: 8080, DebugAllowPublic: tc.allowPublic}
		if got := listenAddr(cfg); got != tc.want {
			t.Errorf("mode=%q GOWP_ENV=%q debug_allow_public=%v：监听 %s，期望 %s", tc.mode, tc.env, tc.allowPublic, got, tc.want)
		}
	}
}

func TestDualWebEntryParityAndShutdown(t *testing.T) {
	t.Setenv("GOWP_ENV", "")
	handler := func(prefix string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Entry-Test", r.Host)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(prefix + ":" + r.URL.Path))
		})
	}

	start := func(t *testing.T, cfg config.ServerConfig, prefix string) *webEntry {
		t.Helper()
		entry, err := startWebEntry(cfg, handler(prefix), context.Background(), nil)
		if err != nil {
			t.Fatalf("启动入口失败 (caddy=%v): %v", cfg.Caddy.Enabled, err)
		}
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := entry.shutdown(ctx); err != nil {
				t.Errorf("清理入口 %s 失败: %v", entry.addr, err)
			}
		})
		if host, _, err := net.SplitHostPort(entry.addr); err != nil || host != "127.0.0.1" {
			t.Fatalf("调试入口须绑定回环地址，得到 %q：%v", entry.addr, err)
		}
		return entry
	}
	stop := func(t *testing.T, entry *webEntry) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := entry.shutdown(ctx); err != nil {
			t.Fatalf("关闭入口 %s 失败: %v", entry.addr, err)
		}
	}
	serverConfig := func(useCaddy bool, port int) config.ServerConfig {
		return config.ServerConfig{
			Mode:              "debug",
			Port:              port,
			ReadHeaderTimeout: 3 * time.Second,
			IdleTimeout:       10 * time.Second,
			Caddy:             config.CaddyConfig{Enabled: useCaddy},
		}
	}
	runEntry := func(t *testing.T, useCaddy bool, port int) {
		t.Helper()
		entry := start(t, serverConfig(useCaddy, port), "hello")
		waitClosed := probeEntry(t, entry.addr, "/health", "hello:/health")
		stop(t, entry)
		waitClosed()
	}

	t.Run("native", func(t *testing.T) {
		runEntry(t, false, 0)
	})
	if config.CaddyBuiltIn {
		t.Run("caddy", func(t *testing.T) {
			runEntry(t, true, 18089)
		})
		t.Run("caddy_reload_and_restart_isolated", func(t *testing.T) {
			cfg := serverConfig(true, 18090)
			e1 := start(t, cfg, "h1")
			waitReloadClose := probeEntry(t, e1.addr, "/probe", "h1:/probe")
			if rerr := reloadCaddyDomains(cfg, nil); rerr != nil {
				t.Fatalf("reloadCaddyDomains failed: %v", rerr)
			}
			waitReloadClose()
			waitRestartClose := probeEntry(t, e1.addr, "/probe", "h1:/probe")
			stop(t, e1)
			waitRestartClose()
			// 重复调用 shutdown 应保持幂等。
			stop(t, e1)

			e2 := start(t, cfg, "h2")
			waitFinalClose := probeEntry(t, e2.addr, "/probe", "h2:/probe")
			stop(t, e2)
			waitFinalClose()
		})
	}
}

// probeEntry 每代只发一次请求。Caddy 重载返回时旧服务可能仍在退出，
// 等旧服务关闭空闲连接，再验证接替它的监听器，避免复用上一代连接。
func probeEntry(t *testing.T, addr, path, want string) func() {
	t.Helper()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := req.Write(conn); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, req)
	if err != nil {
		t.Fatalf("GET %s%s 失败: %v", addr, path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || string(body) != want {
		t.Fatalf("GET %s%s 返回 %d %q，期望 200 %q，读取错误 %v", addr, path, resp.StatusCode, body, want, err)
	}
	if got := resp.Header.Get("X-Entry-Test"); got != addr {
		t.Fatalf("Host 不匹配，实际 %q，期望 %q", got, addr)
	}
	return func() {
		t.Helper()
		if _, err := reader.ReadByte(); err != io.EOF {
			t.Fatalf("旧入口 %s 未正常关闭空闲连接: %v", addr, err)
		}
	}
}
