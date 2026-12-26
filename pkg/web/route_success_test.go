package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouteSuccessMessage(t *testing.T) {
	r := New(nil)
	r.SetJSONResponder(func(c *Ctx, status int, key string, data any) error {
		return writeJSON(c, status, envelope{Code: status, Message: key, Data: data})
	})
	r.SetSuccessHandler(func(c *Ctx, key, fallback string, args ...string) {
		if key != "saved" || fallback != "保存 %s" || len(args) != 1 || args[0] != "A|B" {
			t.Fatalf("固定操作消息失真 %q %q %v", key, fallback, args)
		}
		c.Writer().WriteHeader(http.StatusNoContent)
	})
	r.JSON().GET("/items", func(*Ctx) (any, error) { return []int{2}, nil }).OnSuccess("listed")
	r.GET("/empty", func(*Ctx) (any, error) { return nil, nil }).JSON().OnSuccess("empty")
	r.JSON().GET("/default", func(*Ctx) (any, error) { return nil, nil })
	words := []string{"保存 %s", "A|B"}
	r.POST("/save", func(*Ctx) error { return nil }).OnSuccess("saved", words...)
	words[1] = "changed"
	r.SuccessFragment().POST("/fragment", func(c *Ctx) error {
		if c.Protocol != ProtocolHTMLFragment {
			t.Fatal("成功片段协议丢失")
		}
		return nil
	}).OnSuccess("saved", "保存 %s", "A|B")
	r.POST("/written", func(c *Ctx) error { c.Writer().WriteHeader(201); return nil }).OnSuccess("ignored")
	r.POST("/fail", func(*Ctx) error { return errors.New("secret") }).OnSuccess("saved", "保存 %s", "A|B")
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/items", 200, `{"code":200,"message":"listed","data":[2]}`},
		{"GET", "/empty", 200, `{"code":200,"message":"empty"}`},
		{"GET", "/default", 200, `{"code":200,"message":""}`},
		{"POST", "/save", 204, ""}, {"POST", "/written", 201, ""}, {"POST", "/fragment", 204, ""}, {"POST", "/fail", 500, ""},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		body := strings.TrimSpace(w.Body.String())
		if w.Code != tc.status || tc.status < 400 && body != tc.body || strings.Contains(body, "secret") || strings.Contains(body, "saved") {
			t.Errorf("%s 返回 %d %s", tc.path, w.Code, body)
		}
	}
}

func TestRouteSuccessRejectsConflict(t *testing.T) {
	for _, tc := range []func(*Router){
		func(r *Router) { r.Fragment().POST("/", func(*Ctx) error { return nil }) },
		func(r *Router) { r.SuccessFragment().POST("/", func(*Ctx) (any, error) { return nil, nil }) },
		func(r *Router) { r.SuccessFragment().POST("/", func(*Ctx) error { return nil }).Action() },
		func(r *Router) { r.POST("/", func(*Ctx) error { return nil }).OnSuccess("") },
		func(r *Router) { r.POST("/", func(*Ctx) error { return nil }).OnSuccess("one").OnSuccess("two") },
		func(r *Router) { r.GET("/", func(*Ctx) (any, error) { return nil, nil }).OnSuccess("one") },
		func(r *Router) {
			r.JSON().GET("/", func(*Ctx) (any, error) { return nil, nil }).OnSuccess("one", "fallback")
		},
		func(r *Router) {
			r.JSON().GET("/", func(*Ctx) (any, error) { return nil, nil }).OnSuccess("one").Page()
		},
		func(r *Router) { r.JSON().GET("/", func(*Ctx) (Result, error) { return nil, nil }).OnSuccess("one") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("注册时未拒绝冲突消息")
				}
			}()
			tc(New(nil))
		}()
	}
}
