package main

import (
	"go_wp/pkg/web/webtest"
	"strings"
	"testing"
)

// 自动规则只在「能证明等价」的地方生效。
func TestRewriteSourceAutoRules(t *testing.T) {
	src := `package demo

import (
	"context"

	"github.com/gin-gonic/gin"
)

func handle(c *gin.Context) {
	c.Status(204)
	c.Data(200, "application/json", []byte("{}"))
	c.JSON(200, map[string]any{"ok": true})
}

var mw gin.HandlerFunc
var engine *gin.Engine
var group *gin.RouterGroup
var _ = context.Background()
`
	res := RewriteSource(src)
	if !res.Changed {
		t.Fatal("应产生改写")
	}
	for _, want := range []string{
		`"go_wp/pkg/web"`,
		`func handle(c *web.Ctx)`,
		`c.WriteHeader(204)`,
		`c.Bytes(200, "application/json"`,
		`c.JSON(200, map[string]any{"ok": true})`,
		`var mw web.Middleware`,
		`var engine *web.Router`,
		`var group *web.Router`,
	} {
		if !strings.Contains(res.Output, want) {
			t.Fatalf("改写结果缺少 %q:\n%s", want, res.Output)
		}
	}
	if StillImportsGin(res.Output) {
		t.Fatalf("改写后仍引用 gin:\n%s", res.Output)
	}
}

// 需要语义判断的部分一律不动，只进人工清单。
func TestRewriteSourceKeepsManualCases(t *testing.T) {
	src := `package demo

import "github.com/gin-gonic/gin"

func boot() {
	r := web.New(nil)
	_ = r
}

func setup(t *testing.T) {
	c, _ := gin.CreateTestContext(nil)
	c.SetCookie("sid", "v", 3600, "/", "example.com", false, true)
	_ = c
}
`
	res := RewriteSource(src)
	// SetMode 与 CreateTestContext 现在有确定改写：模式行删除、测试上下文换成 webtest。
	if strings.Contains(res.Output, "gin.SetMode") {
		t.Fatalf("SetMode 行应被删除:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, "webtest.Context(nil, nil)") {
		t.Fatalf("测试上下文应改写成 webtest.Context:\n%s", res.Output)
	}
	for _, mustKeep := range []string{"web.New(nil)"} {
		if !strings.Contains(res.Output, mustKeep) {
			t.Fatalf("人工项被误改：%q 不应消失:\n%s", mustKeep, res.Output)
		}
	}
	names := map[string]bool{}
	for _, m := range res.Manual {
		names[m.Name] = true
	}
	for _, want := range []string{
		"gin.New / gin.Default",
		"c.SetCookie 七参数写法",
	} {
		if !names[want] {
			t.Fatalf("人工清单缺少 %q: %+v", want, res.Manual)
		}
	}
	for _, m := range res.Manual {
		if m.Count <= 0 || strings.TrimSpace(m.Why) == "" {
			t.Fatalf("人工项必须带次数与理由: %+v", m)
		}
	}
}

// 已迁移的文件不应再被改动（幂等）。
func TestRewriteSourceIsIdempotent(t *testing.T) {
	src := `package demo

import "go_wp/pkg/web"

func handle(c *web.Ctx) { c.String(200, "ok") }
`
	res := RewriteSource(src)
	if res.Changed {
		t.Fatalf("已是新形状的文件不应改动:\n%s", res.Output)
	}
}
