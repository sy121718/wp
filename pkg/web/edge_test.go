package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTrustedEdgeSignals(t *testing.T) {
	const (
		ja4 = "t13d1516h2_8daaf6152771_02713d6af862"
		ja3 = "d41d8cd98f00b204e9800998ecf8427e"
		cf  = "192.0.2.1:443"
		eo  = "[2001:db8::2]:8080"
	)
	r := New(nil)
	// 同时配置普通代理，验证已匹配的边缘来源不会再采信 XFF。
	if err := r.SetTrustedProxies([]string{"192.0.2.0/24", "2001:db8::/32"}); err != nil {
		t.Fatal(err)
	}
	var got EdgeSignals
	var ip string
	r.GET("/", func(c *Ctx) Result {
		ip, got = c.ClientIP(), c.EdgeSignals()
		return nil
	})
	check := func(remote, wantIP string, want EdgeSignals, change func(http.Header)) {
		t.Helper()
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = remote
		h := req.Header
		h.Set("X-Forwarded-For", "203.0.113.50")
		h.Set("CF-Connecting-IP", "198.51.100.1")
		h.Set("CF-Ray", "deadbeef-LAX")
		h.Set("X-Gowp-JA4", ja4)
		h.Set("X-Gowp-Bot-Score", "99")
		h.Set("EO-Connecting-IP", "2001:db8:1::1")
		h.Set("EO-LOG-UUID", "4105283880544427145")
		h.Set("EO-Bot-Fingerprint", `ja3="`+ja3+`", ja4="`+ja4+`"`)
		h.Set("EO-Bot-Intelligence", `bot_rating="evil_bot"`)
		if change != nil {
			change(h)
		}
		ip, got = "", EdgeSignals{}
		r.ServeHTTP(httptest.NewRecorder(), req)
		if got != want || ip != wantIP {
			t.Errorf("实际 %v %s；预期 %v %s", got, ip, want, wantIP)
		}
	}
	check(cf, "203.0.113.50", EdgeSignals{}, nil)
	if err := r.SetTrustedEdges([]string{"192.0.2.0/24"}, []string{"2001:db8::/48"}); err != nil {
		t.Fatal(err)
	}
	check("203.0.113.5:1234", "203.0.113.5", EdgeSignals{}, nil)
	check(cf, "198.51.100.1", EdgeSignals{Provider: "cloudflare", TraceID: "deadbeef-LAX", Fingerprint: ja4, BotScore: 99}, nil)
	check(eo, "2001:db8:1::1", EdgeSignals{Provider: "edgeone", TraceID: "4105283880544427145", Fingerprint: ja4, BotScore: 1}, nil)
	check(eo, "2001:db8:1::1", EdgeSignals{Provider: "edgeone", Fingerprint: ja3}, func(h http.Header) {
		h.Set("EO-Bot-Fingerprint", `ja3="`+ja3+`"`)
		h.Set("EO-Bot-Intelligence", `bot_rating="suspect_bot"`)
		h.Set("EO-LOG-UUID", "unsafe / value")
	})
	check(cf, "192.0.2.1", EdgeSignals{}, func(h http.Header) { h.Add("CF-Connecting-IP", "192.0.2.25") })
	for _, s := range []string{"", "bad", "::1%zone", "::ffff:192.0.2.1%zone", "127.0.0.1:123", "192.0.2.1,198.51.100.1", "0.0.0.0"} {
		check(eo, "2001:db8::2", EdgeSignals{}, func(h http.Header) { h.Set("EO-Connecting-IP", s) })
	}
	check(cf, "198.51.100.1", EdgeSignals{Provider: "cloudflare"}, func(h http.Header) {
		h.Set("X-Gowp-Bot-Score", "100")
		h.Set("X-Gowp-JA4", "invalid")
		h.Add("CF-Ray", "other")
	})
	check(eo, "2001:db8:1::1", EdgeSignals{Provider: "edgeone", TraceID: "4105283880544427145"}, func(h http.Header) {
		h.Set("EO-Bot-Fingerprint", `ja3="`+ja3+`", ja3="`+ja3+`"`)
		h.Add("EO-Bot-Intelligence", `bot_rating="evil_bot"`)
	})
	for _, s := range []string{"", "invalid", "0.0.0.0/0", "::/0", "::ffff:192.0.2.0/120", "192.0.2.128/25", "192.0.2.0/23"} {
		if err := r.SetTrustedEdges([]string{"192.0.2.0/24"}, []string{s}); err == nil {
			t.Errorf("未拒绝无效或冲突配置 %q", s)
		}
	}
	check(eo, "2001:db8:1::1", EdgeSignals{Provider: "edgeone", TraceID: "4105283880544427145", Fingerprint: ja4, BotScore: 1}, nil)
	if err := r.SetTrustedEdges(nil, nil); err != nil {
		t.Fatal(err)
	}
	check(cf, "203.0.113.50", EdgeSignals{}, nil)
}
