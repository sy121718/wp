package config

import (
	"strings"
	"testing"
)

func TestLoadBytesRejectsTrailingYAMLDocument(t *testing.T) {
	raw := []byte("server:\n  port: 8080\n---\nserver:\n  port: 9090\n")
	if _, err := LoadBytes(raw); err == nil || !strings.Contains(err.Error(), "单个 YAML 文档") {
		t.Fatalf("多文档 YAML 应被拒绝，实际 err=%v", err)
	}
}

func TestLoadBytesRejectsEnabledResolver(t *testing.T) {
	raw := []byte("database:\n  resolver:\n    enabled: true\n")
	if _, err := LoadBytes(raw); err == nil || !strings.Contains(err.Error(), "database.resolver.enabled") {
		t.Fatalf("未接线的 database.resolver.enabled 应被拒绝，实际 err=%v", err)
	}
}

func TestLoadBytesPreservesExplicitZeroQueueRedisDB(t *testing.T) {
	raw := []byte("redis:\n  host: 127.0.0.1\n  port: 6379\n  db: 3\nqueue:\n  redis:\n    db: 0\n")
	cfg, err := LoadBytes(raw)
	if err != nil {
		t.Fatalf("解析配置失败: %v", err)
	}
	if cfg.Redis.DB != 3 {
		t.Fatalf("主 redis.db 应为 3，实际 %d", cfg.Redis.DB)
	}
	if cfg.Queue.Redis.DB != 0 {
		t.Fatalf("显式设置的 queue.redis.db=0 不得被主 redis.db 覆盖，实际 %d", cfg.Queue.Redis.DB)
	}

	rawInherit := []byte("redis:\n  host: 127.0.0.1\n  port: 6379\n  db: 3\nqueue:\n  enabled: true\n")
	cfgInherit, err := LoadBytes(rawInherit)
	if err != nil {
		t.Fatalf("解析继承配置失败: %v", err)
	}
	if cfgInherit.Queue.Redis.DB != 3 {
		t.Fatalf("未设置 queue.redis.db 时应继承主 redis.db=3，实际 %d", cfgInherit.Queue.Redis.DB)
	}
}
