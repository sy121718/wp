package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// markHandler 返回一个把标识写进响应头的处理器：断言用响应头而不是响应体，
// 因为 HEAD 在真机由 net/http 丢弃正文，但 httptest.ResponseRecorder 仍会记录下来。
func markHandler(tag string, params ...string) Handler {
	return func(c *Ctx) Result {
		c.Header().Set("X-Handler", tag)
		for _, name := range params {
			c.Header().Add("X-Param-"+name, c.Param(name))
		}
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	}
}

// TestRoutePriorityWildcardRegisteredBeforeStatic 覆盖「先注册通配、后注册静态」：
// 匹配优先级由段类型决定，与注册顺序无关——静态段 /files/special 命中静态处理器，
// 而不是先注册的 /files/{path...}。
func TestRoutePriorityWildcardRegisteredBeforeStatic(t *testing.T) {
	r := New(nil)
	// 先注册通配
	r.GET("/files/{path...}", markHandler("wildcard", "path"))
	// 后注册静态
	r.GET("/files/special", markHandler("static"))

	cases := []struct {
		path      string
		wantTag   string
		wantParam string // 通配命中的 path 参数值；静态命中判定为空
	}{
		{path: "/files/special", wantTag: "static"},
		{path: "/files/a/b.txt", wantTag: "wildcard", wantParam: "a/b.txt"},
		// 末尾通配允许匹配空剩余段：/files 命中 /files/{path...}，path 为空串。
		{path: "/files", wantTag: "wildcard", wantParam: ""},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: 状态码 want 200, got %d", tc.path, rec.Code)
		}
		if got := rec.Header().Get("X-Handler"); got != tc.wantTag {
			t.Fatalf("%s: 命中处理器 want %q, got %q（静态段必须优先于末尾通配，与注册顺序无关）", tc.path, tc.wantTag, got)
		}
		if got := rec.Header().Get("X-Param-path"); got != tc.wantParam {
			t.Fatalf("%s: 通配参数 path want %q, got %q", tc.path, tc.wantParam, got)
		}
	}
}

// TestRoutePrioritySameLevelParamNames 覆盖「同层多个参数名」的真实行为：
// 同一层位置只对应一个参数子节点，参数名不是共享的——每个路由保留自己声明的名字。
//   - 不同方法：两条路由都可达，各自捕获到自己的参数名（GET 拿到 a，POST 拿到 b）；
//   - 同一方法：注册期不报错，后注册者被先注册者遮蔽（匹配仍走第一条，参数名也是第一条的）。
func TestRoutePrioritySameLevelParamNames(t *testing.T) {
	r := New(nil)
	r.GET("/flat/{a}", markHandler("get-a", "a", "b"))
	r.POST("/flat/{b}", markHandler("post-b", "a", "b"))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/flat/x1", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("X-Handler") != "get-a" {
		t.Fatalf("GET /flat/x1: want 200 + get-a, got %d + %q", rec.Code, rec.Header().Get("X-Handler"))
	}
	if got := rec.Header().Get("X-Param-a"); got != "x1" {
		t.Fatalf("GET /flat/x1: 参数 a want %q, got %q", "x1", got)
	}
	if got := rec.Header().Get("X-Param-b"); got != "" {
		t.Fatalf("GET /flat/x1: 参数 b 不该被填充, got %q", got)
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/flat/x2", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("X-Handler") != "post-b" {
		t.Fatalf("POST /flat/x2: want 200 + post-b, got %d + %q", rec.Code, rec.Header().Get("X-Handler"))
	}
	if got := rec.Header().Get("X-Param-b"); got != "x2" {
		t.Fatalf("POST /flat/x2: 参数 b want %q, got %q", "x2", got)
	}
	if got := rec.Header().Get("X-Param-a"); got != "" {
		t.Fatalf("POST /flat/x2: 参数 a 不该被填充, got %q", got)
	}

	// 同方法同位置：注册期不报错，后注册者不参与匹配（先注册优先）。
	r.GET("/flat2/{a}", markHandler("get-a", "a", "b"))
	r.GET("/flat2/{b}", markHandler("get-b", "a", "b"))

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/flat2/y", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("X-Handler") != "get-a" {
		t.Fatalf("GET /flat2/y: 同方法同层先注册者优先，want 200 + get-a, got %d + %q", rec.Code, rec.Header().Get("X-Handler"))
	}
	if got := rec.Header().Get("X-Param-a"); got != "y" {
		t.Fatalf("GET /flat2/y: 参数 a want %q, got %q", "y", got)
	}
	if got := rec.Header().Get("X-Param-b"); got != "" {
		t.Fatalf("GET /flat2/y: 后注册的 {b} 不参与匹配，参数 b 不该被填充, got %q", got)
	}
}

// TestRoutePriorityHeadReusesGet 覆盖 HEAD 与 GET 的关系：只注册 GET 时，
// HEAD 请求复用 GET 处理器（状态码同 GET，不返回 405）。
func TestRoutePriorityHeadReusesGet(t *testing.T) {
	r := New(nil)
	r.GET("/probe", markHandler("get-probe"))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/probe", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD /probe: 状态码 want 200（复用 GET 处理器，不是 405）, got %d", rec.Code)
	}
	if got := rec.Header().Get("X-Handler"); got != "get-probe" {
		t.Fatalf("HEAD /probe: 处理器 want %q, got %q", "get-probe", got)
	}
	if allow := rec.Header().Get("Allow"); allow != "" {
		t.Fatalf("HEAD /probe: 复用 GET 时不该写 Allow 头, got %q", allow)
	}

	// 显式注册 HEAD 时，HEAD 处理器优先于 GET 复用。
	r.HEAD("/probe2", markHandler("head-probe2"))
	r.GET("/probe2", markHandler("get-probe2"))

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/probe2", nil))
	if got := rec.Header().Get("X-Handler"); got != "head-probe2" {
		t.Fatalf("HEAD /probe2: 显式 HEAD 处理器优先, want %q, got %q", "head-probe2", got)
	}
}

// TestRoutePriorityStaticMethodMissFallsBackToParam 覆盖静态表与动态树之间的回退：
// 静态路径存在但当前方法没注册时不直接判 405，而是继续在前缀树里找当前方法。
func TestRoutePriorityStaticMethodMissFallsBackToParam(t *testing.T) {
	r := New(nil)
	r.POST("/users/new", markHandler("post-new"))
	r.GET("/users/{id}", markHandler("get-id", "id"))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/new", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /users/new: want 200（回落到 GET /users/{id}）, got %d", rec.Code)
	}
	if got := rec.Header().Get("X-Handler"); got != "get-id" {
		t.Fatalf("GET /users/new: 命中处理器 want %q, got %q", "get-id", got)
	}
	if got := rec.Header().Get("X-Param-id"); got != "new" {
		t.Fatalf("GET /users/new: 参数 id want %q, got %q", "new", got)
	}

	// 静态与动态都没有当前方法时才 405，Allow 汇总两侧的方法。
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/users/new", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE /users/new: want 405, got %d", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); allow != "GET, POST" {
		t.Fatalf("DELETE /users/new: Allow want %q, got %q", "GET, POST", allow)
	}
}
