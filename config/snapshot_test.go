package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestLoadSnapshotCollectsAllErrorsAndResolvesAppName(t *testing.T) {
	const badYAML = `server:
  read_header_timeout: not-a-duration
  write_timeout: bad-write
  request_body_limit: 0MB
  rate_limit_limit: -5
database:
  port: -1
`
	_, err := LoadBytes([]byte(badYAML))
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

	const goodYAML = `server:
  mode: release
  app_name: MyShop
  cors_allowed_origins:
    - https://shop.example
  max_connections: 512
app:
  secret: sec-123
database:
  require_rls_role: true
cart:
  cookie_secret: cart-sec
`
	isolateEnvOverrides(t)
	snap, err := LoadBytes([]byte(goodYAML))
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
	const badYAML = `server:
  port: 70000
  read_timeout: 0s
  idle_timeout: -5s
  upload_body_limit: 99999999999GB
`
	_, err := LoadBytes([]byte(badYAML))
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

func TestCurrentAndGetServerConcurrentLockFree(t *testing.T) {
	isolateEnvOverrides(t)
	ResetForTest()
	t.Cleanup(ResetForTest)

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	const yamlText = `server:
  port: 9090
  mode: release
  app_name: ConcurrentApp
database:
  require_rls_role: true
`
	if err := os.WriteFile(path, []byte(yamlText), 0o600); err != nil {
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
