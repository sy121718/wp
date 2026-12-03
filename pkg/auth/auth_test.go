package auth

import (
	"context"
	"encoding/hex"
	"testing"
	"time"

	"go_wp/pkg/cache"
	"go_wp/pkg/enums"

	"github.com/alicebob/miniredis/v2"
	"github.com/spf13/viper"
)

func TestWeakSessionSecret(t *testing.T) {
	cases := []struct {
		secret string
		want   bool
	}{
		{"", true},
		{"gosky-dev-session-secret-change-me-in-production", true},
		{"your-session-secret-key-change-this", true},
		{"your-secret-key", true},
		{"a-strong-random-secret-9f3b2c1d", false},
	}
	for _, c := range cases {
		if got := weakSessionSecret(c.secret, false); got != c.want {
			t.Fatalf("weakSessionSecret(%q, false) = %v, want %v", c.secret, got, c.want)
		}
	}
	if !weakSessionSecret("short", true) {
		t.Fatal("release 模式下短密钥应判弱")
	}
}

func TestSessionKeyDerivation(t *testing.T) {
	if got := sessionKey(42); got != "user:session:42" {
		t.Fatalf("sessionKey 派生失败: %q", got)
	}
	if got := blockedKey(42); got != "user:blocked:42" {
		t.Fatalf("blockedKey 派生失败: %q", got)
	}
	if got := onlineKey(42); got != "online:42" {
		t.Fatalf("onlineKey 派生失败: %q", got)
	}
}

func TestNewSessionID(t *testing.T) {
	id, err := NewSessionID()
	if err != nil {
		t.Fatalf("NewSessionID 失败: %v", err)
	}
	if len(id) != 32 {
		t.Fatalf("会话 ID 长度应为 32，got %d", len(id))
	}
	if _, err := hex.DecodeString(id); err != nil {
		t.Fatalf("会话 ID 应为 hex 编码: %v", err)
	}

	id2, _ := NewSessionID()
	if id == id2 {
		t.Fatal("连续生成的会话 ID 不应相同")
	}
}

func TestVerifyCookieSessionFastPathAndFallback(t *testing.T) {
	srv := miniredis.RunT(t)
	cfg := viper.New()
	cfg.Set("redis.addrs", []string{srv.Addr()})
	if err := cache.Init(cfg); err != nil {
		t.Fatalf("cache.Init: %v", err)
	}
	t.Cleanup(func() { _ = cache.Close() })

	ctx := context.Background()
	sid, _ := NewSessionID()
	if err := SaveUserSession(ctx, &UserSession{
		ID: 99, SessionID: sid, Username: "alice",
	}, time.Hour); err != nil {
		t.Fatalf("SaveUserSession: %v", err)
	}

	// 1) 单次 MGet 快路径（携带 UserID）。
	got, failKey, err := VerifyCookieSession(ctx, &CookieSession{SessionID: sid, UserID: 99})
	if err != nil || failKey != "" || got == nil || got.Username != "alice" {
		t.Fatalf("快路径校验异常: got=%+v failKey=%q err=%v", got, failKey, err)
	}

	// 2) UserID 与服务端索引不匹配时立即拒绝。
	if _, fk, _ := VerifyCookieSession(ctx, &CookieSession{SessionID: sid, UserID: 100}); fk != enums.ErrSessionExpired {
		t.Fatalf("UserID 不匹配应返回 ErrSessionExpired, got=%q", fk)
	}

	// 3) 旧 Cookie 未携带 UserID（0）兼容路径。
	gotLegacy, fkLegacy, err := VerifyCookieSession(ctx, &CookieSession{SessionID: sid})
	if err != nil || fkLegacy != "" || gotLegacy == nil || gotLegacy.ID != 99 {
		t.Fatalf("旧 Cookie 兼容路径异常: got=%+v fk=%q err=%v", gotLegacy, fkLegacy, err)
	}

	// 4) 封禁踢下线（blockedAt > issuedAt）。
	if err := BlockUser(ctx, 99, time.Now().Add(10*time.Second)); err != nil {
		t.Fatalf("BlockUser: %v", err)
	}
	if _, fkBlocked, _ := VerifyCookieSession(ctx, &CookieSession{SessionID: sid, UserID: 99}); fkBlocked != enums.ErrForcedLogout {
		t.Fatalf("封禁后应返回 ErrForcedLogout, got=%q", fkBlocked)
	}
}
