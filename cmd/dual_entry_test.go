package main

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"go_wp/config"
)

func TestDualWebEntryParityAndShutdown(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Entry-Test", r.Host)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello:" + r.URL.Path))
	})

	runEntry := func(t *testing.T, useCaddy bool, port int) {
		t.Helper()
		cfg := config.ServerConfig{
			Mode:              "debug",
			Port:              port,
			ReadHeaderTimeout: 3 * time.Second,
			IdleTimeout:       10 * time.Second,
			Caddy: config.CaddyConfig{
				Enabled: useCaddy,
			},
		}
		entry, err := startWebEntry(cfg, handler, context.Background(), nil)
		if err != nil {
			t.Fatalf("startWebEntry(useCaddy=%v) failed: %v", useCaddy, err)
		}
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if serr := entry.shutdown(ctx); serr != nil {
				t.Errorf("shutdown(useCaddy=%v) error: %v", useCaddy, serr)
			}
		}()

		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://" + entry.addr + "/health")
		if err != nil {
			t.Fatalf("GET failed (useCaddy=%v): %v", useCaddy, err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || string(body) != "hello:/health" {
			t.Fatalf("unexpected response (useCaddy=%v): %d %q", useCaddy, resp.StatusCode, string(body))
		}
		if got := resp.Header.Get("X-Entry-Test"); got != entry.addr {
			t.Fatalf("Host header mismatch (useCaddy=%v): got %q want %q", useCaddy, got, entry.addr)
		}
	}

	t.Run("native", func(t *testing.T) {
		runEntry(t, false, 0)
	})
	if config.CaddyBuiltIn {
		t.Run("caddy", func(t *testing.T) {
			runEntry(t, true, 18089)
		})
		t.Run("caddy_reload_and_restart_isolated", func(t *testing.T) {
			cfg := config.ServerConfig{
				Mode:              "debug",
				Port:              18090,
				ReadHeaderTimeout: 3 * time.Second,
				IdleTimeout:       10 * time.Second,
				Caddy: config.CaddyConfig{
					Enabled: true,
				},
			}
			h1 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("h1:" + r.URL.Path))
			})
			e1, err := startWebEntry(cfg, h1, context.Background(), nil)
			if err != nil {
				t.Fatalf("first startWebEntry(caddy) failed: %v", err)
			}
			client := &http.Client{Timeout: 3 * time.Second}
			checkBody := func(addr, want string) {
				t.Helper()
				resp, gerr := client.Get("http://" + addr + "/probe")
				if gerr != nil {
					t.Fatalf("GET %s failed: %v", addr, gerr)
				}
				defer func() { _ = resp.Body.Close() }()
				b, _ := io.ReadAll(resp.Body)
				if resp.StatusCode != http.StatusOK || string(b) != want {
					t.Fatalf("unexpected response: %d %q, want %q", resp.StatusCode, string(b), want)
				}
			}
			checkBody(e1.addr, "h1:/probe")
			if rerr := reloadCaddyDomains(cfg, nil); rerr != nil {
				t.Fatalf("reloadCaddyDomains failed: %v", rerr)
			}
			checkBody(e1.addr, "h1:/probe")
			if serr := e1.shutdown(context.Background()); serr != nil {
				t.Fatalf("first shutdown failed: %v", serr)
			}
			// 重复调用 shutdown 应保持幂等。
			if serr := e1.shutdown(context.Background()); serr != nil {
				t.Fatalf("second shutdown should be idempotent, got: %v", serr)
			}

			h2 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("h2:" + r.URL.Path))
			})
			e2, err := startWebEntry(cfg, h2, context.Background(), nil)
			if err != nil {
				t.Fatalf("second startWebEntry(caddy) failed: %v", err)
			}
			defer func() {
				if serr := e2.shutdown(context.Background()); serr != nil {
					t.Errorf("second shutdown failed: %v", serr)
				}
			}()
			checkBody(e2.addr, "h2:/probe")
		})
	}
}
