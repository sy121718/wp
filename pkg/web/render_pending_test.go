package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestRenderPendingWritesBeforeMiddlewareReturns(t *testing.T) {
	r := New(nil)
	var written bool
	var size int64
	r.Use(func(c *Ctx) {
		c.Next()
		c.RenderPending()
		written = c.Written()
		size = c.w.written
		c.RenderPending()
	})
	r.POST("/save", func(c *Ctx) error { return nil })
	r.JSON().POST("/data", func(c *Ctx) (any, error) { return "已保存", nil })
	r.Action().POST("/invalid", func(c *Ctx) Result { return OK("不可发送") })
	for _, tc := range []struct {
		path   string
		code   int
		marker string
	}{
		{"/save", 200, "1"}, {"/data", 200, ""}, {"/invalid", 500, "1"},
	} {
		written = false
		rec := serve(r, http.MethodPost, tc.path, nil, "")
		if !written || size == 0 || int64(rec.Body.Len()) != size || rec.Code != tc.code || rec.Header().Get("X-UI-Action") != tc.marker || strings.Contains(rec.Body.String(), "不可发送") {
			t.Fatalf("%s 中间件读取结果与最终回执不一致，状态 %d，中间件字节数 %d，正文 %q", tc.path, rec.Code, size, rec.Body.String())
		}
	}
}
