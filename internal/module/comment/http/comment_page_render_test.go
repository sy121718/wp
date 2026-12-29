package commenthttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	commentdto "go_wp/internal/module/comment/dto"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type stubCommentSvc struct {
	labelReads int
	res        *commentdto.AdminListResp
	err        error
	types      []commentdto.EntityType
}

func (s *stubCommentSvc) ListApproved(context.Context, *commentdto.ListReq) (*commentdto.ListResp, error) {
	return nil, nil
}

func (s *stubCommentSvc) Submit(context.Context, *commentdto.SubmitReq) (*commentdto.SubmitResp, error) {
	return nil, nil
}

func (s *stubCommentSvc) AdminList(context.Context, *commentdto.AdminListReq) (*commentdto.AdminListResp, error) {
	return s.res, s.err
}

func (s *stubCommentSvc) Review(context.Context, *commentdto.ReviewReq) (*commentdto.ReviewResp, error) {
	return nil, nil
}

func (s *stubCommentSvc) EntityTypeLabels() []commentdto.EntityType {
	s.labelReads++
	return append([]commentdto.EntityType(nil), s.types...)
}

func (s *stubCommentSvc) IsRegisteredEntityType(string) bool { return true }

func (s *stubCommentSvc) FacingText(string, error) string { return "" }

type stubProjects struct {
	list []projectdto.ProjectResp
	err  error
}

func (s stubProjects) List(context.Context) ([]projectdto.ProjectResp, error) {
	return s.list, s.err
}

func renderCommentsPage(t *testing.T, svc *stubCommentSvc, projects stubProjects, query string, withReviewPerm bool) string {
	t.Helper()
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)

	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	// 生产装配在基础层挂请求取词作用域：模板的 t / tf 依赖它。
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return withReviewPerm && method == http.MethodPost && strings.HasPrefix(path, "/api/comment/")
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	h := pageHandle(svc, projects)
	engine.Group("/admin").Scene("comment").GET("/comments", h.CommentsPage)
	if err := engine.Group("/admin/comments").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/comments"+query, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("页面渲染失败，状态 %d，响应：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	if !strings.Contains(body, "</html>") {
		t.Fatalf("响应不是完整页面（缺 </html>），长度 %d", len(body))
	}
	return body
}

func thCount(body string) int {
	return strings.Count(body, "<th") - strings.Count(body, "<thead")
}

func pageFixture() *stubCommentSvc {
	return &stubCommentSvc{
		types: []commentdto.EntityType{
			{Type: "article", Key: "artsHeading", Fallback: "文章"},
			{Type: "product", Key: "trTypeProd", Fallback: "商品"},
		},
		res: &commentdto.AdminListResp{
			Total: 1, Page: 1, PageSize: 20,
			Items: []commentdto.AdminItem{{
				ID: 12, Body: "这条评论在等审核", EntityType: "article", EntityID: "post-1",
				UserID: 1024, Status: "pending", CanApprove: true, CanReject: true, CanMarkSpam: true,
				CreateTime: utils.NewJSONTime(time.Now()),
			}},
		},
	}
}

func TestCommentSelectionsFollowQuery(t *testing.T) {
	body := renderCommentsPage(t, pageFixture(), stubProjects{list: []projectdto.ProjectResp{{ID: "p-1", Name: "演示站"}}}, "?status=pending&status=approved&entityType=article", true)
	for _, value := range []string{`name="status" value="pending" checked`, `name="status" value="approved" checked`, `name="entityType" value="article" checked`} {
		if !strings.Contains(body, value) {
			t.Errorf("未选中 %s", value)
		}
	}
	for _, value := range []string{`name="status" value="spam" checked`, `name="entityType" value="product" checked`} {
		if strings.Contains(body, value) {
			t.Errorf("错误选中 %s", value)
		}
	}
}

func TestCommentsPageRendersRows(t *testing.T) {
	svc := pageFixture()
	body := renderCommentsPage(t, svc, stubProjects{list: []projectdto.ProjectResp{{ID: "p-1", Name: "演示站"}}}, "", true)
	if svc.labelReads != 1 {
		t.Fatalf("实体注册表读取 %d 次", svc.labelReads)
	}
	if strings.Contains(body, "/admin/comments/review") {
		t.Fatal("页面仍含旧表单写入口")
	}

	for _, want := range []string{
		"评论审核",
		"这条评论在等审核",
		"文章",
		"post-1",
		"#1024",
		"待审核",

		"内容", "评论对象", "评论人", "提交时间", "操作",

		`method="post" action="/api/comment/review"`,
		`data-list-bulk`,

		`data-write-result`,
		`name="status" value="approved"`,
		`name="status" value="rejected"`,
		`data-write-status role="status"`, `name="projectId" value="p-1"`,
		`name="ids" value="12"`,
		`meta name="csrf-token"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("页面缺少 %q", want)
		}
	}
}

func TestCommentsPageKeepsTableHeadWhenEmpty(t *testing.T) {
	svc := pageFixture()
	svc.res = &commentdto.AdminListResp{Total: 0, Page: 1, PageSize: 20, Items: []commentdto.AdminItem{}}
	body := renderCommentsPage(t, svc, stubProjects{list: []projectdto.ProjectResp{{ID: "p-1", Name: "演示站"}}}, "", true)

	if !strings.Contains(body, "<thead>") {
		t.Fatalf("空态时表头必须常驻（用户要能看出有哪些列）：%s", body)
	}
	if !strings.Contains(body, `colspan="7"`) {
		t.Fatalf("空态行的 colspan 应精确等于列数（7）：%s", body)
	}
	if !strings.Contains(body, "没有符合条件的评论") {
		t.Fatalf("空态应给出说明文案：%s", body)
	}

	if got := thCount(body); got != 7 {
		t.Fatalf("表头列数应为 7，实际 %d", got)
	}
}

func TestCommentsPageKeepsTableHeadWithoutReviewPerm(t *testing.T) {
	svc := pageFixture()
	svc.res = &commentdto.AdminListResp{Total: 0, Page: 1, PageSize: 20, Items: []commentdto.AdminItem{}}
	body := renderCommentsPage(t, svc, stubProjects{list: []projectdto.ProjectResp{{ID: "p-1", Name: "演示站"}}}, "", false)

	if !strings.Contains(body, "<thead>") {
		t.Fatalf("无审核权限时表头同样常驻：%s", body)
	}
	if strings.Contains(body, `class="col-actions"`) || strings.Contains(body, `class="col-check"`) {
		t.Fatalf("无审核权限时不应渲染操作列与多选列：%s", body)
	}
	if !strings.Contains(body, `colspan="5"`) {
		t.Fatalf("无审核权限时 colspan 应为 5（与表头列数一致）：%s", body)
	}
	if got := thCount(body); got != 5 {
		t.Fatalf("无审核权限时表头列数应为 5，实际 %d", got)
	}
}

func TestCommentsPageRendersWithoutProjects(t *testing.T) {
	body := renderCommentsPage(t, pageFixture(), stubProjects{}, "", true)
	if !strings.Contains(body, "还没有站点工程") {
		t.Fatalf("无工程时应给明确空态：%s", body)
	}
	if !strings.Contains(body, "</html>") {
		t.Fatal("空态也要渲染完整页面")
	}
}

func TestCommentsPageRejectsLoadFailure(t *testing.T) {
	err := errors.New(`pq: relation "comments" does not exist`)
	projects := stubProjects{list: []projectdto.ProjectResp{{ID: "p-1", Name: "演示站"}}}
	for name, h := range map[string]*Handle{
		"projects": pageHandle(pageFixture(), stubProjects{err: err}),
		"list":     pageHandle(&stubCommentSvc{err: err}, projects),
	} {
		t.Run(name, func(t *testing.T) {
			engine := web.New(nil)
			pageview.InstallOnRouter(engine)
			engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
			engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
			engine.Group("/admin").Scene("comment").GET("/comments", h.CommentsPage)
			if err := engine.Group("/admin/comments").BindViews(); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			path := "/admin/comments"
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			body := rec.Body.String()
			if rec.Code != 500 || strings.Contains(body, "relation") || strings.Contains(body, "这条评论在等审核") || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") || !strings.Contains(body, "</html>") {
				t.Fatalf("错误响应状态 %d，正文 %s", rec.Code, body)
			}
		})
	}
}

func TestCommentsExportRejectsInvalidSelection(t *testing.T) {
	projects := stubProjects{list: []projectdto.ProjectResp{{ID: "p-1"}}}
	h := pageHandle(pageFixture(), projects)
	r := web.New(nil)
	r.GET("/admin/comments/export", h.CommentsExport)
	for _, ids := range []string{"", "bad", "0", "-1", "12,bad", "12&ids=bad", "12,"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/comments/export?format=json&ids="+ids, nil))
		if rec.Code != 400 || rec.Header().Get("Content-Disposition") != "" {
			t.Fatalf("无效 ids=%q，状态 %d", ids, rec.Code)
		}
	}
}

func buttonsOf(perms map[string]bool) map[string]bool {
	out := make(map[string]bool, len(perms))
	for code := range perms {
		out[strings.ReplaceAll(code, ":", ".")] = true
	}
	return out
}

func TestCommentReviewRowTargetsAndBulkPermissions(t *testing.T) {
	projects := stubProjects{list: []projectdto.ProjectResp{{ID: "p-1", Name: "演示站"}}}
	for _, status := range []string{"pending", "approved", "rejected", "spam"} {
		fixture := pageFixture()
		item := &fixture.res.Items[0]
		item.Status = status
		item.CanApprove = status != "approved"
		item.CanReject = status != "rejected"
		item.CanMarkSpam = status != "spam"
		body := renderCommentsPage(t, fixture, projects, "", true)
		for _, target := range []string{"approved", "rejected", "spam"} {
			if got := strings.Contains(body, `name="rows" value="12:`+target+`"`); got != (target != status) {
				t.Errorf("当前 %s，单项审核目标 %s 显示错误", status, target)
			}
			if !strings.Contains(body, `name="status" value="`+target+`"`) {
				t.Errorf("批量缺少 %s", target)
			}
		}
		readonly := renderCommentsPage(t, fixture, projects, "", false)
		if strings.Contains(readonly, `name="rows"`) || strings.Contains(readonly, `action="/api/comment/review"`) {
			t.Errorf("只读时仍显示审核入口 %s", status)
		}
	}
}

func TestCommentReviewFactsRendered(t *testing.T) {
	fixture := pageFixture()
	item := &fixture.res.Items[0]
	rating, reviewer := 4, uint64(9123)
	item.Rating = &rating
	item.ReviewerID = &reviewer
	item.ReviewedAt = &item.CreateTime
	for _, write := range []bool{true, false} {
		body := renderCommentsPage(t, fixture, stubProjects{list: []projectdto.ProjectResp{{ID: "p-1", Name: "演示站"}}}, "", write)
		for _, fact := range []string{"4★", " · #9123"} {
			if strings.Count(body, fact) != 1 {
				t.Errorf("审核权限 %t 应展示一次 %s", write, fact)
			}
		}
	}
}

func pageHandle(s *stubCommentSvc, p stubProjects) *Handle {
	return &Handle{AdminList: s.AdminList, entityTypeLabels: s.EntityTypeLabels, projects: p}
}
