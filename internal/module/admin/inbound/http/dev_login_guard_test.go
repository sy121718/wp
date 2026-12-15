package adminhttp

import (
	"net/http"
	"testing"
)

func TestAdminDevLoginRequiresEnvGate(t *testing.T) {
	t.Setenv("GOWP_ENABLE_DEV_LOGIN", "")
	if AdminDevLoginEnabled() {
		t.Fatal("未设置 GOWP_ENABLE_DEV_LOGIN=1 时不得开放开发登录")
	}
	t.Setenv("GOWP_ENABLE_DEV_LOGIN", "0")
	if AdminDevLoginEnabled() {
		t.Fatal("GOWP_ENABLE_DEV_LOGIN=0 时不得开放开发登录")
	}
}

func TestHasProxyForwardingHeaders(t *testing.T) {
	for _, name := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-IP"} {
		h := http.Header{}
		h.Set(name, "203.0.113.9")
		if !hasProxyForwardingHeaders(h) {
			t.Errorf("携带 %s 的请求必须被识别为代理转发", name)
		}
	}
	if hasProxyForwardingHeaders(http.Header{}) {
		t.Fatal("干净请求不应被误判为代理转发")
	}
}
