package orderhttp

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func TestPendingFiltersSubmitOneStatus(t *testing.T) {
	const path = "/admin/orders/pending"
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender(adminTemplatesDir(t), true))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	var got *orderdto.PendingWorkbenchQuery
	r.GET(path, func(c *web.Ctx) (any, error) {
		q, err := binding.Query[orderdto.PendingWorkbenchQuery](c)
		if err != nil {
			return nil, err
		}
		got = q
		return &orderdto.PendingWorkbenchView{Projects: []projectcontract.ProjectResp{{ID: "p-1", Name: "一"}, {ID: "p-2", Name: "二"}}, SelectedProject: q.Project, Status: q.Status, Pagination: pagination.NewPage(0, 1, 20)}, nil
	}).Page("admin/order/order_pending.html")
	r.POST("/admin/orders/bulk-finish", func(*web.Ctx) (any, error) { return nil, nil }).Fragment()
	if err := r.Group("/admin/orders").BindViews(); err != nil {
		t.Fatal(err)
	}
	get := func(target string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("请求 %s 返回 %d，%s", target, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	body := get(path + "?project=p-1&status=paid")
	form := regexp.MustCompile(`(?s)<form [^>]*action="/admin/orders/pending"[^>]*>.*?</form>`).FindString(body)
	if strings.Count(form, `name="status"`) != 1 || strings.Count(form, `name="project"`) != 1 || !strings.Contains(form, `name="status" value="paid"`) || !strings.Contains(form, "<noscript>") || !strings.Contains(form, "data-auto-filter") {
		t.Fatalf("切换工程及无脚本筛选必须只提交一次状态与工程：%s", form)
	}
	get(path + "?project=p-2&status=paid")
	if got.Project != "p-2" || got.Status != "paid" {
		t.Fatalf("切换工程丢失筛选：%+v", got)
	}
	links := regexp.MustCompile(`href="(/admin/orders/pending\?[^"]*)"`).FindAllStringSubmatch(body, -1)
	want := map[string]bool{"": true, "pending": true, "paid": true, "shipping": true, "shipped": true}
	for _, link := range links {
		href := html.UnescapeString(link[1])
		u, err := url.Parse(href)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if !q.Has("status") {
			continue
		}
		status := q.Get("status")
		if len(q["status"]) != 1 || len(q["project"]) != 1 || q.Get("project") != "p-1" || !want[status] {
			t.Fatalf("快捷筛选参数错误：%s", href)
		}
		get(href)
		if got.Status != status || got.Project != "p-1" {
			t.Fatalf("绑定结果错误：%+v", got)
		}
		delete(want, status)
	}
	if len(want) > 0 {
		t.Fatalf("缺少快捷筛选：%v", want)
	}
}
