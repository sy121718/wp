package config

import "testing"

func TestGeoIPConfigDefaultsToDisabled(t *testing.T) {
	isolateEnvOverrides(t)
	cfg := loadBytesForTest(t, "server:\n  mode: test\n")
	if cfg.GeoIP.DatabasePath != "" {
		t.Fatalf("未配置时不应隐式启用离线数据库: %+v", cfg.GeoIP)
	}
}

func TestGeoIPConfigPathAndEnvironment(t *testing.T) {
	isolateEnvOverrides(t)
	cfg := loadBytesForTest(t, "server:\n  mode: test\ngeoip:\n  database_path: ' ./private/country.mmdb '\n")
	if cfg.GeoIP.DatabasePath != "./private/country.mmdb" {
		t.Fatalf("离线路径解析不符: %+v", cfg.GeoIP)
	}
	if !hasBindableKey(envBindableKeys(), "GEOIP_DATABASE_PATH") {
		t.Fatal("离线路径缺少声明式环境变量覆盖")
	}
	t.Setenv("GOWP_GEOIP_DATABASE_PATH", "/private/offline-country.mmdb")
	cfg = loadBytesForTest(t, "server:\n  mode: test\n")
	if cfg.GeoIP.DatabasePath != "/private/offline-country.mmdb" {
		t.Fatalf("离线路径环境变量未生效: %+v", cfg.GeoIP)
	}
}
