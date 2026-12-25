package feature

import (
	"context"

	mailhttp "go_wp/internal/module/mail/inbound/http"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"golang.org/x/net/html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

var marketingPagePerms = map[string]bool{
	"mail:contact_import":    true,
	"mail:contact_status":    true,
	"mail:campaign_save":     true,
	"mail:campaign_delete":   true,
	"mail:template_save":     true,
	"mail:template_delete":   true,
	"mail:automation_delete": true,
}

func newMarketingPageRouter(t *testing.T) (*web.Router, *mailFixture) {
	t.Helper()
	return newMarketingPageRouterWithAccess(t,
		func(*web.Ctx, string, string) bool { return true },
		func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method == http.MethodGet && path == "/admin/mail/campaign/plan-form" {
				return &pageview.Resource{URL: path, Title: "启动活动"}
			}
			return nil
		},
	)
}

func newMarketingPageRouterWithAccess(
	t *testing.T,
	canAccess func(*web.Ctx, string, string) bool,
	resource func(*web.Ctx, string, string) *pageview.Resource,
) (*web.Router, *mailFixture) {
	t.Helper()
	f := newMailFeatureFixture(t)
	if f == nil {
		return nil, nil
	}
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: canAccess, Resource: resource})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	handle := mailhttp.NewHandle(f.svc, nil, nil)
	router.GET("/admin/mail/contacts", handle.MailContactsPage)
	router.GET("/admin/mail/campaigns", handle.MailCampaignsPage)
	router.GET("/admin/mail/campaign/plan-form", handle.MailCampaignPlanDrawer).Fragment().Name("admin.mail.campaignPlanForm")
	if err := router.Group("/admin/mail").BindViews(); err != nil {
		t.Fatal(err)
	}
	router.GET("/admin/mail/marketing", handle.MailMarketingRedirect)
	return router, f
}

func TestMailContactsPageRenders(t *testing.T) {
	router, f := newMarketingPageRouter(t)
	if router == nil {
		return
	}
	ctx := context.Background()

	if err := f.seedContact(ctx, "sub@example.com", "订阅者", "subscribed", "vip"); err != nil {
		t.Fatal(err)
	}
	if err := f.seedContact(ctx, "pend@example.com", "待确认者", "pending", ""); err != nil {
		t.Fatal(err)
	}

	if err := f.seedCampaign(ctx, "九月活动"); err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/mail/contacts", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("页面状态码 %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"联系人", "sub@example.com", "pend@example.com",
		`<span class="badge badge-success">已订阅</span>`,
		`<span class="badge badge-mute">待确认</span>`,
		`href="/admin/mail/contacts/import`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q；前 600 字：\n%s", want, firstN(body, 600))
		}
	}

	if strings.Contains(body, "九月活动") {
		t.Fatal("联系人页出现了群发活动名 —— 两块职能没搬干净")
	}
}

func TestMailCampaignsPageRenders(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name      string
		canAccess func(*web.Ctx, string, string) bool
		resource  func(*web.Ctx, string, string) *pageview.Resource
		wantPlan  bool
	}{
		{
			name:      "允许启动且有抽屉资源",
			canAccess: func(*web.Ctx, string, string) bool { return true },
			resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
				if method == http.MethodGet && path == "/admin/mail/campaign/plan-form" {
					return &pageview.Resource{URL: path, Title: "启动活动"}
				}
				return nil
			},
			wantPlan: true,
		},
		{
			name: "无POST启动权限不显示抽屉入口",
			canAccess: func(_ *web.Ctx, path, method string) bool {
				return !(method == http.MethodPost && path == "/api/mail/campaign/start")
			},
			resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
				if method == http.MethodGet && path == "/admin/mail/campaign/plan-form" {
					return &pageview.Resource{URL: path, Title: "启动活动"}
				}
				return nil
			},
			wantPlan: false,
		},
		{
			name:      "无GET抽屉资源不显示抽屉入口",
			canAccess: func(*web.Ctx, string, string) bool { return true },
			resource:  func(*web.Ctx, string, string) *pageview.Resource { return nil },
			wantPlan:  false,
		},
		{
			name: "无GET抽屉权限不显示抽屉入口",
			canAccess: func(_ *web.Ctx, path, method string) bool {
				return !(method == http.MethodGet && strings.HasPrefix(path, "/admin/mail/campaign/plan-form"))
			},
			resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
				if method == http.MethodGet && path == "/admin/mail/campaign/plan-form" {
					return &pageview.Resource{URL: path, Title: "启动活动"}
				}
				return nil
			},
			wantPlan: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router, f := newMarketingPageRouterWithAccess(t, tc.canAccess, tc.resource)
			if router == nil {
				return
			}
			if err := f.seedCampaign(ctx, "九月活动"); err != nil {
				t.Fatal(err)
			}
			if err := f.seedContact(ctx, "sub@example.com", "订阅者", "subscribed", "vip"); err != nil {
				t.Fatal(err)
			}

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/mail/campaigns", nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("页面状态码 %d", recorder.Code)
			}
			body := recorder.Body.String()
			for _, want := range []string{"群发活动", "九月活动", "全部已订阅"} {
				if !strings.Contains(body, want) {
					t.Fatalf("页面缺少 %q；前 600 字：\n%s", want, firstN(body, 600))
				}
			}
			for _, marker := range []string{"设定时间 / 立即发送", "/admin/mail/campaign/plan-form?id="} {
				if got := strings.Contains(body, marker); got != tc.wantPlan {
					t.Fatalf("抽屉入口 %q：实际存在 %t，期望 %t；前 600 字：\n%s", marker, got, tc.wantPlan, firstN(body, 600))
				}
			}
			if strings.Contains(body, "sub@example.com") {
				t.Fatal("群发活动页出现了联系人邮箱 —— 两块职能没搬干净")
			}
		})
	}
}

func htmlAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func htmlHasClass(n *html.Node, cls string) bool {
	for _, part := range strings.Fields(htmlAttr(n, "class")) {
		if part == cls {
			return true
		}
	}
	return false
}

func htmlText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(b.String())
}

func htmlFindAll(root *html.Node, pred func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if pred(cur) {
			out = append(out, cur)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

func TestMailContactsPageRendersEmpty(t *testing.T) {
	router, _ := newMarketingPageRouter(t)
	if router == nil {
		return
	}
	for _, tc := range []struct {
		name, query, title string
		clearFilters       bool
	}{
		{"无筛选", "", "还没有联系人", false},
		{"关键词筛选", "?keyword=missing%40example.com", "没有匹配的联系人", true},
		{"状态筛选", "?status=subscribed", "没有匹配的联系人", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/mail/contacts"+tc.query, nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("空状态页面状态码 %d：%s", recorder.Code, firstN(recorder.Body.String(), 600))
			}
			body := recorder.Body.String()
			doc, err := html.Parse(strings.NewReader(body))
			if err != nil {
				t.Fatalf("解析 HTML 失败：%v", err)
			}
			theads := htmlFindAll(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "thead" })
			hasTheadRow := false
			hasEmailTh := false
			for _, thd := range theads {
				trs := htmlFindAll(thd, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "tr" })
				if len(trs) > 0 {
					hasTheadRow = true
				}
				ths := htmlFindAll(thd, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "th" })
				for _, th := range ths {
					if htmlText(th) == "邮箱" {
						hasEmailTh = true
					}
				}
			}
			if !hasTheadRow || !hasEmailTh {
				t.Fatalf("空状态表头缺失：hasTheadRow=%t hasEmailTh=%t", hasTheadRow, hasEmailTh)
			}

			emptyCells := htmlFindAll(doc, func(n *html.Node) bool {
				return n.Type == html.ElementNode && n.Data == "td" &&
					htmlAttr(n, "colspan") == "8" && htmlHasClass(n, "cell-wrap")
			})
			if len(emptyCells) != 1 {
				t.Fatalf("期望 1 个 colspan=8 cell-wrap 空态单元格，实际 %d", len(emptyCells))
			}

			titles := htmlFindAll(doc, func(n *html.Node) bool {
				return n.Type == html.ElementNode && n.Data == "p" && htmlHasClass(n, "empty-title")
			})
			foundTitle := false
			otherTitle := "还没有联系人"
			if !tc.clearFilters {
				otherTitle = "没有匹配的联系人"
			}
			for _, p := range titles {
				txt := htmlText(p)
				if txt == tc.title {
					foundTitle = true
				}
				if txt == otherTitle {
					t.Fatalf("空状态页面误入另一分档 %q", otherTitle)
				}
			}
			if !foundTitle {
				t.Fatalf("空状态页面缺少标题 %q", tc.title)
			}

			importLinks := htmlFindAll(doc, func(n *html.Node) bool {
				return n.Type == html.ElementNode && n.Data == "a" &&
					strings.HasPrefix(htmlAttr(n, "href"), "/admin/mail/contacts/import")
			})
			if len(importLinks) == 0 {
				t.Fatalf("空状态页面缺少导入入口 /admin/mail/contacts/import")
			}

			clearLinks := htmlFindAll(doc, func(n *html.Node) bool {
				return n.Type == html.ElementNode && n.Data == "a" &&
					htmlAttr(n, "href") == "/admin/mail/contacts" &&
					htmlHasClass(n, "btn") &&
					htmlText(n) == "清空筛选看全部"
			})
			if (len(clearLinks) > 0) != tc.clearFilters {
				t.Fatalf("清空筛选出口：实际存在 %t，期望 %t", len(clearLinks) > 0, tc.clearFilters)
			}
			if !strings.Contains(body, "</table>") || !strings.Contains(body, "</html>") {
				t.Fatalf("空状态页面未完整闭合")
			}
		})
	}
}

func TestMailMarketingLegacyPathRedirects(t *testing.T) {
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/mail/marketing", mailhttp.NewHandle(nil, nil, nil).MailMarketingRedirect)

	for _, tc := range []struct {
		name    string
		query   string
		want    map[string]string
		dropped []string
	}{
		{"无参数", "", nil, nil},
		{"透传三个筛选参数", "?keyword=vip%40example.com&status=subscribed&page=2",
			map[string]string{"keyword": "vip@example.com", "status": "subscribed", "page": "2"}, nil},
		{"丢弃活动类参数", "?keyword=vip&campaignId=9&runStatus=failed",
			map[string]string{"keyword": "vip"}, []string{"campaignId", "runStatus"}},
		{"空白参数按未给处理", "?keyword=%20&status=&page=", nil, []string{"keyword", "status", "page"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/mail/marketing"+tc.query, nil))

			if recorder.Code != http.StatusFound {
				t.Fatalf("应回 302，实际 %d（Location=%s）", recorder.Code, recorder.Header().Get("Location"))
			}
			location := recorder.Header().Get("Location")
			parsed, err := url.Parse(location)
			if err != nil {
				t.Fatalf("Location 无法解析：%v（%s）", err, location)
			}
			if parsed.Path != "/admin/mail/contacts" {
				t.Fatalf("应跳到 /admin/mail/contacts，实际 %q", location)
			}
			got := parsed.Query()
			if len(got) != len(tc.want) {
				t.Fatalf("透传参数数量不符：%q（期望 %d 个，实际 %d 个）", location, len(tc.want), len(got))
			}
			for key, value := range tc.want {
				if got.Get(key) != value {
					t.Errorf("参数 %s 应为 %q，实际 %q（Location=%s）", key, value, got.Get(key), location)
				}
			}
			for _, key := range tc.dropped {
				if got.Has(key) {
					t.Errorf("参数 %s 应被丢弃，实际透传了（Location=%s）", key, location)
				}
			}
		})
	}
}
