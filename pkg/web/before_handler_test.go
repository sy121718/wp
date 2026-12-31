package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestBeforeHandlerAfterRouteGuards(t *testing.T) {
	var order []string
	step := func(name string) Middleware {
		return func(c *Ctx) {
			order = append(order, name)
			if c.QueryValue("deny") == name {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.Next()
		}
	}
	r := New(nil)
	root := r.Group("/a", step("session"))
	protected := root.WithBeforeHandler(step("claim"))
	group := protected.Group("/b", step("csrf")).With(step("scope")).Scene("admin")
	handler := func(c *Ctx) error {
		order = append(order, "handler")
		return nil
	}
	group.POST("/save", step("permission"), handler).Use(step("extra")).Use(step("last"))
	root.POST("/other", handler)
	routes := r.Routes()
	if routes[0].Handler != routes[1].Handler || routes[0].Handler != funcName(handler) {
		t.Fatal("反查应保留业务处理器身份")
	}
	for _, tc := range []struct {
		path, order string
		code        int
	}{
		{"/a/b/save?deny=session", "session", 403},
		{"/a/b/save?deny=csrf", "session,csrf", 403},
		{"/a/b/save?deny=permission", "session,csrf,scope,permission", 403},
		{"/a/b/save?deny=last", "session,csrf,scope,permission,extra,last", 403},
		{"/a/b/save", "session,csrf,scope,permission,extra,last,claim,handler", 200},
		{"/a/other", "session,handler", 200},
	} {
		order = nil
		rec := serve(r, http.MethodPost, tc.path, nil, "")
		if got := strings.Join(order, ","); got != tc.order || rec.Code != tc.code {
			t.Errorf("%s 顺序 %q 状态 %d，期望 %q 状态 %d", tc.path, got, rec.Code, tc.order, tc.code)
		}
	}
}
