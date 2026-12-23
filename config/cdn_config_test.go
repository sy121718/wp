package config

import (
	"testing"
	"time"
)

func TestCDNConfigDefaultsAndValidation(t *testing.T) {
	isolateEnvOverrides(t)

	// 默认不配置 cdn 段时安全关闭。
	def := loadBytesForTest(t, `server:
  mode: debug
`)
	if def.CDN.EdgeMaxAge != 0 || def.CDN.Cloudflare.Enabled {
		t.Fatalf("默认 CDN 配置应关闭: %+v", def.CDN)
	}

	// 合法完整配置 + 环境变量覆盖 API Token。
	isolateEnvOverrides(t, "GOWP_CDN_CLOUDFLARE_API_TOKEN", "GOWP_CDN_EDGE_MAX_AGE")
	t.Setenv("GOWP_CDN_CLOUDFLARE_API_TOKEN", "env-cf-token")
	t.Setenv("GOWP_CDN_EDGE_MAX_AGE", "3600")
	okCfg := loadBytesForTest(t, `server:
  mode: release
  site_https: true
  caddy:
    enabled: false
database:
  allow_rls_bypass_in_release: true
cdn:
  cloudflare:
    enabled: true
    zone_id: "zone-123"
    debounce: 2s
`)
	if okCfg.CDN.EdgeMaxAge != 3600 {
		t.Fatalf("EdgeMaxAge 期望 3600，实际 %d", okCfg.CDN.EdgeMaxAge)
	}
	if !okCfg.CDN.Cloudflare.Enabled || okCfg.CDN.Cloudflare.APIToken != "env-cf-token" ||
		okCfg.CDN.Cloudflare.ZoneID != "zone-123" || okCfg.CDN.Cloudflare.Scheme != "https" ||
		okCfg.CDN.Cloudflare.Debounce != 2*time.Second {
		t.Fatalf("Cloudflare 配置解析异常: %+v", okCfg.CDN.Cloudflare)
	}

	// 启用但缺 token / zone 应明确报错。
	isolateEnvOverrides(t)
	if _, err := LoadBytes([]byte(`cdn:
  edge_max_age: -1
  cloudflare:
    enabled: true
    scheme: ftp
`)); err == nil {
		t.Fatal("非法 CDN 配置必须报错")
	}
}
