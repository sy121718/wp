package view

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

// TestFailureProtocolAvailableBeforeRouteMiddleware 验证提前拒绝也能识别注册时声明的协议。
func TestFailureProtocolAvailableBeforeRouteMiddleware(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fragment bool
	}{
		{"page", false},
		{"fragment", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := web.New(nil)
			calls := 0
			engine.Use(FailureMiddleware(func(c *web.Ctx, status int, scene string, err error) {
				calls++
				if status != http.StatusForbidden || scene != "early" || IsFragment(c) != tc.fragment {
					t.Fatalf("失败出口上下文错误：status=%d scene=%q fragment=%v", status, scene, IsFragment(c))
				}
				c.Bytes(status, "text/html; charset=utf-8", []byte("failure"))
			}))
			engine.Use(func(c *web.Ctx) {
				FailStatus(c, http.StatusForbidden, "early", facing.New("sysErrNoPerm"))
				c.Abort()
			})
			group := engine.Group("/arbitrary")
			if tc.fragment {
				group = group.Fragment()
			} else {
				group = group.Page()
			}
			group.POST("/:id", func(c *web.Ctx) { t.Fatal("拒绝后不得执行处理器") })
			for _, accept := range []string{"application/json", "text/html"} {
				req := httptest.NewRequest(http.MethodPost, "/arbitrary/123", nil)
				req.Header.Set("Accept", accept)
				req.Header.Set("HX-Request", "true")
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, req)
				if rec.Code != http.StatusForbidden || rec.Body.String() != "failure" {
					t.Fatalf("提前拒绝未使用声明出口：%d %s", rec.Code, rec.Body.String())
				}
			}
			if calls != 2 {
				t.Fatalf("重复或遗漏失败输出：%d", calls)
			}
		})
	}
}

func TestDataRouteCannotBecomeHTMLByRequestHeaders(t *testing.T) {
	engine := web.New(nil)
	engine.Use(FailureMiddleware(func(c *web.Ctx, status int, scene string, err error) {
		t.Fatal("未声明 HTML 的数据端点不能进入 HTML 出口")
	}))
	engine.GET("/data", func(c *web.Ctx) { FailScene(c, "data", errors.New("SQLSTATE private detail")) })
	req := httptest.NewRequest(http.MethodGet, "/data", nil)
	req.Header.Set("Accept", "text/html")
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || strings.Contains(rec.Body.String(), "SQLSTATE") {
		t.Fatalf("数据失败协议或保密边界错误：%d %s", rec.Code, rec.Body.String())
	}
}

func TestFailureWriterIsRequestLocalAndWritesOnce(t *testing.T) {
	makeEngine := func(body string) *web.Router {
		engine := web.New(nil)
		engine.Use(FailureMiddleware(func(c *web.Ctx, status int, scene string, err error) {
			c.String(status, "%s", body)
		}))
		engine.Group("").Fragment().GET("/", func(c *web.Ctx) {
			FailScene(c, "test", facing.New("sysErrBadParam"))
			FailScene(c, "test", errors.New("second"))
		})
		return engine
	}
	first, second := makeEngine("first"), makeEngine("second")
	for i := 0; i < 4; i++ {
		for _, tc := range []struct {
			engine *web.Router
			body   string
		}{{first, "first"}, {second, "second"}} {
			rec := httptest.NewRecorder()
			tc.engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if rec.Code != http.StatusBadRequest || rec.Body.String() != tc.body {
				t.Fatalf("失败出口跨请求串用或重复写入：%d %q", rec.Code, rec.Body.String())
			}
		}
	}
}

func TestFailStatusKeepsPreRenderedTextFact(t *testing.T) {
	engine := web.New(nil)
	engine.GET("/data", func(c *web.Ctx) {
		FailStatus(c, http.StatusUnprocessableEntity, "workbench", facing.NewText("预览编译失败：节点 acc1 缺少内容"))
	})
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/data", nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("状态码应保持 422，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "预览编译失败：节点 acc1 缺少内容") {
		t.Fatalf("已成句的受控消息不得被二次取词改写：%s", rec.Body.String())
	}
}

func TestQueryBindingFailureDefaultsToJSON(t *testing.T) {
	engine := web.New(nil)
	engine.GET("/data", func(c *web.Ctx) {
		_, err := binding.Query[struct {
			ID int `form:"id" binding:"required"`
		}](c)
		if err != nil {
			FailScene(c, "test", err)
		}
	})
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/data", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("参数错误应返回 400，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("未声明 HTML 的端点应返回 JSON，实际 %q", rec.Header().Get("Content-Type"))
	}
}
