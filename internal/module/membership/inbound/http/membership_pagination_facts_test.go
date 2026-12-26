package membershiphttp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type mbPagSvc struct {
	membershipcontract.MembershipService
	tiers           []*membershipdto.TierResp
	rows            []*membershipdto.AssignmentResp
	total           int64
	counts          int
	tierErr, rowErr error
}

func (s *mbPagSvc) ListTiers(context.Context, *membershipdto.ListTiersReq) ([]*membershipdto.TierResp, error) {
	return s.tiers, s.tierErr
}

func (s *mbPagSvc) ListAssignmentsPage(_ context.Context, req *membershipdto.ListAssignmentsReq) (*membershipdto.AssignmentPageResp, error) {
	s.counts++
	if s.rowErr != nil {
		return nil, s.rowErr
	}
	size := req.Size
	if size < 1 {
		size = 20
	}
	return &membershipdto.AssignmentPageResp{
		Pagination: pagination.NewPage(s.total, req.Page, size), Items: s.rows, Total: s.total, Page: pagination.ClampPage(req.Page, size, s.total), Size: size,
	}, nil
}

type mbPagProjects struct {
	projectcontract.ProjectService
	items []projectcontract.ProjectResp
	err   error
}

func (s mbPagProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return s.items, s.err
}

func mbPagRender(t *testing.T, svc *mbPagSvc, query string) string {
	t.Helper()
	handle := NewHandle(svc, mbPagProjects{items: []projectcontract.ProjectResp{
		{ID: "p-1", Name: "演示站"},
	}})
	engine := web.New(nil)

	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	// 生产装配在基础层挂请求取词作用域：模板的 t 依赖它（T9 后分页/徽标片段用执行期 t）。
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Scene(membershipErrScene).GET("/admin/membership/assignments", handle.MembershipAssignmentsPage)
	if err := engine.Group("/admin/membership/assignments").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/membership/assignments"+query, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("页面渲染失败，状态 %d，响应：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "</html>") {
		t.Fatalf("响应不是完整页面（缺 </html>），长度 %d", len(body))
	}
	return body
}

func mbPagNav(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, `<nav class="pagination"`)
	if i < 0 {
		t.Fatalf("页面里没有分页条（总计 45 / 每页 20 ⇒ 应有 3 页）")
	}
	j := strings.Index(body[i:], "</nav>")
	if j < 0 {
		t.Fatalf("分页条没有闭合")
	}
	return body[i : i+j+len("</nav>")]
}

func mbPagHrefs(nav string) []string {
	re := regexp.MustCompile(`href="([^"]*)"`)
	seen := map[string]bool{}
	var out []string
	for _, m := range re.FindAllStringSubmatch(nav, -1) {
		u := html.UnescapeString(m[1])
		if seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

func TestMembershipAssignmentsPaginationIsFactsDriven(t *testing.T) {
	cases := []struct {
		name  string
		query string
		base  string
	}{
		{
			name:  "无有效筛选",
			query: "?project=p-1&tierId=0&source=&userId=0&page=2&limit=20",
			base:  "/admin/membership/assignments" + "?" + url.Values{"project": {"p-1"}}.Encode(),
		},
		{
			name:  "带等级来源与访客筛选",
			query: "?project=p-1&tierId=7&source=manual&userId=1024&page=2&limit=20",
			base: "/admin/membership/assignments" + "?" + url.Values{
				"project": {"p-1"}, "tierId": {"7"}, "source": {"manual"}, "userId": {"1024"},
			}.Encode(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mbPagSvc{total: 45}
			body := mbPagRender(t, svc, tc.query)
			nav := mbPagNav(t, body)

			want := []string{tc.base + "&page=1&limit=20", tc.base + "&page=3&limit=20"}
			sort.Strings(want)
			if got := mbPagHrefs(nav); !reflect.DeepEqual(got, want) {
				t.Errorf("分页链接字节不符\n实际: %q\n期望: %q", got, want)
			}
			for _, want := range []string{
				`<div class="pagination-info">共 45 条，第 21-40 条</div>`,
				`<span class="pagination-btn is-active">2</span>`,
				`<a class="pagination-btn" href="` + html.EscapeString(tc.base+"&page=1&limit=20") + `">上一页</a>`,
				`<a class="pagination-btn" href="` + html.EscapeString(tc.base+"&page=3&limit=20") + `">下一页</a>`,
			} {
				if !strings.Contains(nav, want) {
					t.Errorf("分页条缺少整元素 %s\n实际: %s", want, nav)
				}
			}
			for _, dead := range []string{"PaginationInfo", "PaginationLinks"} {
				if strings.Contains(body, dead) {
					t.Errorf("页面里不应再出现旧键 %q", dead)
				}
			}
		})
	}
}

func TestMembershipAssignmentsSinglePageRendersNoPagination(t *testing.T) {
	svc := &mbPagSvc{total: 5}
	body := mbPagRender(t, svc, "?project=p-1&page=1&limit=20")
	if strings.Contains(body, `<nav class="pagination"`) {
		t.Errorf("总计 5 / 每页 20 时不该渲染分页条")
	}
}

func TestMembershipAssignmentsNoProjectsHasNoPagination(t *testing.T) {
	svc := &mbPagSvc{total: 45}
	handle := NewHandle(svc, mbPagProjects{})
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	// 生产在基础层挂请求取词作用域：模板的 t 来自执行期 VarMap（T7 后统一为 t）。
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Scene(membershipErrScene).GET("/admin/membership/assignments", handle.MembershipAssignmentsPage)
	if err := engine.Group("/admin/membership/assignments").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/membership/assignments", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("没有工程应正常渲染完整页面（200），实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "</html>") {
		t.Fatalf("没有工程时页面必须渲染完整（缺 </html>）")
	}
	if strings.Contains(body, `<nav class="pagination"`) {
		t.Errorf("没有工程时不该渲染分页条")
	}
	if svc.counts != 0 {
		t.Errorf("没有工程时不应调用归属计数，实际 %d 次", svc.counts)
	}
}

func TestMembershipReadFailuresReturnErrorPage(t *testing.T) {
	raw := errors.New("private membership query")
	for _, tc := range []struct {
		name, path                               string
		projectErr, tierErr, rowErr, customerErr error
		wantCalls                                int
	}{
		{"等级工程", "/admin/membership", raw, nil, nil, nil, 0},
		{"等级列表", "/admin/membership", nil, raw, nil, nil, 0},
		{"归属工程", "/admin/membership/assignments", raw, nil, nil, nil, 0},
		{"归属等级", "/admin/membership/assignments", nil, raw, nil, nil, 0},
		{"归属列表", "/admin/membership/assignments", nil, nil, raw, nil, 1},
		{"归属客户", "/admin/membership/assignments", nil, nil, nil, raw, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mbPagSvc{tierErr: tc.tierErr, rowErr: tc.rowErr, rows: []*membershipdto.AssignmentResp{{UserID: 2}}}
			h := NewHandle(svc, mbPagProjects{items: []projectcontract.ProjectResp{{ID: "p1"}}, err: tc.projectErr})
			h.WithCustomers(func(context.Context, []uint64) (map[uint64]CustomerLabel, error) { return nil, tc.customerErr })
			r := web.New(nil)
			r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
			pageview.InstallOnRouter(r)
			r.Scene(membershipErrScene).GET("/admin/membership", h.MembershipPage)
			r.Scene(membershipErrScene).GET("/admin/membership/assignments", h.MembershipAssignmentsPage)
			if err := r.Group("/admin/membership").BindViews(); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			body := rec.Body.String()
			if rec.Code != 500 || !strings.Contains(body, "data-ui-error") || strings.Contains(body, raw.Error()) || strings.Contains(body, "<table") || svc.counts != tc.wantCalls {
				t.Fatalf("失败出口或取数顺序错误 HTTP %d 查询 %d 次", rec.Code, svc.counts)
			}
		})
	}
}

type tierDrawerService struct {
	membershipcontract.MembershipService
	calls int
}

func (s *tierDrawerService) GetTier(_ context.Context, req *membershipdto.GetTierReq) (*membershipdto.TierResp, error) {
	s.calls++
	if req.ProjectID != "p-1" || req.TierID != 7 {
		return nil, errors.New("工程或等级参数错误")
	}
	return &membershipdto.TierResp{ID: 7, Name: "白银会员"}, nil
}

func TestMembershipTierEditDrawerQueriesOneTier(t *testing.T) {
	svc := &tierDrawerService{}
	handle := NewHandle(svc, mbPagProjects{items: []projectcontract.ProjectResp{{ID: "p-1", Name: "演示站"}}})
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	const path = "/admin/membership/tiers/edit"
	engine.Scene(membershipErrScene).GET(path, handle.MembershipTierEditDrawer).Fragment()
	if err := engine.Group(path).BindViews(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query  string
		status int
	}{{"", 400}, {"&edit=0", 400}, {"&edit=abc", 400}, {"&edit=-2", 400}, {"&edit=7", 200}} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?project=p-1"+tc.query, nil))
		if rec.Code != tc.status || tc.status == 200 && !strings.Contains(rec.Body.String(), "白银会员") {
			t.Errorf("编辑 %q 状态 %d，期望 %d", tc.query, rec.Code, tc.status)
		}
	}
	if svc.calls != 1 {
		t.Fatalf("等级详情查询次数 %d，期望 1", svc.calls)
	}
}
