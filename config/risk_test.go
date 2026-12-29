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

func TestRiskRetentionAndVisitorDependencies(t *testing.T) {
	isolateEnvOverrides(t)
	const base = "redis: {enabled: true}\napp: {secret: isolated-risk-days-test-secret-32-byte}\nserver: {risk_mode: login, risk_scoring: true, visitor_turnstile_site_key: public, visitor_turnstile_hosts: [site.example.org], "
	for _, invalid := range []string{"risk_reputation_days: 1", "risk_shared: true, risk_reputation: true, risk_reputation_days: 31", "risk_reputation_days: -1", "risk_feedback_days: 1", "risk_feedback: true, risk_feedback_days: 91", "risk_feedback_days: -1", "risk_register: true"} {
		if _, err := LoadBytes([]byte(base + invalid + "}")); err == nil {
			t.Fatalf("未拒绝 %s", invalid)
		}
	}
	for _, invalid := range []string{"risk_mode: login, risk_site_login: true", "risk_register: true, risk_mode: enforce, risk_scoring: true"} {
		if _, err := LoadBytes([]byte("server: {" + invalid + "}")); err == nil {
			t.Fatal(invalid)
		}
	}
	cfg := loadBytesForTest(t, base+"risk_site_login: true, risk_shared: true, risk_reputation: true, risk_reputation_days: 30, risk_feedback: true, risk_feedback_days: 90}")
	if cfg.Server.RiskFeedbackDays != 90 || cfg.Server.RiskReputationDays != 30 || !cfg.Server.RiskSiteLogin || cfg.Server.RiskRegister || !cfg.Redis.ContextTimeoutEnabled {
		t.Fatal("长期信誉、复核或访客开关装配错误")
	}
}

func TestSecuritySpoolConfiguration(t *testing.T) {
	isolateEnvOverrides(t)
	s := loadBytesForTest(t, "server: {}").Server
	if s.SecuritySpoolDir != "" || s.SecuritySpoolMB != 256 {
		t.Fatal("默认不应在工作目录写队列文件")
	}
	for _, invalid := range []string{"security_spool_dir: relative", "security_spool_dir: /", "security_spool_dir: /private/../public", "security_spool_mb: 7", "security_spool_mb: 4097"} {
		if _, err := LoadBytes([]byte("server: {" + invalid + "}")); err == nil {
			t.Fatal(invalid)
		}
	}
	dir := t.TempDir()
	t.Setenv("GOWP_SERVER_SECURITY_SPOOL_DIR", dir)
	if s := loadBytesForTest(t, "server: {security_spool_mb: 8}").Server; s.SecuritySpoolDir != dir || s.SecuritySpoolMB != 8 {
		t.Fatal("未读取持久队列配置")
	}
}
