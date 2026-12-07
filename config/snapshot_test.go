package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/viper"
)

func TestLoadSnapshotCollectsAllErrorsAndResolvesAppName(t *testing.T) {
	bad := viper.New()
	bad.Set("server.read_header_timeout", "not-a-duration")
	bad.Set("server.write_timeout", "bad-write")
	bad.Set("server.request_body_limit", "0MB")
	bad.Set("server.rate_limit_limit", -5)
	bad.Set("database.port", -1)

	_, err := LoadSnapshot(bad)
	if err == nil {
		t.Fatal("多重非法配置应报错")
	}
	msg := err.Error()
	for _, want := range []string{
		"read_header_timeout",
		"write_timeout",
		"request_body_limit",
		"rate_limit_limit",
		"database.port",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("错误消息应一次性包含 %q，实际：%s", want, msg)
		}
	}

	good := viper.New()
	good.Set("server.mode", "release")
	good.Set("server.app_name", "MyShop")
	good.Set("server.cors_allowed_origins", []string{"https://shop.example"})
	good.Set("server.max_connections", 512)
	good.Set("app.secret", "sec-123")
	good.Set("cart.cookie_secret", "cart-sec")

	snap, err := LoadSnapshot(good)
	if err != nil {
		t.Fatalf("合法配置解析失败: %v", err)
	}
	if snap.App.Name != "MyShop" || snap.Server.AppName != "MyShop" {
		t.Fatalf("server.app_name 应统一映射到 App.Name，got App.Name=%q Server.AppName=%q", snap.App.Name, snap.Server.AppName)
	}
	if snap.App.Secret != "sec-123" || snap.Cart.CookieSecret != "cart-sec" {
		t.Fatalf("密钥快照映射不符: %+v", snap)
	}
	if snap.Server.MaxConnections != 512 || len(snap.Server.CORSAllowedOrigins) != 1 {
		t.Fatalf("新增 Server 字段解析不符: %+v", snap.Server)
	}
}

func TestLoadSnapshotRejectsNonPositiveDurationOverflowAndBadPort(t *testing.T) {
	bad := viper.New()
	bad.Set("server.port", 70000)
	bad.Set("server.read_timeout", "0s")
	bad.Set("server.idle_timeout", "-5s")
	bad.Set("server.upload_body_limit", "99999999999GB")

	_, err := LoadSnapshot(bad)
	if err == nil {
		t.Fatal("非正超时、字节溢出与越界端口应报错")
	}
	msg := err.Error()
	for _, want := range []string{
		"server.port",
		"read_timeout",
		"idle_timeout",
		"upload_body_limit",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("错误应包含 %q，实际：%s", want, msg)
		}
	}
}

func TestNestedMapEnvOverridePreservesSiblings(t *testing.T) {
	root := map[string]any{
		"capture": map[string]any{
			"http": false,
			"sql":  true,
		},
		"level": "info",
	}
	cloned := cloneStringMap(root)
	setNestedMapValue(cloned, []string{"capture", "http"}, "true")

	// 原 map 不应被污染
	if root["capture"].(map[string]any)["http"] != false {
		t.Fatal("cloneStringMap 未深拷贝嵌套 map")
	}
	capMap := cloned["capture"].(map[string]any)
	if capMap["http"] != "true" || capMap["sql"] != true || cloned["level"] != "info" {
		t.Fatalf("三级覆写破坏了兄弟字段: %+v", cloned)
	}
}

func TestCurrentAndGetServerConcurrentLockFree(t *testing.T) {
	ResetForTest()
	t.Cleanup(ResetForTest)

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	const yaml = `server:
  port: 9090
  mode: release
  app_name: ConcurrentApp
`
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatalf("写入临时配置失败: %v", err)
	}
	if err := Init(path); err != nil {
		t.Fatalf("Init 失败: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				snap, err := Current()
				if err != nil || snap.Server.Port != 9090 || snap.App.Name != "ConcurrentApp" {
					t.Errorf("Current 返回异常: snap=%+v err=%v", snap, err)
					return
				}
				srv, err := GetServer()
				if err != nil || srv.Port != 9090 || srv.Mode != "release" {
					t.Errorf("GetServer 返回异常: srv=%+v err=%v", srv, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
