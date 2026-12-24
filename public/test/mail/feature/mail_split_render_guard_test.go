package feature

import (
	"fmt"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	mailhttp "go_wp/internal/module/mail/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/web"
)

var (
	mailSplitKeyResidueRe = regexp.MustCompile(`admin\.[a-z0-9_]+(?:\.[a-z0-9_]+)+`)
	mailSplitTheadRe      = regexp.MustCompile(`(?s)<thead>.*?</thead>`)
	mailSplitThRe         = regexp.MustCompile(`<th[\s>]`)
)

// setMailTestAdminAccess 在测试期临时安装 AdminPort.CanAccess，结束自动还原（防止污染其它测试）。
func setMailTestAdminAccess(t *testing.T, fn func(c *web.Ctx, path, method string) bool) {
	t.Helper()
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: fn})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
}

func mailSplitEngine(t *testing.T) *web.Router {
	t.Helper()
	setMailTestAdminAccess(t, func(*web.Ctx, string, string) bool { return true })
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	engine.Use(func(c *web.Ctx) {
		c.Next()

		for _, item := range c.Errors() {
			t.Logf("渲染错误: %v", item)
		}
	})
	// 生产装配里请求级取词作用域由 routers 装一次；最小引擎同样要装，
	// 否则模板里的全局 t/tf 不可用（这正是本轮把取词收回共享接线的目标）。
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	return engine
}

func mailSplitGET(t *testing.T, engine *web.Router, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	engine.ServeHTTP(rec, req)
	return rec
}

func mailSplitTheadColumns(body string) int {
	thead := mailSplitTheadRe.FindString(body)
	if thead == "" {
		return -1
	}
	return len(mailSplitThRe.FindAllString(thead, -1))
}

func mailSplitKeyResidue(body string) []string {
	seen := map[string]bool{}
	var out []string
	for _, hit := range mailSplitKeyResidueRe.FindAllString(body, -1) {
		if !seen[hit] {
			seen[hit] = true
			out = append(out, hit)
		}
	}
	return out
}

type mailListCase struct {
	name, path, heading, dropTable string
	cols                           int
}

var mailListCases = []mailListCase{
	{"发信账号", "/admin/mail", "发信账号", "mail_accounts", 8},
	{"邮件模板", "/admin/mail/templates", "邮件模板", "mail_templates", 7},
	{"联系人", "/admin/mail/contacts", "联系人", "mail_contacts", 8},
	{"群发活动", "/admin/mail/campaigns", "群发活动", "mail_campaigns", 7},
	{"自动化流程", "/admin/mail/automation", "自动化流程", "mail_automations", 6},
	{"运行记录", "/admin/mail/automation/runs", "运行实例", "mail_automation_runs", 6},
}

func mailListRouter(t *testing.T, h *mailhttp.Handle) *web.Router {
	t.Helper()
	r := mailSplitEngine(t)
	pages := r.Scene("mail")
	pages.GET("/admin/mail", h.MailPage).Page(mailhttp.AccountsPageTemplate)
	pages.GET("/admin/mail/templates", h.MailTemplatesPage).Page(mailhttp.TemplatesPageTemplate)
	pages.GET("/admin/mail/contacts", h.MailContactsPage).Page(mailhttp.ContactsPageTemplate)
	pages.GET("/admin/mail/campaigns", h.MailCampaignsPage).Page(mailhttp.CampaignsPageTemplate)
	pages.GET("/admin/mail/automation", h.MailAutomationPage).Page(mailhttp.AutomationPageTemplate)
	pages.GET("/admin/mail/automation/runs", h.MailAutomationRunsPage).Page(mailhttp.AutomationRunsPageTemplate)
	if err := r.Group("/admin/mail").BindViews(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMailSplitSixPagesRenderWithMatchingColumns(t *testing.T) {
	fixture := newMailFeatureFixture(t)
	if fixture == nil {
		return
	}
	// 系统数据自带邮件模板；本用例要核对六个页面在空列表时的列数对齐，先清空。
	if err := fixture.db.Exec("DELETE FROM mail_templates").Error; err != nil {
		t.Fatalf("清空系统邮件模板失败: %v", err)
	}
	handle := mailhttp.NewHandle(fixture.svc, nil, nil)

	for _, page := range mailListCases {
		t.Run(page.name, func(t *testing.T) {
			engine := mailListRouter(t, handle)

			rec := mailSplitGET(t, engine, page.path)
			body := rec.Body.String()
			if rec.Code != http.StatusOK {
				t.Fatalf("%s 状态码 %d，正文前 400 字：%s", page.path, rec.Code, mailHead(body))
			}

			if !strings.Contains(body, "<h1") {
				t.Errorf("%s 页面没有 <h1>", page.path)
			}
			if !strings.Contains(body, page.heading) {
				t.Errorf("%s 页面标题缺少文案 %q", page.path, page.heading)
			}

			cols := mailSplitTheadColumns(body)
			if cols != page.cols {
				t.Errorf("%s 表头 %d 列，规格 %d 列", page.path, cols, page.cols)
			}
			empty := fmt.Sprintf(`<td colspan="%d" class="cell-wrap">`, page.cols)
			if !strings.Contains(body, empty) {
				t.Errorf("%s 空态行缺列数对齐：期望 %s", page.path, empty)
			}

			if !strings.Contains(body, "</html>") {
				t.Errorf("%s 文档不完整（缺 </html>），正文前 400 字：%s", page.path, mailHead(body))
			}
			if keys := mailSplitKeyResidue(body); len(keys) > 0 {
				t.Errorf("%s 正文残留未翻译的 i18n key：%v", page.path, keys)
			}
		})
	}
}

func TestMailSplitFailureRendersErrorPageAndHidesInternalError(t *testing.T) {
	for _, tc := range mailListCases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newMailFeatureFixture(t)
			if fixture == nil {
				return
			}
			handle := mailhttp.NewHandle(fixture.svc, nil, nil)

			if err := fixture.db.Exec("DROP TABLE IF EXISTS " + tc.dropTable + " CASCADE").Error; err != nil {
				t.Fatalf("构造 %s 读取故障失败：%v", tc.dropTable, err)
			}

			if fixture.db.Migrator().HasTable(tc.dropTable) {
				t.Fatalf("%s 仍然存在，失败场景没有构造出来", tc.dropTable)
			}

			engine := mailListRouter(t, handle)

			rec := mailSplitGET(t, engine, tc.path)
			assertMailReadFailure(t, rec, tc.path)
		})
	}
}

func TestMailSplitLegacyMarketingRedirectsToContacts(t *testing.T) {
	fixture := newMailFeatureFixture(t)
	if fixture == nil {
		return
	}
	handle := mailhttp.NewHandle(fixture.svc, nil, nil)

	cases := []struct {
		name      string
		query     string
		wantQuery map[string]string
	}{
		{"无筛选参数", "", nil},
		{"keyword 透传", "?keyword=%E5%BC%A0%E4%B8%89", map[string]string{"keyword": "张三"}},
		{"status 与 page 一起透传", "?status=subscribed&page=3", map[string]string{"status": "subscribed", "page": "3"}},
		{"活动类参数被丢弃", "?campaign_page=2&campaign_status=running", nil},
		{"混合参数只留目标页认识的", "?keyword=abc&campaign_page=2", map[string]string{"keyword": "abc"}},
		{"空值参数不产生空 query", "?keyword=&status=", nil},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			engine := mailSplitEngine(t)
			engine.GET(mailSplitLegacyPath, handle.MailMarketingRedirect)

			engine.GET("/admin/mail/contacts", handle.MailContactsPage).Page(mailhttp.ContactsPageTemplate)
			if err := engine.Group("/admin/mail/contacts").BindViews(); err != nil {
				t.Fatal(err)
			}

			rec := mailSplitGET(t, engine, mailSplitLegacyPath+tc.query)
			if rec.Code != http.StatusFound {
				t.Fatalf("%s 状态码 %d，期望 302（Location=%q）", mailSplitLegacyPath, rec.Code, rec.Header().Get("Location"))
			}

			location := rec.Header().Get("Location")
			parsed, err := url.Parse(location)
			if err != nil {
				t.Fatalf("Location %q 不是合法 URL：%v", location, err)
			}
			if parsed.Path != "/admin/mail/contacts" {
				t.Errorf("Location 落点 %q，期望 /admin/mail/contacts", parsed.Path)
			}

			got := parsed.Query()
			if len(got) != len(tc.wantQuery) {
				t.Errorf("透传参数 %v，期望 %v", got, tc.wantQuery)
			}
			for key, want := range tc.wantQuery {
				if got.Get(key) != want {
					t.Errorf("透传参数 %s = %q，期望 %q", key, got.Get(key), want)
				}
			}

			landing := mailSplitGET(t, engine, parsed.RequestURI())
			if landing.Code != http.StatusOK {
				t.Errorf("落点页 %s 状态码 %d，正文前 400 字：%s", parsed.RequestURI(), landing.Code, mailHead(landing.Body.String()))
			}
		})
	}
}
