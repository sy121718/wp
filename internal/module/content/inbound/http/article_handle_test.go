package contenthttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type articleUpdateContentStub struct {
	contentcontract.ContentService
	item      *contentdto.ContentResp
	updateErr error
	getErr    error
	getCalls  int
	updateReq *contentdto.UpdateReq
}

func (s *articleUpdateContentStub) Get(_ context.Context, _ *contentdto.GetReq) (*contentdto.ContentResp, error) {
	s.getCalls++
	return s.item, s.getErr
}

func (s *articleUpdateContentStub) Update(_ context.Context, req *contentdto.UpdateReq) (*contentdto.ContentResp, error) {
	s.updateReq = req
	return s.item, s.updateErr
}

func articleUpdateTestEngine(s *articleUpdateContentStub) *web.Router {
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	e.Group("").SuccessFragment().POST("/admin/articles/update", (&Handle{svc: s}).ArticleUpdate).OnSuccess(contentenums.OkSaved, "已保存。")
	return e
}

func articleUpdatePost(e *web.Router, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/update", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// 文章更新是普通表单写：失败交共享失败出口（HTML 错误区），不再是 JSON。
func TestArticleUpdateFailureReturnsHTMLFragment(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		contentenums.ErrMissingTitle: {"zh-CN": "请先填写文章标题。"},
		contentenums.ErrInvalidField: {"zh-CN": "内容字段不在白名单"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	old := &contentdto.ContentResp{ID: "a1", Slug: "original-slug", Revision: 7, UpdatedAt: "2026-09-19 12:30:45", Data: map[string]any{
		"title": "数据库旧标题", "body": "<p>数据库旧正文</p>",
	}}
	cases := []struct {
		name    string
		err     error
		form    url.Values
		status  int
		message string
	}{
		{name: "标题缺失", form: url.Values{"id": {"a1"}, "title": {""}, "body": {"<p>新正文</p>"}}, status: http.StatusBadRequest, message: "请先填写文章标题。"},
		{name: "业务拒绝", err: contentenums.Err(contentenums.ErrInvalidField), form: url.Values{"id": {"a1"}, "title": {"新标题"}, "body": {"<p>新正文</p>"}}, status: http.StatusBadRequest, message: "内容字段不在白名单"},
		{name: "内部错误归口", err: errors.New("relation secret_table does not exist"), form: url.Values{"id": {"a1"}, "title": {"新标题"}, "body": {"<p>新正文</p>"}}, status: http.StatusInternalServerError, message: "系统内部错误"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &articleUpdateContentStub{item: old, updateErr: tc.err}
			rec := articleUpdatePost(articleUpdateTestEngine(s), tc.form)
			if rec.Code != tc.status {
				t.Fatalf("状态码应为 %d，实际 %d：%s", tc.status, rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
				t.Errorf("写动作失败应回 HTML 片段，得到 %q", ct)
			}
			if !strings.Contains(rec.Body.String(), `data-ui-error`) {
				t.Errorf("失败应是单根错误区：%s", rec.Body.String())
			}
			if loc := rec.Header().Get("Location"); loc != "" {
				t.Errorf("失败不该发 302，得到 Location=%q", loc)
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.message) {
				t.Errorf("响应应含归口文案 %q：%s", tc.message, body)
			}

			for _, banned := range []string{"</html>", `action="/admin/articles/update"`} {
				if strings.Contains(body, banned) {
					t.Errorf("失败响应不该含页壳片段 %q：%s", banned, body)
				}
			}

			for _, leaked := range []string{"secret_table", "admin.article.err."} {
				if strings.Contains(body, leaked) {
					t.Errorf("响应不应出现 %q：%s", leaked, body)
				}
			}
		})
	}
}

func TestArticleUpdateMissingIDReturnsHTMLFragment(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		contentenums.ErrMissingID: {"zh-CN": "缺少文章标识，请回到列表页重试。"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	s := &articleUpdateContentStub{}
	form := url.Values{"id": {""}, "title": {"标题"}, "body": {"<p>正文</p>"}}
	rec := articleUpdatePost(articleUpdateTestEngine(s), form)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺 id 应回 400，实际 %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "缺少文章标识") {
		t.Errorf("响应应含受控文案：%s", body)
	}
	if strings.Contains(body, "</html>") {
		t.Error("失败不该重渲页面")
	}
}

func TestArticleUpdateSuccessReturnsHTMLFragment(t *testing.T) {
	s := &articleUpdateContentStub{item: &contentdto.ContentResp{ID: "a1"}}
	rec := articleUpdatePost(articleUpdateTestEngine(s), url.Values{"id": {"a1"}, "title": {"更新"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("成功应回 200，实际 status=%d location=%q", rec.Code, rec.Header().Get("Location"))
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("成功不该发 302（导航归前端 data-write-nav），得到 Location=%q", loc)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("成功应回 HTML 片段，得到 %q", ct)
	}
	body := rec.Body.String()

	for _, want := range []string{"已保存", `role="status"`} {
		if !strings.Contains(body, want) {
			t.Errorf("成功响应缺少 %q：%s", want, body)
		}
	}

	if strings.Contains(body, "data-jump-state") {
		t.Errorf("成功响应不该再渲染提示页：%s", body)
	}
	if s.getCalls != 0 {
		t.Errorf("成功路径不应为回填读取数据库: %d", s.getCalls)
	}
}
