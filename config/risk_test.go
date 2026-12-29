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
