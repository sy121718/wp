package support

import (
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

func NewComponentTestConfig(t *testing.T) string {
	t.Helper()
	env, err := AcquireTestEnv(t)
	if err != nil {
		FailIfRequiredPG(t, err)
		t.Skipf("测试依赖不可用：%v", err)
	}
	db, err := newTestDatabase(t, env.PG, true, false)
	if err != nil {
		t.Fatalf("创建组件测试库失败：%v", err)
	}
	var dbname string
	if err := db.Raw("SELECT current_database()").Scan(&dbname).Error; err != nil {
		t.Fatal(err)
	}
	example, err := os.ReadFile(resolveConfigPath("config.yaml.example"))
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{}
	if err := yaml.Unmarshal(example, &doc); err != nil {
		t.Fatal(err)
	}

	for key, value := range map[string]string{
		"GOWP_DATABASE_HOST": env.PG.Host, "GOWP_DATABASE_PORT": env.PG.Port,
		"GOWP_DATABASE_USER": env.PG.User, "GOWP_DATABASE_PASSWORD": env.PG.Password,
		"GOWP_DATABASE_DBNAME": dbname, "GOWP_DATABASE_DRIVER": "postgres",
		"GOWP_REDIS_PASSWORD": "", "GOWP_REDIS_DB": "15",
		"GOWP_AUTH_SESSION_SECRET": "gowp-isolated-component-test-secret",
	} {
		t.Setenv(key, value)
	}

	ensureSection := func(name string) map[string]any {
		sec, ok := doc[name].(map[string]any)
		if !ok {
			sec = map[string]any{}
			doc[name] = sec
		}
		return sec
	}
	ensureSection("database")["dbname"] = dbname
	redisSec := ensureSection("redis")
	redisSec["addrs"] = []string{env.RedisAddr}
	redisSec["db"] = 15
	ensureSection("queue")["enabled"] = false
	ensureSection("upload")["enabled"] = false
	ensureSection("i18n")["auto_refresh"] = false
	logSec := ensureSection("log")
	logSec["base_dir"] = t.TempDir()
	logSec["filename"] = filepath.Join(t.TempDir(), "test.log")

	out, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, out, 0o600); err != nil {
		t.Fatal(err)
	}
	return configPath
}
