package config

import (
	"strings"
	"testing"
)

func TestCaddyConfigDefaultsAndValidation(t *testing.T) {
	t.Run("omitted enabled follows build tag", func(t *testing.T) {
		cfg, err := LoadBytes([]byte("server:\n  mode: debug\n  port: 8080\n"))
		if err != nil {
			t.Fatalf("LoadBytes failed: %v", err)
		}
		if cfg.Server.Caddy.Enabled != CaddyBuiltIn {
			t.Fatalf("got Enabled=%v, want %v (CaddyBuiltIn)", cfg.Server.Caddy.Enabled, CaddyBuiltIn)
		}
		if cfg.Server.Caddy.Explicit {
			t.Fatalf("expected Explicit=false when omitted")
		}
		if cfg.Server.Caddy.HTTPPort != 80 || cfg.Server.Caddy.HTTPSPort != 443 {
			t.Fatalf("unexpected default ports: http=%d https=%d", cfg.Server.Caddy.HTTPPort, cfg.Server.Caddy.HTTPSPort)
		}
	})

	t.Run("explicit false disables caddy in all builds", func(t *testing.T) {
		cfg, err := LoadBytes([]byte("server:\n  mode: debug\n  caddy:\n    enabled: false\n"))
		if err != nil {
			t.Fatalf("LoadBytes failed: %v", err)
		}
		if cfg.Server.Caddy.Enabled {
			t.Fatalf("expected Enabled=false")
		}
		if !cfg.Server.Caddy.Explicit {
			t.Fatalf("expected Explicit=true")
		}
	})

	t.Run("env override enabled=false works", func(t *testing.T) {
		t.Setenv("GOWP_SERVER_CADDY_ENABLED", "false")
		t.Setenv("GOWP_SERVER_CADDY_HTTP_PORT", "8088")
		t.Setenv("GOWP_SERVER_CADDY_HTTPS_PORT", "8443")
		cfg, err := LoadBytes([]byte("server:\n  mode: debug\n"))
		if err != nil {
			t.Fatalf("LoadBytes failed: %v", err)
		}
		if cfg.Server.Caddy.Enabled {
			t.Fatalf("expected Enabled=false from env override")
		}
		if cfg.Server.Caddy.HTTPPort != 8088 || cfg.Server.Caddy.HTTPSPort != 8443 {
			t.Fatalf("unexpected ports from env: %d / %d", cfg.Server.Caddy.HTTPPort, cfg.Server.Caddy.HTTPSPort)
		}
	})

	t.Run("unknown caddy key fails strictly", func(t *testing.T) {
		_, err := LoadBytes([]byte("server:\n  caddy:\n    bogus: true\n"))
		if err == nil || !strings.Contains(err.Error(), "server.caddy.bogus") {
			t.Fatalf("expected unknown key error mentioning server.caddy.bogus, got %v", err)
		}
	})

	if CaddyBuiltIn {
		t.Run("release caddy rejects explicit site_https=false", func(t *testing.T) {
			yaml := "server:\n  mode: release\n  site_https: false\n  caddy:\n    enabled: true\ndatabase:\n  require_rls_role: true\n"
			_, err := LoadBytes([]byte(yaml))
			if err == nil || !strings.Contains(err.Error(), "site_https") {
				t.Fatalf("expected site_https conflict error, got %v", err)
			}
		})

		t.Run("release caddy rejects equal ports", func(t *testing.T) {
			yaml := "server:\n  mode: release\n  site_https: true\n  caddy:\n    enabled: true\n    http_port: 8443\n    https_port: 8443\ndatabase:\n  require_rls_role: true\n"
			_, err := LoadBytes([]byte(yaml))
			if err == nil || !strings.Contains(err.Error(), "不能相同") {
				t.Fatalf("expected equal ports error, got %v", err)
			}
		})
	} else {
		t.Run("nocaddy build rejects explicit caddy.enabled=true", func(t *testing.T) {
			yaml := "server:\n  mode: debug\n  caddy:\n    enabled: true\n"
			_, err := LoadBytes([]byte(yaml))
			if err == nil || !strings.Contains(err.Error(), "nocaddy") {
				t.Fatalf("expected nocaddy error, got %v", err)
			}
		})
	}
}
