package geoip

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestGeoIPUnconfiguredIsDisabled(t *testing.T) {
	r, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if status := r.Status(); status.Enabled || status.Ready || status.DatabaseType != "" {
		t.Fatalf("未配置状态不应显示数据库已启用: %+v", status)
	}
	if got := r.CountryCode("81.2.69.160"); got != "" {
		t.Fatalf("未配置时应为未知国家: %q", got)
	}
}

func TestGeoIPCountryLookupAndClose(t *testing.T) {
	r, err := Open("testdata/GeoIP2-Country-Test.mmdb")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if country := r.CountryCode("81.2.69.160"); country != "GB" {
		t.Fatalf("上游合成夹具查询应为 GB，实际 %q", country)
	}
	for _, address := range []string{"", "invalid", "127.0.0.1", "10.1.2.3", "::1", "fe80::1", "224.0.0.1"} {
		if country := r.CountryCode(address); country != "" {
			t.Errorf("无效或非公网地址应保持未知国家: %s -> %q", address, country)
		}
	}
	status := r.Status()
	if !status.Enabled || !status.Ready || status.DatabaseType != "GeoIP2-Country" || status.BuildTime.IsZero() {
		t.Fatalf("有效本地库状态不符: %+v", status)
	}
	if strings.Contains(fmt.Sprintf("%+v", status), "testdata") {
		t.Fatal("对外状态泄漏了数据库路径")
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("重复关闭应安全: %v", err)
	}
	if r.Status().Ready || r.CountryCode("81.2.69.160") != "" {
		t.Fatal("关闭后仍在使用映射数据库")
	}
}

func TestGeoIPInvalidDatabaseFailsWithoutExposingPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private-server-location")
	if _, err := Open(filepath.Join(dir, "missing.mmdb")); err == nil || strings.Contains(err.Error(), dir) {
		t.Fatalf("错误路径应明确失败且不暴露服务器路径: %v", err)
	}
	invalid := filepath.Join(t.TempDir(), "invalid.mmdb")
	if err := os.WriteFile(invalid, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(invalid); err == nil {
		t.Fatal("损坏库不应显示已就绪")
	}
}

func TestGeoIPConcurrentLookupAndClose(t *testing.T) {
	r, err := Open("testdata/GeoIP2-Country-Test.mmdb")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 100 {
				country := r.CountryCode("81.2.69.160")
				if country != "" && country != "GB" {
					t.Errorf("并发查询出现非法国家: %q", country)
				}
				_ = r.Status()
			}
		})
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
}
