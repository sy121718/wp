package orderhttp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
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
	"golang.org/x/net/html"
)

func TestPendingFiltersSubmitOneStatus(t *testing.T) {
	const project = "站点 & A+B"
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
		return &orderdto.PendingWorkbenchView{Projects: []projectcontract.ProjectResp{{ID: project, Name: "一"}, {ID: "p-2", Name: "二"}}, SelectedProject: q.Project, Status: q.Status, Pagination: pagination.NewPage(0, 1, 20)}, nil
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
	attr := func(n *html.Node, name string) string {
		for _, a := range n.Attr {
			if a.Key == name {
				return a.Val
			}
		}
		return ""
	}
	has := func(n *html.Node, name string) bool {
		return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == name })
	}
	statuses := []string{"", "pending", "paid", "shipping", "shipped"}
	labels := []string{"全部待处理", "待付款", "未发货 / 待分包", "发货中", "已发待完结"}
	target := path + "?project=" + url.QueryEscape(project)
	for _, current := range statuses {
		doc, err := html.Parse(strings.NewReader(get(target)))
		if err != nil {
			t.Fatal(err)
		}
		if got.Project != project || got.Status != current {
			t.Fatalf("绑定结果错误：%+v", got)
		}
		var group, form *html.Node
		for n := range doc.Descendants() {
			if n.Data == "form" && attr(n, "action") == path {
				form = n
			}
			if attr(n, "role") == "group" && attr(n, "aria-label") == "状态" {
				group = n
			}
		}
		if group == nil || form == nil || !has(form, "data-auto-filter") {
			t.Fatal("缺少状态链接组或工程自动筛选表单")
		}
		var projects, selected, hidden int
		noscript := false
		for n := range form.Descendants() {
			switch {
			case n.Data == "noscript":
				noscript = true
			case attr(n, "name") == "project":
				projects++
			case attr(n, "name") == "status":
				hidden++
				if attr(n, "type") != "hidden" || attr(n, "value") != current {
					t.Fatalf("工程切换未保留状态 %q", current)
				}
			case n.Data == "option" && has(n, "selected"):
				selected++
				if attr(n, "value") != project {
					t.Fatalf("工程选中错误 %v", n.Attr)
				}
			}
		}
		if projects != 1 || selected != 1 || hidden != 1 || !noscript {
			t.Fatal("工程和状态必须各提交一次，并保留无脚本操作按钮")
		}
		i := 0
		for n := range group.ChildNodes() {
			if n.Type != html.ElementNode {
				continue
			}
			if i >= len(statuses) || n.Data != "a" || n.FirstChild == nil || strings.TrimSpace(n.FirstChild.Data) != labels[i] {
				t.Fatalf("第 %d 项链接或正文异常", i+1)
			}
			u, err := url.Parse(attr(n, "href"))
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if u.Path != path || u.IsAbs() || u.Host != "" || len(q) != 2 || len(q["status"]) != 1 || len(q["project"]) != 1 || q.Get("project") != project || q.Get("status") != statuses[i] {
				t.Fatalf("快捷筛选参数错误：%s", u)
			}
			active := current == statuses[i]
			aria := "false"
			if active {
				aria = "page"
			}
			classes := strings.Fields(attr(n, "class"))
			if !slices.Contains(classes, "btn") || !slices.Contains(classes, "btn-sm") || slices.Contains(classes, "btn-primary") != active || attr(n, "aria-current") != aria {
				t.Fatalf("筛选 %q 时选项 %q 样式或读屏状态错误：%v", current, statuses[i], n.Attr)
			}
			if i > 0 && statuses[i-1] == current {
				target = u.String()
			}
			i++
		}
		if i != len(statuses) {
			t.Fatalf("只找到 %d 个筛选链接", i)
		}
	}

	get(path + "?project=p-2&status=paid")
	if got.Project != "p-2" || got.Status != "paid" {
		t.Fatalf("切换工程丢失筛选：%+v", got)
	}
}
