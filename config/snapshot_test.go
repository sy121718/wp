package config

import (
	"strings"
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
