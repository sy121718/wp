package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func newClientIPRouter(t *testing.T, trusted []string) *Router {
	t.Helper()
	r := New(nil)
	if err := r.SetTrustedProxies(trusted); err != nil {
		t.Fatalf("SetTrustedProxies(%v): %v", trusted, err)
	}
	r.GET("/ip", func(c *Ctx) Result {
		c.String(http.StatusOK, c.ClientIP())
		return nil
	})
	return r
}

func clientIPRequest(r *Router, remote string, xff ...string) string {
	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = remote
	for _, v := range xff {
		req.Header.Add("X-Forwarded-For", v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Body.String()
}

func TestClientIPHonorsXFFOnlyFromTrustedProxy(t *testing.T) {
	trusted := newClientIPRouter(t, []string{"127.0.0.0/8", "10.0.0.0/8", "198.51.100.0/24"})
	if got := clientIPRequest(trusted, "127.0.0.1:1234", "203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("可信代理应采信 XFF，实际 %q", got)
	}
	if got := clientIPRequest(trusted, "127.0.0.1:1234", "203.0.113.9, 198.51.100.7, 10.0.0.2"); got != "203.0.113.9" {
		t.Fatalf("应从右向左跳过可信代理跳取第一个不可信地址，实际 %q", got)
	}
	if got := clientIPRequest(trusted, "127.0.0.1:1234", "203.0.113.9, bad-hop"); got != "127.0.0.1" {
		t.Fatalf("非法 XFF 链应 fail closed 回退直连地址，实际 %q", got)
	}

	untrusted := newClientIPRouter(t, nil)
	if got := clientIPRequest(untrusted, "127.0.0.1:1234", "203.0.113.9"); got != "127.0.0.1" {
		t.Fatalf("未配置可信代理时必须忽略 XFF，实际 %q", got)
	}
	if got := clientIPRequest(trusted, "203.0.113.50:1234", "203.0.113.9"); got != "203.0.113.50" {
		t.Fatalf("直连地址不在可信 CIDR 时必须忽略 XFF，实际 %q", got)
	}
}
