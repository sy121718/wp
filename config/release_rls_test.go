package config

import (
	"strings"
	"testing"
)

func TestReleaseModeRequiresRLSRole(t *testing.T) {
	cases := []struct {
		name       string
		yaml       string
		wantErr    bool
		wantOptOut bool
	}{
		{
			name:    "release 省略 require_rls_role 拒绝",
			yaml:    "server:\n  mode: release\n",
			wantErr: true,
		},
		{
			name:    "release 显式 false 拒绝",
			yaml:    "server:\n  mode: release\ndatabase:\n  require_rls_role: false\n",
			wantErr: true,
		},
		{
			name:    "release 开启 require_rls_role 通过",
			yaml:    "server:\n  mode: release\ndatabase:\n  require_rls_role: true\n",
			wantErr: false,
		},
		{
			name:       "release 显式管理通道 opt-out 通过",
			yaml:       "server:\n  mode: release\ndatabase:\n  allow_rls_bypass_in_release: true\n",
			wantErr:    false,
			wantOptOut: true,
		},
		{
			name:    "debug 省略 require_rls_role 通过",
			yaml:    "server:\n  mode: debug\n",
			wantErr: false,
		},
		{
			name:    "test 省略 require_rls_role 通过",
			yaml:    "server:\n  mode: test\n",
			wantErr: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateEnvOverrides(t)
			cfg, err := LoadBytes([]byte(tc.yaml))
			if tc.wantErr {
				if err == nil {
					t.Fatal("release 模式缺少 RLS 要求时应拒绝启动")
				}
				for _, want := range []string{"require_rls_role", "allow_rls_bypass_in_release", "release"} {
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("错误文案缺少 %q：%v", want, err)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错，实际：%v", err)
			}
			if cfg.Server.Mode == "" {
				t.Fatal("解析结果缺失 server.mode")
			}
			if tc.wantOptOut && !cfg.Database.AllowRLSBypassInRelease {
				t.Fatal("显式管理通道 opt-out 未进入快照")
			}
		})
	}
}

func TestReleaseRLSGateRespectsEnvOverride(t *testing.T) {
	isolateEnvOverrides(t, "GOWP_DATABASE_REQUIRE_RLS_ROLE")
	t.Setenv("GOWP_DATABASE_REQUIRE_RLS_ROLE", "true")

	cfg, err := LoadBytes([]byte("server:\n  mode: release\n"))
	if err != nil {
		t.Fatalf("环境变量开启 require_rls_role 后应通过，实际：%v", err)
	}
	if !cfg.Database.RequireRLSRole {
		t.Fatal("环境变量 GOWP_DATABASE_REQUIRE_RLS_ROLE 未生效")
	}

	isolateEnvOverrides(t, "GOWP_DATABASE_ALLOW_RLS_BYPASS_IN_RELEASE")
	t.Setenv("GOWP_DATABASE_ALLOW_RLS_BYPASS_IN_RELEASE", "true")

	cfg, err = LoadBytes([]byte("server:\n  mode: release\n"))
	if err != nil {
		t.Fatalf("环境变量显式 opt-out 后应通过，实际：%v", err)
	}
	if !cfg.Database.AllowRLSBypassInRelease {
		t.Fatal("环境变量 GOWP_DATABASE_ALLOW_RLS_BYPASS_IN_RELEASE 未生效")
	}
}

func TestServerModeRejectsUnknownValuesAndNormalizesCase(t *testing.T) {
	for _, bad := range []string{"prod", "production", "relase", "dev", "staging"} {
		t.Run("reject-"+bad, func(t *testing.T) {
			isolateEnvOverrides(t)
			if _, err := LoadBytes([]byte("server:\n  mode: " + bad + "\n")); err == nil {
				t.Fatalf("非法 server.mode=%q 应拒绝加载", bad)
			}
		})
	}

	isolateEnvOverrides(t)
	cfg, err := LoadBytes([]byte("server:\n  mode: RELEASE\ndatabase:\n  require_rls_role: true\n"))
	if err != nil {
		t.Fatalf("大写合法模式 RELEASE 应通过: %v", err)
	}
	if cfg.Server.Mode != "release" {
		t.Fatalf("server.mode 应归一化为小写 release，实际 %q", cfg.Server.Mode)
	}
}
