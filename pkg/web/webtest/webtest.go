// Package webtest 提供测试侧的请求与上下文构造器。
//
// 它的存在理由是 T56 迁移里最高频的一类改写：`gin.CreateTestContext` 与
// `web.New(nil)` + `SetMode(gin.TestMode)`。web 的 Ctx 由 Router 产生，测试里要么
// 走 Router（真实链路），要么显式造一个（单测处理器）。这两条路各给一个入口，
// 测试代码不需要知道 Ctx 的内部字段。
package webtest

import (
	"net/http"
	"net/http/httptest"
	"strings"

	"go_wp/pkg/web"
)

// StubRenderer 是渲染器桩：把模板名与数据交给断言方，不产生真实 HTML。
type StubRenderer struct {
	// Calls 记录每次渲染请求，便于断言「选了哪个模板、带了什么数据」。
	Calls []RenderCall
}

// RenderCall 是一次渲染请求的事实。
type RenderCall struct {
	Status   int
	Template string
	Data     any
}

// View 实现 web.Renderer。
func (s *StubRenderer) View(_ http.ResponseWriter, _ *http.Request, status int, template string, data any) error {
	s.Calls = append(s.Calls, RenderCall{Status: status, Template: template, Data: data})
	return nil
}

// Last 返回最后一次渲染事实（没有时为 nil）。
func (s *StubRenderer) Last() *RenderCall {
	if len(s.Calls) == 0 {
		return nil
	}
	return &s.Calls[len(s.Calls)-1]
}

// NewRouter 建一个带桩渲染器的 Router；返回 Router 与渲染器，便于断言模板选择。
func NewRouter() (*web.Router, *StubRenderer) {
	r := &StubRenderer{}
	return web.New(r), r
}

// Context 造一个独立上下文（等价 gin.CreateTestContext 的用途）。
//
// 不传 w 时内部用 httptest 的 Recorder：单测处理器只需要一个可写的出口。
func Context(req *http.Request, w http.ResponseWriter) *web.Ctx {
	if w == nil {
		w = httptest.NewRecorder()
	}
	if req == nil {
		req = httptest.NewRequest(http.MethodGet, "/", nil)
	}
	return web.NewContext(w, req)
}

// GET / POST 是发一次请求并返回响应的便捷入口。
func GET(h http.Handler, target string) *httptest.ResponseRecorder {
	return Do(h, httptest.NewRequest(http.MethodGet, target, nil))
}

// POST 发一次 JSON 或表单请求（body 由调用方给）。
func POST(h http.Handler, target, contentType string, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return Do(h, req)
}

// Do 直接跑一次请求。
func Do(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
