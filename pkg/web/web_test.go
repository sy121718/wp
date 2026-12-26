package web

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/facing"
)

// 本文件的用例是 S0 的「契约证明」：在尚未切换任何既有路由之前，
// 先证明底座对 404/405、路径规范化、协议分流的错误输出、流式穿透
// 与「已写出不重写」这五件事都有确定行为。

func serve(r *Router, method, target string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRouterNotFoundAndMethodNotAllowed(t *testing.T) {
	r := New(nil)
	r.GET("/admin/list", func(c *Ctx) Result { return OK("ok") })

	if rec := serve(r, http.MethodGet, "/admin/missing", nil, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("未知路径应 404，得到 %d", rec.Code)
	} else if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("兜底 404 应是 JSON，得到 %q", ct)
	}

	rec := serve(r, http.MethodPost, "/admin/list", nil, "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("路径存在但方法不匹配应 405，得到 %d", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); allow != http.MethodGet {
		t.Errorf("405 应带 Allow: GET，得到 %q", allow)
	}
}

func TestRouterPathNormalizationKeepsTrailingSlash(t *testing.T) {
	r := New(nil)
	r.GET("/admin", func(c *Ctx) Result { return OK("no-slash") })
	r.GET("/admin/", func(c *Ctx) Result { return OK("slash") })

	for target, want := range map[string]string{
		"/admin":        "no-slash",
		"/admin/":       "slash",
		"/admin//":      "slash",
		"/admin/./x/..": "slash",
	} {
		rec := serve(r, http.MethodGet, target, nil, "")
		if rec.Code != http.StatusOK {
			t.Errorf("%s 应命中路由，得到 %d", target, rec.Code)
			continue
		}
		if got := rec.Body.String(); !strings.Contains(got, want) {
			t.Errorf("%s 命中了错误路由：期望 %q，得到 %s", target, want, got)
		}
	}
}

func TestRouterGroupPrefixAndMiddlewareInheritance(t *testing.T) {
	var order []string
	mark := func(name string) Middleware {
		return func(c *Ctx) {
			order = append(order, name)
			c.Next()
		}
	}
	r := New(nil)
	r.Use(mark("global"))
	admin := r.Group("/admin", mark("admin"))
	system := admin.Group("/system", mark("system"))
	system.GET("/diagnostics/{id}", func(c *Ctx) Result {
		return OK(c.Param("id"))
	})

	rec := serve(r, http.MethodGet, "/admin/system/diagnostics/42", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("嵌套分组路由应命中，得到 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "42") {
		t.Errorf("路径参数应传入处理函数，得到 %s", rec.Body.String())
	}
	if strings.Join(order, ",") != "global,admin,system" {
		t.Errorf("中间件顺序应按注册层级由外到内，得到 %v", order)
	}
}

func TestRouterErrorFollowsDeclaredProtocol(t *testing.T) {
	r := New(nil)
	deny := func(c *Ctx) {
		c.AbortWith(Err(http.StatusForbidden, "没有权限"))
	}
	r.Group("/admin", deny).GET("/page", func(c *Ctx) Result { return OK("never") })

	// HTML 协议：只输出局部错误片段，不能把整页壳或登录页塞进交换目标。
	rec := serve(r, http.MethodGet, "/admin/page", nil, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("HTML 协议失败应保留真实状态码，得到 %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") || strings.Contains(body, "<body") {
		t.Errorf("局部失败不应携带整页壳：%s", body)
	}
	if !strings.Contains(body, `data-error`) || !strings.Contains(body, "没有权限") {
		t.Errorf("局部失败应输出错误区片段：%s", body)
	}

	// JSON 协议：同一份失败按数据出口形状输出。
	jr := New(nil)
	api := jr.Group("/api", deny)
	api.HandleWithProtocol(http.MethodGet, "/items", ProtocolJSON, func(c *Ctx) Result { return OK("never") })
	rec = serve(jr, http.MethodGet, "/api/items", nil, "")
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("JSON 协议失败应返回 JSON，得到 %q", ct)
	}
	if !strings.Contains(rec.Body.String(), `"code":403`) {
		t.Errorf("JSON 失败应带真实状态码：%s", rec.Body.String())
	}
}

func TestStreamFlushPenetratesResponseController(t *testing.T) {
	r := New(nil)
	r.HandleWithProtocol(http.MethodGet, "/events", ProtocolStream, func(c *Ctx) Result {
		return WriteStream(func(w io.Writer) error {
			if _, err := w.Write([]byte("event: ready\ndata: 1\n\n")); err != nil {
				return err
			}
			// Flush 必须经 Unwrap 落到真实写出器上，否则 SSE 要等连接关闭才可见。
			return http.NewResponseController(c.Writer()).Flush()
		})
	})

	rec := serve(r, http.MethodGet, "/events", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("流式端点应 200，得到 %d", rec.Code)
	}
	if rec.Body.String() != "event: ready\ndata: 1\n\n" {
		t.Errorf("流式正文被改写：%q", rec.Body.String())
	}
	if !rec.Flushed {
		t.Error("Flush 没有穿透到写出器（SSE 会失效）")
	}
}

func TestWrittenResponseIsNotRewritten(t *testing.T) {
	r := New(nil)
	r.GET("/done", func(c *Ctx) Result {
		// 处理函数自己写完正文后返回失败：响应已经发出，不能改状态码或追加内容。
		c.Writer().WriteHeader(http.StatusCreated)
		_, _ = c.Writer().Write([]byte("created"))
		return Err(http.StatusInternalServerError, "迟到的错误")
	})

	rec := serve(r, http.MethodGet, "/done", nil, "")
	if rec.Code != http.StatusCreated {
		t.Errorf("已写出的状态码被重写为 %d", rec.Code)
	}
	if rec.Body.String() != "created" {
		t.Errorf("已写出的正文被重写：%q", rec.Body.String())
	}
}

func TestFormBindingRejectsNonFormEncoding(t *testing.T) {
	type saveReq struct {
		Name string `form:"name"`
	}
	r := New(nil)
	r.HandleWithProtocol(http.MethodPost, "/save", ProtocolJSON, func(c *Ctx) Result {
		req, err := c.Form[saveReq]()
		if err != nil {
			if errors.Is(err, ErrFormContentType) {
				return Err(http.StatusBadRequest, "只接受表单")
			}
			return Err(http.StatusBadRequest, err.Error())
		}
		return OK(req.Name)
	})

	rec := serve(r, http.MethodPost, "/save", strings.NewReader(`{"name":"x"}`), "application/json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("JSON 体打到表单端点应 400，得到 %d", rec.Code)
	}

	rec = serve(r, http.MethodPost, "/save", strings.NewReader("name=商品"), "application/x-www-form-urlencoded")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "商品") {
		t.Fatalf("表单编码应绑定成功，得到 %d %s", rec.Code, rec.Body.String())
	}
}

func TestFormBindingIgnoresQueryString(t *testing.T) {
	type saveReq struct {
		Name string `form:"name"`
	}
	r := New(nil)
	r.HandleWithProtocol(http.MethodPost, "/save", ProtocolJSON, func(c *Ctx) Result {
		req, _ := c.Form[saveReq]()
		if req.Name != "" {
			return Err(http.StatusBadRequest, "不该从查询串取值")
		}
		return OK("empty")
	})

	rec := serve(r, http.MethodPost, "/save?name=query", strings.NewReader("other=1"), "application/x-www-form-urlencoded")
	if rec.Code != http.StatusOK {
		t.Fatalf("查询串不应混入表单绑定，得到 %d %s", rec.Code, rec.Body.String())
	}
}

func TestJSONBindingRejectsEmptyBody(t *testing.T) {
	type payload struct {
		Title string `json:"title"`
	}
	r := New(nil)
	r.HandleWithProtocol(http.MethodPost, "/items", ProtocolJSON, func(c *Ctx) Result {
		if _, err := c.BindJSON[payload](); err != nil {
			if errors.Is(err, ErrEmptyJSONBody) {
				return Err(http.StatusBadRequest, "请求体为空")
			}
			return Err(http.StatusBadRequest, err.Error())
		}
		return OK("never")
	})

	if rec := serve(r, http.MethodPost, "/items", strings.NewReader("  \n"), "application/json"); rec.Code != http.StatusBadRequest {
		t.Errorf("空 JSON 体应 400，得到 %d", rec.Code)
	}
}

func TestQueryBindingReadsOnlyURLValues(t *testing.T) {
	type listReq struct {
		Page string   `query:"page"`
		Tags []string `query:"tag"`
	}
	r := New(nil)
	r.HandleWithProtocol(http.MethodGet, "/items", ProtocolJSON, func(c *Ctx) Result {
		req, err := c.BindQuery[listReq]()
		if err != nil {
			return Err(http.StatusBadRequest, err.Error())
		}
		return OK(fmt.Sprintf("%s/%s", req.Page, strings.Join(req.Tags, ",")))
	})

	rec := serve(r, http.MethodGet, "/items?page=2&tag=a&tag=b", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "2/a,b") {
		t.Fatalf("查询串绑定失败：%d %s", rec.Code, rec.Body.String())
	}
}

func TestViewWithoutRendererFails(t *testing.T) {
	r := New(nil)
	r.GET("/page", func(c *Ctx) Result { return c.View("index.html") })

	rec := serve(r, http.MethodGet, "/page", nil, "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("未注入渲染端口时应 500（而不是空 200），得到 %d", rec.Code)
	}
}

func TestRouterFailureWithoutRendererUsesErrorStatus(t *testing.T) {
	private := errors.New("private database diagnostic")
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"超限优先", fmt.Errorf("private: %w", facing.WithStatus(&http.MaxBytesError{Limit: 1}, 400)), 413},
		{"业务错误", facing.New("ErrNoStatus"), 400},
		{"显式冲突", fmt.Errorf("private: %w", facing.WithStatus(private, 409)), 409},
		{"显式服务错误", facing.WithStatus(facing.New("ErrService"), 503), 503},
		{"未知错误", private, 500},
		{"拒绝成功码", facing.WithStatus(facing.New("ErrInvalid"), 200), 500},
		{"拒绝重定向", facing.WithStatus(private, 302), 500},
		{"拒绝越界状态", facing.WithStatus(private, 600), 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := New(nil)
			r.JSON().GET("/data", func(*Ctx) (any, error) { return nil, tc.err })
			r.POST("/action", func(*Ctx) error { return tc.err })
			for path, method := range map[string]string{"/data": http.MethodGet, "/action": http.MethodPost} {
				rec := serve(r, method, path, nil, "")
				body := rec.Body.String()
				if rec.Code != tc.status || !strings.Contains(body, fmt.Sprintf(`"code":%d`, tc.status)) || !strings.Contains(body, FallbackMessage(tc.status)) || strings.Contains(body, "private") || strings.Contains(body, "ErrNoStatus") {
					t.Errorf("%s HTTP %d %s", path, rec.Code, body)
				}
			}
		})
	}
}
