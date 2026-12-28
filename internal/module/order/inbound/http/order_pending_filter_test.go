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
		doc, err := html.ParseWithOptions(strings.NewReader(get(target)), html.ParseOptionEnableScripting(false))
		if err != nil {
			t.Fatal(err)
		}
		if got.Project != project || got.Status != current {
			t.Fatalf("绑定结果错误：%+v", got)
		}
		var form *html.Node
		for n := range doc.Descendants() {
			if n.Data == "form" && attr(n, "action") == path {
				if form != nil {
					t.Fatal("待处理筛选表单重复")
				}
				form = n
			}
		}
		if form == nil || !has(form, "data-auto-filter") || attr(form, "method") != "get" {
			t.Fatal("缺少工程和状态共用的 GET 筛选表单")
		}
		var projects, options, checked int
		var group, submit, reset bool
		values := url.Values{}
		for n := range form.Descendants() {
			switch {
			case n.Data == "button" && attr(n, "type") == "submit" && n.Parent.Data == "noscript":
				submit = true
			case has(n, "data-filter-reset"):
				u, err := url.Parse(attr(n, "href"))
				if err != nil || u.Path != path || u.Host != "" || u.Scheme != "" || u.RawQuery != (url.Values{"project": {project}}).Encode() || has(n, "hidden") != (current == "") {
					t.Fatalf("重置未保留工程或清空状态：%v", n.Attr)
				}
				reset = true
			case attr(n, "role") == "radiogroup" && attr(n, "aria-label") == "状态":
				group = true
			case attr(n, "name") == "project":
				projects++
				if n.Data != "select" || has(n, "multiple") || has(n, "disabled") {
					t.Fatal("工程控件异常")
				}
				for opt := range n.Descendants() {
					if opt.Data == "option" && has(opt, "selected") {
						values.Add("project", attr(opt, "value"))
					}
				}
			case attr(n, "name") == "status":
				if options >= len(statuses) || n.Data != "input" || attr(n, "type") != "radio" || has(n, "disabled") || attr(n, "value") != statuses[options] || n.Parent.Data != "label" || n.NextSibling == nil || n.NextSibling.FirstChild == nil || strings.TrimSpace(n.NextSibling.FirstChild.Data) != labels[options] {
					t.Fatalf("第 %d 个单选项或标签异常 %v", options+1, n.Attr)
				}
				if has(n, "checked") {
					checked++
					values.Add("status", attr(n, "value"))
				}
				if options > 0 && statuses[options-1] == current {
					target = path + "?" + (url.Values{"project": {project}, "status": {attr(n, "value")}}).Encode()
				}
				options++
			}
		}
		if !submit || !reset || !group || projects != 1 || options != len(statuses) || checked != 1 || len(values["project"]) != 1 || values.Get("project") != project || values.Get("status") != current {
			t.Fatalf("表单未按工程和状态各提交一次：%v，提交 %t，重置 %t，分组 %t", values, submit, reset, group)
		}
		values.Set("project", "p-2")
		get(path + "?" + values.Encode())
		if got.Project != "p-2" || got.Status != current {
			t.Fatalf("切换工程丢失筛选：%+v", got)
		}
	}
}
