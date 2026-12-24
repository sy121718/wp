package commentfeature

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	commentcontract "go_wp/internal/module/comment/contract"
	commentdto "go_wp/internal/module/comment/dto"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/jsonx"

	"go_wp/pkg/view"
	jet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type boundaryProjects struct{}

func (boundaryProjects) List(context.Context) ([]projectdto.ProjectResp, error) {
	return []projectdto.ProjectResp{{ID: testProjectID, Name: "评论测试"}}, nil
}
func TestCommentAdminListOverflowProjection(t *testing.T) {
	svc, _ := setupCommentService(t)
	for i := 1; i <= 21; i++ {
		submitAndApprove(t, svc, "article", "one", fmt.Sprintf("CommentBoundary-%02d", i), uint64(300+i))
	}
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	r.Use(func(c *web.Ctx) { jet.AttachScope(c); c.Next() })
	view.SetAdminPort(view.AdminPort{CanAccess: func(*web.Ctx, string, string) bool { return false }})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	h := commenthttp.NewHandle(svc, boundaryProjects{}, nil)
	r.Group("/admin").Scene("comment").GET("/comments", h.CommentsPage).Page(commenthttp.CommentsPageTemplate)
	if err := r.Group("/admin/comments").BindViews(); err != nil {
		t.Fatal(err)
	}
	var lastID int64
	for _, page := range []int{2, 3} {
		res, err := svc.AdminList(context.Background(), &commentdto.AdminListReq{ProjectID: testProjectID, Page: page, PageSize: 20})
		if err != nil || res.Total != 21 {
			t.Fatalf("数据异常 %v %v", res, err)
		}
		d := res.Paging()
		if res.Page != 2 || res.PageSize != 20 || len(res.Items) != 1 || d.Page != 2 || d.Pages != 2 || d.Start != 21 || d.End != 21 {
			t.Fatalf("请求页 %d，返回 %#v，范围 %#v", page, res, d)
		}
		if lastID != 0 && res.Items[0].ID != lastID {
			t.Fatal("越界页与末页数据不一致")
		}
		lastID = res.Items[0].ID
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", fmt.Sprintf("/admin/comments?project=%s&page=%d", testProjectID, page), nil))
		body := rec.Body.String()
		if rec.Code != 200 || strings.Count(body, "CommentBoundary-") != 1 || !strings.Contains(body, res.Items[0].Body) || strings.Contains(body, "没有符合条件的评论") || !strings.Contains(body, `pagination-btn is-active">2`) || !strings.Contains(body, "共 21 条，第 21-21 条") {
			t.Errorf("请求页 %d，HTML 与实际末页不一致，状态码 %d", page, rec.Code)
		}
	}
}

type countedComments struct {
	commentcontract.CommentService
	calls int
}

func (s *countedComments) AdminList(ctx context.Context, req *commentdto.AdminListReq) (*commentdto.AdminListResp, error) {
	s.calls++
	if s.calls > 1 {
		return nil, fmt.Errorf("整页之后仍在查询第 %d 页", req.Page)
	}
	return s.CommentService.AdminList(ctx, req)
}

func TestCommentAdminExportExactFullPage(t *testing.T) {
	svc, _ := setupCommentService(t)
	expected := map[int64]string{}
	for i := 1; i <= 50; i++ {
		body := fmt.Sprintf("Export-%02d", i)
		id := submitAndApprove(t, svc, "article", "one", body, uint64(500+i))
		expected[id] = body
	}
	counter := &countedComments{CommentService: svc}
	h := commenthttp.NewHandle(counter, boundaryProjects{}, nil)
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.GET("/admin/comments/export", h.CommentsExport)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/comments/export?project="+testProjectID+"&format=json&fields=id,body", nil))
	var rows []struct {
		ID   int64  `json:"id"`
		Body string `json:"body"`
	}
	if err := jsonx.Unmarshal(rec.Body.Bytes(), &rows); err != nil || rec.Code != 200 || counter.calls != 1 || len(rows) != 50 {
		t.Fatalf("导出异常 status=%d calls=%d len=%d err=%v", rec.Code, counter.calls, len(rows), err)
	}
	for _, r := range rows {
		if body, ok := expected[r.ID]; !ok || body != r.Body {
			t.Fatalf("重复或错误的评论 %+v", r)
		}
		delete(expected, r.ID)
	}
}
