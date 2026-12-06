package webtest

import (
	"net/http"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

// 真实链路：注册 → 请求 → 桩渲染器收到模板名与数据。
func TestRouterRendersThroughStub(t *testing.T) {
	r, renderer := NewRouter()
	r.GET("/p", func(c *web.Ctx) web.Result {
		return web.View(http.StatusOK, "admin/demo", map[string]any{"id": "1"})
	})

	rec := GET(r, "/p")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码不符: %d", rec.Code)
	}
	last := renderer.Last()
	if last == nil || last.Template != "admin/demo" {
		t.Fatalf("渲染器未收到模板名: %+v", last)
	}
}

// 独立上下文：等价 gin.CreateTestContext 的用途，能读参数与查询串。
func TestStandaloneContext(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "/x/42?q=7", nil)
	if err != nil {
		t.Fatal(err)
	}
	c := Context(req, nil)
	c.Params = map[string]string{"id": "42"}

	if got := c.Param("id"); got != "42" {
		t.Fatalf("路径参数不符: %q", got)
	}
	if got := c.QueryValue("q"); got != "7" {
		t.Fatalf("查询参数不符: %q", got)
	}
	// 未传 w 时内部用 recorder，写出应当成功且可读回。
	c.String(http.StatusOK, "ok")
	if !c.Written() {
		t.Fatal("写出后 Written() 应为真")
	}
}

// POST 便捷入口会带上 Content-Type，便于测表单与 JSON 两类绑定。
func TestPostSetsContentType(t *testing.T) {
	r, _ := NewRouter()
	r.POST("/f", func(c *web.Ctx) web.Result {
		if c.GetHeader("Content-Type") != "application/x-www-form-urlencoded" {
			c.String(http.StatusBadRequest, "缺 Content-Type")
			return nil
		}
		c.String(http.StatusOK, "ok")
		return nil
	})

	rec := POST(r, "/f", "application/x-www-form-urlencoded", "a=1")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("POST 入口不符: code=%d body=%q", rec.Code, rec.Body.String())
	}
}
