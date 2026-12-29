package config

import (
	"go_wp/pkg/risk"
	"testing"
)

func TestRiskStartupPolicy(t *testing.T) {
	isolateEnvOverrides(t)
	s := loadBytesForTest(t, "server: {}").Server
	if s.EdgeStaticOffload || s.RiskMode != risk.Observe || len(s.CloudflarePeers)+len(s.EdgeOnePeers) != 0 {
		t.Fatal("默认不得拦截或采信边缘头")
	}
	if _, err := LoadBytes([]byte("server:\n  risk_mode: enfore")); err == nil {
		t.Fatal("错误配置不得静默降级")
	}
	if _, err := LoadBytes([]byte("server:\n  edge_static_offload: true")); err == nil {
		t.Fatal("未配置可信网关时不得启用边缘代检")
	}
	t.Setenv("GOWP_SERVER_RISK_MODE", "login")
	s = loadBytesForTest(t, "server:\n  cloudflare_peers: [192.0.2.1/32]\n  edgeone_peers: [192.0.2.2/32]").Server
	if s.RiskMode != risk.LoginOnly || len(s.CloudflarePeers) != 1 || len(s.EdgeOnePeers) != 1 {
		t.Fatal("边缘或灰度配置未读取")
	}
}

func TestSharedRiskProtectionDependencies(t *testing.T) {
	isolateEnvOverrides(t)
	for _, mode := range []string{"risk_shared: true", "admin_totp: true", "turnstile_site_key: public", "turnstile_hostname: admin.test", "turnstile_site_key: public\n  turnstile_hostname: admin.test"} {
		if _, err := LoadBytes([]byte("server:\n  " + mode)); err == nil {
			t.Fatal("未核验不完整配置", mode)
		}
	}
	if _, err := LoadBytes([]byte("redis: {enabled: true}\nserver: {risk_shared: true}\napp: {secret: short}")); err == nil {
		t.Fatal("共享密钥过短")
	}
	cfg := loadBytesForTest(t, "redis: {enabled: true}\nserver: {risk_shared: true, admin_totp: true, turnstile_site_key: public, turnstile_hostname: admin.test}\napp: {secret: isolated-test-secret-32-bytes-long-1234}")
	if !cfg.Redis.ContextTimeoutEnabled || !cfg.Server.AdminTOTP || !cfg.Server.RiskShared || cfg.Server.TurnstileSiteKey != "public" {
		t.Fatal("未接线")
	}
}

func TestRiskFeatureSwitches(t *testing.T) {
	isolateEnvOverrides(t)
	defaults := loadBytesForTest(t, "server: {}").Server
	if defaults.RiskReputation || defaults.RiskWindows || defaults.RiskCorrelation || defaults.RiskScoring || defaults.RiskFeedback || defaults.RiskAdaptive {
		t.Fatal("新增能力默认关闭")
	}
	const base = "redis: {enabled: true}\nserver:\n  risk_adaptive: true\n"
	const keys = "  turnstile_site_key: public\n  turnstile_hostname: admin.example.org\n"
	for _, missing := range []string{keys + "  risk_scoring: true", keys + "  risk_mode: login", "  risk_mode: enforce\n  risk_scoring: true"} {
		if _, err := LoadBytes([]byte(base + missing)); err == nil {
			t.Fatal("未拒绝不完整的动态挑战配置", missing)
		}
	}
	t.Setenv("GOWP_SERVER_RISK_SCORING", "true")
	for _, mode := range []string{"login", "enforce"} {
		s := loadBytesForTest(t, base+keys+"  risk_mode: "+mode+"\n  risk_feedback: true\n  risk_reputation: true\n  risk_windows: true\n  risk_correlation: true").Server
		if !s.RiskScoring || !s.RiskAdaptive || !s.RiskFeedback || !s.RiskReputation || !s.RiskWindows || !s.RiskCorrelation {
			t.Fatal("风控配置未传递")
		}
	}
}
