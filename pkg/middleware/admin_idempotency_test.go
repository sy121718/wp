package middleware

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/enums"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func adminWrite(t *testing.T, r *web.Router, req *http.Request, code int, state string, replayed bool) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	h := rec.Result().Header
	if rec.Code != code || h.Get(HeaderIdempotencyStatus) != state || (h.Get(HeaderIdempotencyReplayed) == "true") != replayed {
		t.Fatalf("预期 %d %q 回放 %t，实际 %d %v %s", code, state, replayed, rec.Code, h, rec.Body.String())
	}
	return rec
}

func adminRequest(path, key, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if key != "" {
		req.Header.Set(IdempotencyKeyHeader, key)
	}
	return req
}

func TestAdminIdempotencyRechecksCSRFAndBindsForm(t *testing.T) {
	store := newMemIdemStore()
	r := web.New(nil)
	view.InstallOnRouter(r)
	csrf := &fixedCSRFStore{token: "one"}
	r.Use(withUserID(7), CSRFMiddleware(csrf), AdminIdempotencyMiddleware(store))
	calls := 0
	r.POST("/projects/{project}/save", func(c *web.Ctx) error {
		calls++
		var input struct {
			Name string `form:"name"`
		}
		if err := c.BindFormInto(&input); err != nil {
			return err
		}
		if input.Name != "品牌" {
			return enums.Err(enums.ErrInvalidParams)
		}
		return nil
	})
	const path = "/projects/a/save?lang=zh"
	const first = "csrf_token=one&name=品牌&siteId=1&v=1&v=2"
	const next = "v=1&v=2&name=品牌&siteId=1&csrf_token=two"
	a := adminWrite(t, r, adminRequest(path, "intent", first), 200, "accepted", false)
	csrf.token = "two"
	adminWrite(t, r, adminRequest(path, "intent", first), 403, "", false)
	b := adminWrite(t, r, adminRequest(path, "intent", next), 200, "accepted", true)
	if a.Body.String() != b.Body.String() || b.Header().Get("X-UI-Action") != "1" {
		t.Fatalf("回执不一致 %s %s", a.Body, b.Body)
	}
	for _, body := range []string{strings.Replace(next, "siteId=1", "siteId=2", 1), strings.Replace(next, "v=1&v=2", "v=2&v=1", 1)} {
		adminWrite(t, r, adminRequest(path, "intent", body), 409, "conflict", false)
	}
	for _, target := range []string{"/projects/b/save?lang=zh", "/projects/a/save?lang=en"} {
		adminWrite(t, r, adminRequest(target, "intent", next), 409, "conflict", false)
	}
	if calls != 1 || store.save != 1 {
		t.Fatalf("应只执行一次，实际 %d/%d", calls, store.save)
	}
	adminWrite(t, r, adminRequest(path, "new", next), 200, "accepted", false)
	adminWrite(t, r, adminRequest(path, "", next), 200, "", false)
	if calls != 3 || store.save != 2 {
		t.Fatalf("新操作和无标识旧入口应独立执行 %d/%d", calls, store.save)
	}
}

func TestAdminIdempotencyMultipartContent(t *testing.T) {
	r := web.New(nil)
	calls := 0
	r.Use(withUserID(7), AdminIdempotencyMiddleware(newMemIdemStore()))
	r.POST("/upload", func(c *web.Ctx) error {
		calls++
		var form struct {
			Photo *multipart.FileHeader `form:"photo"`
		}
		if err := c.FormMultipart(&form); err != nil {
			return err
		}
		if form.Photo == nil || form.Photo.Filename != "a.png" || form.Photo.Size != 4 {
			t.Fatal("摘要读取破坏上传绑定")
		}
		return nil
	})
	makeReq := func(name, content string) *http.Request {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		f, err := w.CreateFormFile("photo", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(f, content); err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		req := adminRequest("/upload", "upload", buf.String())
		req.Header.Set("Content-Type", w.FormDataContentType())
		return req
	}
	adminWrite(t, r, makeReq("a.png", "file"), 200, "accepted", false)
	adminWrite(t, r, makeReq("a.png", "file"), 200, "accepted", true)
	adminWrite(t, r, makeReq("b.png", "file"), 409, "conflict", false)
	adminWrite(t, r, makeReq("a.png", "data"), 409, "conflict", false)
	if calls != 1 {
		t.Fatal("重复上传")
	}
}

type brokenFinish struct{ *memIdemStore }

func (s brokenFinish) Finish(context.Context, int64, int, []byte) error {
	return errors.New("不可用")
}

func TestAdminIdempotencyOnlyReplaysSafeReceipts(t *testing.T) {
	r := web.New(nil)
	store := newMemIdemStore()
	calls := 0
	r.Use(withUserID(7))
	group := r.Group("", AdminIdempotencyMiddleware(store))
	group.Action().POST("/reject", func(c *web.Ctx) {
		calls++
		response.Action(c, 422, response.UIMessage{Message: "请修正", Fields: map[string]string{"name": "必填"}})
	})
	group.Action().POST("/unknown", func(c *web.Ctx) { calls++; response.Action(c, 500, response.UIMessage{Message: "未确认"}) })
	group.Action().POST("/timeout", func(c *web.Ctx) {
		calls++
		response.Action(c, http.StatusRequestTimeout, response.UIMessage{Message: "操作超时"})
	})
	group.Fragment().POST("/fragment-rejected", func(c *web.Ctx) {
		calls++
		c.WriteHeader(http.StatusUnprocessableEntity)
		if _, err := io.WriteString(c.Writer(), "<p>旧反馈</p>"); err != nil {
			t.Fatal(err)
		}
	})
	group.Action().POST("/invalid", func(c *web.Ctx) {
		calls++
		c.SetHeader("X-UI-Action", "1")
		c.JSON(200, map[string]any{"code": 400, "message": "错误的成功回执"})
	})
	group.Fragment().POST("/fragment", func(c *web.Ctx) {
		calls++
		if _, err := io.WriteString(c.Writer(), "<section>旧令牌</section>"); err != nil {
			t.Fatal(err)
		}
	})
	r.Action().POST("/failed", AdminIdempotencyMiddleware(brokenFinish{store}), func(c *web.Ctx) error { calls++; return nil })
	r.Action().POST("/unavailable", AdminIdempotencyMiddleware(nil), func(c *web.Ctx) error { t.Fatal("无存储不能执行"); return nil })
	send := func(path string, code int, state string, replayed bool) *httptest.ResponseRecorder {
		t.Helper()
		return adminWrite(t, r, adminRequest(path, path, ""), code, state, replayed)
	}
	send("/reject", 422, "rejected", false)
	if rec := send("/reject", 422, "rejected", true); !strings.Contains(rec.Body.String(), "必填") {
		t.Fatal("回放未保留字段反馈")
	}
	send("/unknown", 500, "pending", false)
	send("/unknown", 409, "pending", false)
	send("/timeout", 408, "pending", false)
	send("/timeout", 409, "pending", false)
	send("/failed", 200, "accepted", false)
	send("/failed", 409, "pending", false)
	send("/unavailable", 503, "unavailable", false)
	send("/invalid", 200, "pending", false)
	send("/invalid", 409, "pending", false)
	send("/fragment-rejected", 422, "rejected", false)
	if rec := send("/fragment-rejected", 422, "rejected", false); strings.Contains(rec.Body.String(), "旧反馈") {
		t.Fatal("不能回放旧反馈")
	}
	send("/fragment", 200, "accepted", false)
	if rec := send("/fragment", 409, "completed", false); strings.Contains(rec.Body.String(), "旧令牌") {
		t.Fatal("不能回放旧页面")
	}
	for _, row := range store.rows {
		if bytes.Contains(row.ResponseBody, []byte("旧令牌")) {
			t.Fatal("不应存储页面内容")
		}
	}
	if calls != 7 {
		t.Fatalf("重复请求进入处理器，执行 %d 次", calls)
	}
}

func TestAdminIdempotencyPreflight(t *testing.T) {
	r := web.New(nil)
	store := newMemIdemStore()
	guard := AdminIdempotencyMiddleware(store)
	blocked := func(*web.Ctx) error { t.Fatal("不应执行"); return nil }
	r.POST("/anonymous", guard, blocked)
	r.POST("/save", withUserID(7), RequestBodyLimitMiddleware(4, 4), guard, blocked)
	adminWrite(t, r, adminRequest("/anonymous", "key", ""), 401, "", false)
	adminWrite(t, r, adminRequest("/save", strings.Repeat("k", 129), ""), 400, "", false)
	req := adminRequest("/save", "key", "abcde")
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/json")
	adminWrite(t, r, req, 413, "", false)
	if len(store.rows) != 0 {
		t.Fatal("前置失败不能占用记录")
	}
}

func TestAdminIdempotencyPanic(t *testing.T) {
	for _, phase := range []string{"回执前", "已缓冲回执"} {
		t.Run(phase, func(t *testing.T) {
			r := web.New(nil)
			view.InstallOnRouter(r)
			store := newMemIdemStore()
			r.Use(Recovery(), withUserID(7), AdminIdempotencyMiddleware(store))
			calls := 0
			r.Action().POST("/save", func(c *web.Ctx) {
				calls++
				if phase == "已缓冲回执" {
					response.Action(c, 200, response.UIMessage{Message: "旧回执"})
				}
				panic("处理器异常")
			})
			rec := adminWrite(t, r, adminRequest("/save", "x", ""), 500, "pending", false)
			if _, ok := savedAction(500, rec.Body.Bytes()); !ok || strings.Contains(rec.Body.String(), "旧回执") {
				t.Fatalf("未返回独立失败回执 %s", rec.Body)
			}
			adminWrite(t, r, adminRequest("/save", "x", ""), 409, "pending", false)
			if calls != 1 || store.save != 0 {
				t.Fatalf("异常操作执行 %d 次，确认 %d 次", calls, store.save)
			}
		})
	}
}
