package database

import (
	"strings"
	"testing"
)

func TestValidateConfigRequiresRLSRoleInRelease(t *testing.T) {
	base := Config{DBName: "wp_app", Password: "pw", ServerMode: "release"}

	err := ValidateConfig(base, true)
	if err == nil {
		t.Fatal("release 模式缺少 require_rls_role 时应拒绝")
	}
	for _, want := range []string{"require_rls_role", "allow_rls_bypass_in_release"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("错误文案缺少 %q：%v", want, err)
		}
	}

	withRequire := base
	withRequire.RequireRLSRole = true
	if err := ValidateConfig(withRequire, true); err != nil {
		t.Fatalf("release + require_rls_role=true 应通过，实际：%v", err)
	}

	optOut := base
	optOut.AllowRLSBypassInRelease = true
	if err := ValidateConfig(optOut, true); err != nil {
		t.Fatalf("release + 显式管理通道 opt-out 应通过，实际：%v", err)
	}

	if err := ValidateConfig(base, false); err != nil {
		t.Fatalf("非 release 不应受 RLS 门禁影响，实际：%v", err)
	}
}
