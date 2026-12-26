package web

import (
	"net/http"
	"net/http/httptest"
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
