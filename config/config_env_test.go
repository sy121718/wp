package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/database"
)

const envTestYAML = `database:
  host: 127.0.0.1
  port: 5432
  user: file_user
  password: file_pw
  dbname: file_db
`

func isolateEnvOverrides(t *testing.T, keep ...string) {
	t.Helper()

	kept := make(map[string]struct{}, len(keep))
	for _, name := range keep {
		kept[name] = struct{}{}
	}
	for _, key := range envBindableKeys() {
		envName := "GOWP_" + key
		if _, ok := kept[envName]; ok {
			continue
		}
		t.Setenv(envName, "")
	}
}

// loadBytesForTest 直接解析 YAML 字节，调用方需先用 isolateEnvOverrides 隔离环境变量再设置目标键。
func loadBytesForTest(t *testing.T, yamlText string) *Config {
	t.Helper()

	cfg, err := LoadBytes([]byte(yamlText))
	if err != nil {
		t.Fatalf("解析配置失败: %v", err)
	}
	return cfg
}

func hasBindableKey(keys []string, want string) bool {
	for _, key := range keys {
		if key == want {
			return true
		}
	}
	return false
}

func loadOverrideForTest(t *testing.T) database.Config {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(envTestYAML), 0o600); err != nil {
		t.Fatalf("写入临时配置失败: %v", err)
	}

	ResetForTest()
	t.Cleanup(ResetForTest)
	if err := Init(path); err != nil {
		t.Fatalf("初始化配置失败: %v", err)
	}

	snap, err := Current()
	if err != nil {
		t.Fatalf("取配置快照失败: %v", err)
	}
	return snap.Database
}

func TestEnvOverrideAppliesOnUnmarshalPath(t *testing.T) {
	isolateEnvOverrides(t, "GOWP_DATABASE_DBNAME", "GOWP_DATABASE_PASSWORD")
	t.Setenv("GOWP_DATABASE_DBNAME", "env_db")
	t.Setenv("GOWP_DATABASE_PASSWORD", "env_pw")

	got := loadOverrideForTest(t)

	if got.DBName != "env_db" {
		t.Errorf("database.dbname 未被环境变量覆盖：期望 env_db，实际 %q", got.DBName)
	}
	if got.Password != "env_pw" {
		t.Errorf("database.password 未被环境变量覆盖：期望 env_pw，实际 %q", got.Password)
	}

	if got.Host != "127.0.0.1" {
		t.Errorf("database.host 应保持配置文件值，实际 %q", got.Host)
	}
	if got.User != "file_user" {
		t.Errorf("database.user 应保持配置文件值，实际 %q", got.User)
	}
	if got.Port != 5432 {
		t.Errorf("database.port 应保持配置文件值 5432，实际 %d", got.Port)
	}
}

func TestEnvOverrideIgnoresEmptyValue(t *testing.T) {
	isolateEnvOverrides(t, "GOWP_DATABASE_DBNAME")
	t.Setenv("GOWP_DATABASE_DBNAME", "   ")

	got := loadOverrideForTest(t)

	if got.DBName != "file_db" {
		t.Errorf("空环境变量不应覆盖配置：期望 file_db，实际 %q", got.DBName)
	}
}

func TestEnvOverrideAppliesToRedisSection(t *testing.T) {
	isolateEnvOverrides(t, "GOWP_REDIS_HOST", "GOWP_REDIS_DB")
	t.Setenv("GOWP_REDIS_HOST", "redis.internal")
	t.Setenv("GOWP_REDIS_DB", "3")

	ResetForTest()
	t.Cleanup(ResetForTest)

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	const yamlText = `redis:
  host: 127.0.0.1
  port: 6379
  enabled: true
  db: 0
`
	if err := os.WriteFile(path, []byte(yamlText), 0o600); err != nil {
		t.Fatalf("写入临时配置失败: %v", err)
	}
	if err := Init(path); err != nil {
		t.Fatalf("初始化配置失败: %v", err)
	}

	snap, err := Current()
	if err != nil {
		t.Fatalf("取配置快照失败: %v", err)
	}

	if snap.Redis.Host != "redis.internal" {
		t.Errorf("redis.host 未被覆盖：实际 %q", snap.Redis.Host)
	}
	if snap.Redis.DB != 3 {
		t.Errorf("redis.db 未被覆盖：期望 3，实际 %d", snap.Redis.DB)
	}
	if snap.Redis.Port != 6379 || !snap.Redis.Enabled {
		t.Errorf("未覆盖字段被破坏：port=%d enabled=%v", snap.Redis.Port, snap.Redis.Enabled)
	}
}

const envReflectYAML = `server:
  mode: release
  port: 8080
database:
  require_rls_role: true
log:
  level: info
upload:
  base_url: https://file.example/media
  max_size: 10MB
`

func TestEnvOverrideServerPortFromReflection(t *testing.T) {
	isolateEnvOverrides(t)
	t.Setenv("GOWP_SERVER_PORT", "9123")

	cfg := loadBytesForTest(t, envReflectYAML)

	if cfg.Server.Port != 9123 {
		t.Errorf("server.port 未被 GOWP_SERVER_PORT 覆盖：期望 9123，实际 %d", cfg.Server.Port)
	}
}

func TestEnvOverrideLogLevelFromReflection(t *testing.T) {
	isolateEnvOverrides(t)
	t.Setenv("GOWP_LOG_LEVEL", "debug")

	cfg := loadBytesForTest(t, envReflectYAML)

	if cfg.Log.Level != "debug" {
		t.Errorf("log.level 未被 GOWP_LOG_LEVEL 覆盖：期望 debug，实际 %q", cfg.Log.Level)
	}
}

func TestEnvOverrideUploadBaseURLFromReflection(t *testing.T) {
	isolateEnvOverrides(t)
	t.Setenv("GOWP_UPLOAD_BASE_URL", "https://cdn.example/media")

	cfg := loadBytesForTest(t, envReflectYAML)

	if cfg.Upload.BaseURL != "https://cdn.example/media" {
		t.Errorf("upload.base_url 未被 GOWP_UPLOAD_BASE_URL 覆盖：实际 %q", cfg.Upload.BaseURL)
	}
}

func TestEnvOverrideServerCORSAllowedOriginsSplits(t *testing.T) {
	isolateEnvOverrides(t)
	t.Setenv("GOWP_SERVER_CORS_ALLOWED_ORIGINS", "https://a.example, https://b.example , , ")

	cfg := loadBytesForTest(t, envReflectYAML)

	want := []string{"https://a.example", "https://b.example"}
	got := cfg.Server.CORSAllowedOrigins
	if len(got) != len(want) {
		t.Fatalf("server.cors_allowed_origins 切分结果不符：期望 %v，实际 %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("server.cors_allowed_origins 第 %d 项不符：期望 %q，实际 %q（全量 %v）", i, want[i], got[i], got)
		}
	}
}

func TestEnvOverrideEmptyValueKeepsFileValue(t *testing.T) {
	isolateEnvOverrides(t)
	t.Setenv("GOWP_SERVER_MODE", "")

	cfg := loadBytesForTest(t, envReflectYAML)

	if cfg.Server.Mode != "release" {
		t.Errorf("空环境变量不应覆盖配置文件值：期望 release，实际 %q", cfg.Server.Mode)
	}
}

func TestEnvOverrideInvalidValueReportsEnvName(t *testing.T) {
	isolateEnvOverrides(t)
	t.Setenv("GOWP_SERVER_PORT", "abc")

	_, err := LoadBytes([]byte(envReflectYAML))
	if err == nil {
		t.Fatal("非法环境变量值应返回错误")
	}
	if !strings.Contains(err.Error(), "GOWP_SERVER_PORT") {
		t.Errorf("错误消息应包含环境变量名 GOWP_SERVER_PORT，实际：%v", err)
	}
}

func TestEnvOverridePointerAndNestedFields(t *testing.T) {
	isolateEnvOverrides(t)
	t.Setenv("GOWP_SERVER_RATE_LIMIT_ENABLED", "false")
	t.Setenv("GOWP_LOG_CAPTURE_SQL", "true")
	t.Setenv("GOWP_QUEUE_POSTGRES_LEASE_SECONDS", "45")

	cfg := loadBytesForTest(t, envReflectYAML)

	if cfg.Server.RateLimitEnabled {
		t.Error("指针字段覆盖失效：server.rate_limit_enabled 期望 false")
	}
	if !cfg.Log.Capture.SQL || !cfg.Database.CaptureSQL {
		t.Errorf("嵌套字段覆盖失效：log.capture.sql 期望 true，Log.Capture.SQL=%v Database.CaptureSQL=%v",
			cfg.Log.Capture.SQL, cfg.Database.CaptureSQL)
	}
	if cfg.Queue.Postgres.LeaseSeconds != 45 {
		t.Errorf("外部包嵌套结构覆盖失效：queue.postgres.lease_seconds 期望 45，实际 %d", cfg.Queue.Postgres.LeaseSeconds)
	}
}

func TestEnvBindableKeysCoverNestedSections(t *testing.T) {
	keys := envBindableKeys()
	t.Logf("envBindableKeys 共 %d 条，前 10 条：%v", len(keys), keys[:min(10, len(keys))])
	if len(keys) < 60 {
		t.Fatalf("反射生成的覆盖键过少：%d，前 10 条 %v", len(keys), keys[:min(10, len(keys))])
	}

	for _, want := range []string{
		"SERVER_PORT",
		"SERVER_MODE",
		"SERVER_CORS_ALLOWED_ORIGINS",
		"LOG_LEVEL",
		"LOG_CAPTURE_SQL",
		"UPLOAD_BASE_URL",
		"UPLOAD_ALLOWED_EXTENSIONS",
		"DATABASE_RESOLVER_POLICY",
		"QUEUE_POSTGRES_LEASE_SECONDS",
		"AUTH_SESSION_SECRET",
		"CART_COOKIE_SECRET",
		"DIAGNOSTICS_FLIGHT_RECORDER_ENABLED",
	} {
		if !hasBindableKey(keys, want) {
			t.Errorf("覆盖键清单缺少 %q", want)
		}
	}

	for _, key := range keys {
		if strings.HasPrefix(key, "GOWP_") {
			t.Errorf("覆盖键不应带 GOWP_ 前缀：%q", key)
		}
		if key != strings.ToUpper(key) {
			t.Errorf("覆盖键应为大写下划线形式：%q", key)
		}
	}
}
