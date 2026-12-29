package commenthttp

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/internal/middleware/builtin"
	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

type stubCommentService struct {
	listReq   *commentdto.ListReq
	listResp  *commentdto.ListResp
	submitReq *commentdto.SubmitReq
	submitErr error
	adminErr  error
}

func (s *stubCommentService) ListApproved(_ context.Context, req *commentdto.ListReq) (*commentdto.ListResp, error) {
	s.listReq = req
	if s.listResp != nil {
		return s.listResp, nil
	}
	return &commentdto.ListResp{Items: []commentdto.Item{}}, nil
}

func (s *stubCommentService) Submit(_ context.Context, req *commentdto.SubmitReq) (*commentdto.SubmitResp, error) {
	s.submitReq = req
	if req.UserID == 0 {
		return nil, commentenums.Err(commentenums.ErrLoginRequired)
	}
	if s.submitErr != nil {
		return nil, s.submitErr
	}
	return &commentdto.SubmitResp{ID: 12, Status: commentenums.StatusPending}, nil
}

func (s *stubCommentService) AdminList(context.Context, *commentdto.AdminListReq) (*commentdto.AdminListResp, error) {
	return nil, s.adminErr
}
func (s *stubCommentService) Review(context.Context, *commentdto.ReviewReq) (*commentdto.ReviewResp, error) {
	return nil, nil
}
func (s *stubCommentService) EntityTypeLabels() []commentdto.EntityType {
	return nil
}
func (s *stubCommentService) IsRegisteredEntityType(string) bool { return true }

func TestPublicListAndSubmit(t *testing.T) {
	svc := &stubCommentService{
		listResp: &commentdto.ListResp{Total: 1, Items: []commentdto.Item{{ID: 1, Body: "写得很清晰"}}},
	}
	h := &Handle{ListApproved: svc.ListApproved, Submit: svc.Submit}

	r := web.New(nil)
	view.InstallOnRouter(r)
	api := r.Scene("comment").JSON()
	api.GET("/api/site/comments", h.PublicList)
	api.POST("/api/site/comments", func(c *web.Ctx) {
		if c.GetHeader("X-Test-Visitor") == "1" {
			c.SetRequest(c.Request().WithContext(actor.WithVisitorID(c.Request().Context(), 42)))
		}
		c.Next()
	}, h.PublicSubmit)

	req := httptest.NewRequest(http.MethodGet, "/api/site/comments?projectId=p1&entityType=article&entityId=a1&page=2&pageSize=5", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || svc.listReq == nil || svc.listReq.Page != 2 || svc.listReq.EntityID != "a1" {
		t.Fatalf("PublicList 响应或绑定异常: code=%d req=%+v body=%s", rec.Code, svc.listReq, rec.Body.String())
	}

	payload, _ := json.Marshal(commentdto.PublicSubmitReq{ProjectID: "p1", EntityType: "article", EntityID: "a1", Body: "赞！"})
	reqAnon := httptest.NewRequest(http.MethodPost, "/api/site/comments", bytes.NewReader(payload))
	reqAnon.Header.Set("Content-Type", "application/json")
	recAnon := httptest.NewRecorder()
	r.ServeHTTP(recAnon, reqAnon)
	if recAnon.Code == http.StatusOK {
		t.Fatalf("未登录访客应被拒绝提交: %d %s", recAnon.Code, recAnon.Body.String())
	}

	reqUser := httptest.NewRequest(http.MethodPost, "/api/site/comments", bytes.NewReader(payload))
	reqUser.Header.Set("Content-Type", "application/json")
	reqUser.Header.Set("X-Test-Visitor", "1")
	recUser := httptest.NewRecorder()
	r.ServeHTTP(recUser, reqUser)
	if recUser.Code != http.StatusOK || svc.submitReq == nil || svc.submitReq.UserID != 42 || svc.submitReq.Body != "赞！" {
		t.Fatalf("已登录访客提交失败: code=%d req=%+v body=%s", recUser.Code, svc.submitReq, recUser.Body.String())
	}
}

func TestCommentRouteFailureStatus(t *testing.T) {
	svc := new(stubCommentService)
	h := &Handle{ListApproved: svc.ListApproved, Submit: svc.Submit}
	r := web.New(nil)
	view.InstallOnRouter(r)
	api := r.Scene("comment").JSON()
	r.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	r.Scene("comment").GET("/admin/comments", (&Handle{AdminList: svc.AdminList, projects: stubProjects{list: []projectdto.ProjectResp{{ID: "p1"}}}}).CommentsPage)
	if err := r.Group("/admin/comments").BindViews(); err != nil {
		t.Fatal(err)
	}
	api.GET("/site/comments", func(c *web.Ctx) {
		c.Set(builtin.SiteIDKey, "s1")
		c.Set(builtin.SiteProjectIDKey, "p1")
		c.Next()
	}, h.PublicList)
	for _, tc := range []struct {
		path, key string
		want      int
	}{
		{"/admin/comments", commentenums.ErrRateLimited, http.StatusTooManyRequests},
		{"/admin/comments", commentenums.ErrUnavailable, http.StatusServiceUnavailable},
		{"/admin/comments", commentenums.ErrInvalidParam, http.StatusBadRequest},
		{"/site/comments?projectId=p2&entityType=article&entityId=a", "", http.StatusForbidden},
	} {
		svc.adminErr = commentenums.Err(tc.key)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.want || svc.listReq != nil {
			t.Fatalf("%s %s：返回 %d，期望 %d，越权查询=%v", tc.path, tc.key, rec.Code, tc.want, svc.listReq)
		}
	}
}
