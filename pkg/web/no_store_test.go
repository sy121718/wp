package web

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNoStoreScopeAndPrecedence(t *testing.T) {
	const private = "private, no-store"
	const strict = "no-store, no-cache, must-revalidate, private"
	r := New(nil)
	hits := 0
	ok := func(c *Ctx) { hits++; c.WriteHeader(200) }
	r.GET("/other", ok)
	r.GET("/plain", NoStore, ok)
	group := r.Group("/account", PrivateNoStore)
	group.GET("/profile", NoStore, ok)
	group.GET("/strict", StrictNoStore, NoStore, ok)
	r.GET("/deny", StrictNoStore, func(c *Ctx) {
		c.PrivateNoStore()
		c.AbortWithStatus(http.StatusForbidden)
	}, ok)
	for _, tc := range []struct {
		path, policy string
		status       int
	}{
		{"/plain", "no-store", 200}, {"/account/profile", private, 200}, {"/account/strict", strict, 200}, {"/deny", strict, 403}, {"/other", "", 200},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if got := rec.Result().Header.Get("Cache-Control"); got != tc.policy || rec.Code != tc.status {
			t.Errorf("%s: %d %q，期望 %d %q", tc.path, rec.Code, got, tc.status, tc.policy)
		}
	}
	if hits != 4 {
		t.Errorf("成功处理器执行了 %d 次，期望 4 次", hits)
	}
}

func TestSetNoStoreReplacesPublicCacheHeaders(t *testing.T) {
	for _, tc := range []struct{ extra, want string }{
		{"", "no-store"}, {"PRIVATE,no-store", "private, no-store"}, {"no-store, no-cache, must-revalidate, private", "no-store, no-cache, must-revalidate, private"},
	} {
		h := make(http.Header)
		h.Add("Cache-Control", "public, max-age=3600")
		if tc.extra != "" {
			h.Add("Cache-Control", tc.extra)
		}
		SetNoStore(h)
		if got := h.Values("Cache-Control"); len(got) != 1 || got[0] != tc.want {
			t.Errorf("不应残留公共缓存策略：%v", got)
		}
	}
}

func TestSetNoCachePreservesStricterPolicy(t *testing.T) {
	const strict = "no-store, no-cache, must-revalidate, private"
	for _, tc := range []struct {
		name   string
		preset []string
		want   string
	}{
		{"空头设 no-cache", nil, "no-cache"},
		{"public 替换为 no-cache", []string{"public, max-age=60"}, "no-cache"},
		{"已有 no-store 升级", []string{"no-store"}, strict},
		{"已有 private, no-store 升级", []string{"private, no-store"}, strict},
		{"已有 private 升级", []string{"private, max-age=30"}, strict},
		{"已有 must-revalidate 升级", []string{"must-revalidate"}, strict},
		{"已有 strict 保持", []string{strict}, strict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := make(http.Header)
			for _, v := range tc.preset {
				h.Add("Cache-Control", v)
			}
			SetNoCache(h)
			if got := h.Get("Cache-Control"); got != tc.want {
				t.Errorf("Cache-Control = %q，期望 %q", got, tc.want)
			}
		})
	}

	r := New(nil)
	r.GET("/stream", PrivateNoStore, func(c *Ctx) (Result, error) {
		return SSE(func(w SSEWriter) error {
			return w.Comment("ok")
		}), nil
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stream", nil))
	if got := rec.Result().Header.Get("Cache-Control"); got != strict {
		t.Errorf("web.SSE + PrivateNoStore Cache-Control = %q，期望 %q", got, strict)
	}
}

func TestAddVaryMergesWithoutDuplicates(t *testing.T) {
	h := make(http.Header)
	AddVary(h, "Origin")
	AddVary(h, "Cookie")
	AddVary(h, "cookie")
	AddVary(h, "   ")
	if got := h.Values("Vary"); len(got) != 2 || got[0] != "Origin" || got[1] != "Cookie" {
		t.Errorf("Vary 合并结果异常：%v", got)
	}

	combo := make(http.Header)
	combo.Set("Vary", "Accept-Encoding, Origin")
	AddVary(combo, "origin")
	AddVary(combo, "Cookie")
	if got := combo.Values("Vary"); len(got) != 2 || got[1] != "Cookie" {
		t.Errorf("逗号分隔 Vary 去重异常：%v", got)
	}

	star := make(http.Header)
	star.Set("Vary", "*")
	AddVary(star, "Cookie")
	if got := star.Values("Vary"); len(got) != 1 || got[0] != "*" {
		t.Errorf("存在 Vary: * 时不应追加：%v", got)
	}
}

func TestAttachmentResult(t *testing.T) {
	r := New(nil)
	r.GET("/dl", func(c *Ctx) (Result, error) {
		return Attachment("报告/v1:2026*.csv", "text/csv; charset=utf-8", []byte("a,b\n1,2\n")), nil
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dl", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "a,b\n1,2\n" {
		t.Fatalf("附件响应异常：%d %q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("Content-Type 异常：%q", ct)
	}
	if xcto := rec.Header().Get("X-Content-Type-Options"); xcto != "nosniff" {
		t.Fatalf("X-Content-Type-Options 应为 nosniff：%q", xcto)
	}
	cd := rec.Header().Get("Content-Disposition")
	if !strings.HasPrefix(cd, `attachment; filename="`) || !strings.Contains(cd, "filename*=UTF-8''") || strings.Contains(cd, "/") {
		t.Fatalf("Content-Disposition 清洗或编码异常：%q", cd)
	}
}

func TestTextResult(t *testing.T) {
	r := New(nil)
	r.GET("/t", func(c *Ctx) (Result, error) {
		return Text(http.StatusForbidden, "禁止访问"), nil
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/t", nil))
	if rec.Code != http.StatusForbidden || rec.Body.String() != "禁止访问" || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("Text 响应异常：%d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}

func TestRequestOrigin(t *testing.T) {
	for _, tc := range []struct {
		name  string
		host  string
		tls   bool
		proto string
		want  string
	}{
		{"空 Host", "", false, "", ""},
		{"普通 HTTP", "example.com", false, "", "http://example.com"},
		{"TLS", "example.com", true, "", "https://example.com"},
		{"转发多段大写", "example.com", false, "HTTPS, http", "https://example.com"},
		{"非法转发协议忽略", "example.com", false, "javascript", "http://example.com"},
		{"非法转发协议保留 TLS", "example.com", true, "ftp", "https://example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
			req.Host = tc.host
			if tc.tls {
				req.TLS = &tls.ConnectionState{}
			}
			if tc.proto != "" {
				req.Header.Set("X-Forwarded-Proto", tc.proto)
			}
			c := &Ctx{req: req}
			if got := c.RequestOrigin(); got != tc.want {
				t.Errorf("RequestOrigin() = %q，期望 %q", got, tc.want)
			}
		})
	}
}
