package main

import (
	"testing"

	"go_wp/config"
)

func TestValidateReleaseSecretsRejectsWeakOrMissingAppSecret(t *testing.T) {
	release := func(secret string) *config.Config {
		return &config.Config{Server: config.ServerConfig{Mode: "release"}, App: config.AppConfig{Secret: secret}}
	}
	for _, bad := range []string{"", "short", "gowp-mock-local", "change-me", "your-secret-key-change-this", "0123456789abcdef0123456789abcdef"} {
		if err := validateReleaseSecrets(release(bad)); err == nil {
			t.Errorf("release 模式下弱/空 app.secret %q 必须拒绝启动", bad)
		}
	}
	strong := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0"
	if err := validateReleaseSecrets(release(strong)); err != nil {
		t.Fatalf("release 模式下强 app.secret 不应被拒绝: %v", err)
	}
	debug := &config.Config{Server: config.ServerConfig{Mode: "debug"}, App: config.AppConfig{Secret: ""}}
	if err := validateReleaseSecrets(debug); err != nil {
		t.Fatalf("非 release 模式不应阻塞启动: %v", err)
	}
}
