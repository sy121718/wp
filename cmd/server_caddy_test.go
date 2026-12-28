//go:build !nocaddy

package main

import (
	"strings"
	"testing"

	"go_wp/config"
	json "go_wp/pkg/jsonx"
)

func TestBuildCaddyConfigIncludesACMEEmail(t *testing.T) {
	dir := t.TempDir()
	cfg, _, err := buildCaddyConfig(config.ServerConfig{
		Mode: "release",
		Caddy: config.CaddyConfig{
			Enabled:   true,
			HTTPPort:  80,
			HTTPSPort: 443,
			DataDir:   dir,
			Email:     "ops@example.com",
		},
	}, []string{"shop.example.com"}, 1)
	if err != nil {
		t.Fatalf("buildCaddyConfig failed: %v", err)
	}
	tlsRaw, ok := cfg.AppsRaw["tls"]
	if !ok {
		t.Fatalf("expected apps.tls when Caddy.Email is set")
	}
	if !strings.Contains(string(tlsRaw), `"ops@example.com"`) {
		t.Fatalf("expected ACME email in apps.tls, got %s", string(tlsRaw))
	}
	var parsed map[string]any
	if err := json.Unmarshal(tlsRaw, &parsed); err != nil {
		t.Fatalf("invalid tls json: %v", err)
	}
}
