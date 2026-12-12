package support

import (
	"errors"
	"go_wp/pkg/test/testenv"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestPGAppendParamsFormats(t *testing.T) {
	cases := []struct {
		name string
		dsn  string
	}{

		{"pgDSN 产物", testenv.PostgresDSN("127.0.0.1", "5432", "probe", "a b@x", "probe")},
		{"URL 无查询串", "postgres://probe:pass@127.0.0.1:5432/probe"},
		{"URL 有查询串", "postgresql://probe:pass@127.0.0.1:5432/probe?application_name=probe"},
		{"关键字格式", "host=127.0.0.1 port=5432 user=probe password='a b@x' dbname=probe"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before, err := pgconn.ParseConfig(tc.dsn)
			if err != nil {
				t.Fatalf("原始 DSN 无法解析: %v", err)
			}
			after, err := pgconn.ParseConfig(testenv.AppendPostgresParams(tc.dsn, [2]string{"connect_timeout", "5"}))
			if err != nil {
				t.Fatalf("追加后 DSN 无法解析: %v", err)
			}
			if after.ConnectTimeout != 5*time.Second {
				t.Fatalf("connect_timeout 未生效: %v", after.ConnectTimeout)
			}
			assertSameConnIdentity(t, before, after)
		})
	}
}

func TestPGAppendParamsPreservesExisting(t *testing.T) {
	dsn := testenv.PostgresDSN("127.0.0.1", "5432", "probe", "a b@x", "probe")
	before, err := pgconn.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	after, err := pgconn.ParseConfig(testenv.AppendPostgresParams(dsn, [2]string{"search_path", "public,ext_shared"}))
	if err != nil {
		t.Fatalf("追加 search_path 后无法解析: %v", err)
	}
	if got := after.RuntimeParams["synchronous_commit"]; got != "off" {
		t.Fatalf("原有 synchronous_commit 丢失: %q", got)
	}
	if got := after.RuntimeParams["search_path"]; got != "public,ext_shared" {
		t.Fatalf("search_path 未生效: %q（逗号被当成多值分隔符就是这里出的事）", got)
	}
	assertSameConnIdentity(t, before, after)
}

func TestPGAppendParamsEscapesSpacesAsPercent20(t *testing.T) {
	for _, dsn := range []string{
		"postgres://probe:pass@127.0.0.1:5432/probe",
		"postgres://probe:pass@127.0.0.1:5432/probe?application_name=probe",
	} {
		cfg, err := pgconn.ParseConfig(testenv.AppendPostgresParams(dsn, [2]string{"options", "-c statement_timeout=5000"}))
		if err != nil {
			t.Fatalf("带空格的值把 DSN 弄坏了: %v", err)
		}
		if got := cfg.RuntimeParams["options"]; got != "-c statement_timeout=5000" {
			t.Errorf("带空格的值被改写: %q（空格编成 `+` 时 pgx 不会解码）", got)
		}
	}
}

func TestPGAppendParamsIgnoresUnrelatedKeys(t *testing.T) {
	dsn := testenv.AppendPostgresParams("host=127.0.0.1 port=5432 user=probe dbname=probe",
		[2]string{"application_name", "a b'c"})
	cfg, err := pgconn.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("含空格与引号的值把 DSN 弄坏了: %v", err)
	}
	if got := cfg.RuntimeParams["application_name"]; got != "a b'c" {
		t.Fatalf("值被改写: %q", got)
	}
}

func assertSameConnIdentity(t *testing.T, before, after *pgconn.Config) {
	t.Helper()
	if before.Host != after.Host || before.Port != after.Port ||
		before.User != after.User || before.Password != after.Password || before.Database != after.Database {
		t.Fatalf("连接身份发生变化: %+v → %+v", before, after)
	}
}

func TestRequiredDependencyFailure(t *testing.T) {
	if dep := os.Getenv("GOWP_TEST_REQUIRED_CHILD"); dep != "" {
		err := errors.New("dependency-probe")
		if dep == "PG" {
			FailIfRequiredPG(t, err)
		} else {
			FailIfRequiredRedis(t, err)
		}
		t.Skipf("dependency-probe: %v", err)
	}
	for _, dep := range []string{"PG", "REDIS"} {
		for _, required := range []string{"0", "1"} {
			t.Run(dep+required, func(t *testing.T) {
				cmd := exec.Command(os.Args[0], "-test.run=^TestRequiredDependencyFailure$", "-test.v")
				cmd.Env = append(os.Environ(), "GOWP_TEST_REQUIRED_CHILD="+dep, "GOWP_REQUIRE_"+dep+"="+required)
				out, err := cmd.CombinedOutput()
				if required == "1" {
					if err == nil || !strings.Contains(string(out), "--- FAIL:") || strings.Contains(string(out), "--- SKIP:") {
						t.Fatalf("严格模式应失败且无跳过: err=%v 输出=%s", err, out)
					}
				} else if err != nil || !strings.Contains(string(out), "--- SKIP:") {
					t.Fatalf("宽松模式应跳过: err=%v 输出=%s", err, out)
				}
			})
		}
	}
}

func TestRequiredTestEnvAcceptsContainerFallback(t *testing.T) {
	if os.Getenv("GOWP_TEST_CONTAINER_FALLBACK_CHILD") == "1" {
		t.Setenv("GOWP_REQUIRE_PG", "1")
		t.Setenv("GOWP_REQUIRE_REDIS", "1")
		t.Setenv("PGHOST", "127.0.0.1")
		t.Setenv("PGPORT", "1")
		t.Setenv("TEST_REDIS_ADDR", "127.0.0.1:1")
		sharedPGOnce.Do(func() {
			sharedPGEP = testenv.PGEndpoint{Host: "container-pg", Port: "5432", User: "probe", Database: "probe"}
		})
		sharedRedisOnce.Do(func() { sharedRedisAddr = "container-redis:6379" })
		TestRequiredTestEnv(t)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRequiredTestEnvAcceptsContainerFallback$", "-test.v")
	cmd.Env = append(os.Environ(), "GOWP_TEST_CONTAINER_FALLBACK_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("有效容器回退应通过严格依赖契约: %v\n%s", err, out)
	}
}

func TestRequiredTestEnv(t *testing.T) {
	if !RequirePG() || !RequireRedis() {
		t.Skip("仅严格双依赖回归运行")
	}
	env, err := AcquireTestEnv(t)
	if err != nil {
		t.Fatal(err)
	}
	if env == nil {
		t.Fatal("环境应存在")
	}
	if env.PG.Host == "" || env.PG.Port == "" || env.PG.User == "" || env.PG.Database == "" || env.RedisAddr == "" {
		t.Fatalf("依赖端点应完整: %+v", env)
	}
	for _, source := range []string{env.PGSource, env.RedisSource} {
		if source != "local" && source != "container" {
			t.Fatalf("依赖来源无效: %q", source)
		}
	}
}

func TestPingPGReachesConnectionAttempt(t *testing.T) {
	err := testenv.ProbePostgres(testenv.PGEndpoint{Host: "127.0.0.1", Port: "1", User: "probe", Database: "probe"})
	if err == nil {
		t.Fatal("关闭端口应连接失败")
	}
	if strings.Contains(err.Error(), "failed to parse") || strings.Contains(err.Error(), "extra key/value separator") {
		t.Fatalf("探测必须进入连接阶段，而非 DSN 解析失败: %v", err)
	}
}
