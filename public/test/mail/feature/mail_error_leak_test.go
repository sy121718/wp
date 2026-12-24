package feature

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func mailHead(s string) string {
	if len(s) <= 400 {
		return s
	}
	return s[:400] + "…"
}

const mailInternText = "系统内部错误，请稍后重试"

func assertMailReadFailure(t *testing.T, rec *httptest.ResponseRecorder, where string) {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != http.StatusInternalServerError || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("%s 应返回 HTML 500，实际 %d %q", where, rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, want := range []string{"<h1>500</h1>", "data-ui-error", mailInternText, "</html>"} {
		if !strings.Contains(body, want) {
			t.Errorf("%s 缺少 %q：%s", where, want, mailHead(body))
		}
	}
	assertMailLeakFree(t, where, body)
}

var mailLeakTokens = []string{
	"SQLSTATE", "uq_", "pg_", `relation "`, "constraint", "mail_accounts", "mail_templates",
}

func assertMailLeakFree(t *testing.T, where, text string) {
	t.Helper()
	for _, tok := range mailLeakTokens {
		if strings.Contains(text, tok) {
			t.Errorf("%s 泄漏内部细节 %q：%s", where, tok, mailHead(text))
		}
	}
}

func newMailLeakRouter(t *testing.T, f *mailFixture) *web.Router {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))

	engine.Use(func(c *web.Ctx) {
		c.Next()
		for _, ge := range c.Errors() {
			t.Logf("渲染错误: %v", ge)
		}
	})
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	h := mailhttp.NewHandle(f.svc, nil, nil)
	engine.GET("/admin/mail", h.MailPage).Page(mailhttp.AccountsPageTemplate)
	engine.GET("/admin/mail/accounts/edit", h.MailAccountEditPage).Page(mailhttp.MailAccountFormPageTemplate)
	engine.GET("/admin/mail/templates/editor", h.MailTemplateEditor).Page(mailhttp.TemplateEditorPageTemplate)
	engine.GET("/admin/mail/contacts", h.MailContactsPage).Page(mailhttp.ContactsPageTemplate)
	engine.GET("/admin/mail/automation", h.MailAutomationPage).Page(mailhttp.AutomationPageTemplate)
	if err := engine.Group("/admin/mail").BindViews(); err != nil {
		t.Fatal(err)
	}
	engine.POST("/admin/mail/account/save", h.MailAccountSave)
	engine.POST("/admin/mail/template/save", h.MailTemplateSave)
	return engine
}

func mailPOST(engine *web.Router, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestMailPageHidesInternalError(t *testing.T) {
	f := newMailFeatureFixture(t)
	if f == nil {
		return
	}
	engine := newMailLeakRouter(t, f)

	if err := f.db.Exec("DROP TABLE IF EXISTS mail_accounts CASCADE").Error; err != nil {
		t.Fatalf("制造故障失败：%v", err)
	}

	_, rawErr := f.svc.ListAccounts(context.Background(), "")
	if rawErr == nil {
		t.Fatal("反证失败：表已删除，ListAccounts 却成功了")
	}
	if !strings.Contains(rawErr.Error(), "mail_accounts") || !strings.Contains(rawErr.Error(), "SQLSTATE") {
		t.Fatalf("反证失败：原始错误应带表名与 SQLSTATE，实际 %v", rawErr)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/mail", nil))
	assertMailReadFailure(t, rec, "邮箱配置页响应体")
	assertMailReadFailure(t, mailSplitGET(t, engine, "/admin/mail/accounts/edit?id=1"), "账号编辑页")
}

func TestMailTemplateReadErrorDoesNotStartNewTemplate(t *testing.T) {
	f := newMailFeatureFixture(t)
	if f == nil {
		return
	}
	engine := newMailLeakRouter(t, f)
	if err := f.db.Exec("DROP TABLE IF EXISTS mail_templates CASCADE").Error; err != nil {
		t.Fatal(err)
	}
	rec := mailSplitGET(t, engine, "/admin/mail/templates/editor?templateKey=demo_tpl")
	assertMailReadFailure(t, rec, "模板编辑器")
	if strings.Contains(rec.Body.String(), `id="tplSave"`) {
		t.Fatal("读取失败后不能继续显示可保存的空模板")
	}
}

func TestMailAccountSaveRedirectHidesInternalError(t *testing.T) {
	f := newMailFeatureFixture(t)
	if f == nil {
		return
	}
	engine := newMailLeakRouter(t, f)
	if err := f.db.Exec("DROP TABLE IF EXISTS mail_accounts CASCADE").Error; err != nil {
		t.Fatalf("制造故障失败：%v", err)
	}

	_, rawErr := f.svc.CreateAccount(context.Background(), &maildto.SaveAccountReq{
		Name: "营销账号", FromEmail: "news@example.com", Host: "smtp.example.com", Port: 587,
		Purpose: "marketing", Password: "secret",
	})
	if rawErr == nil {
		t.Fatal("反证失败：表已删除，CreateAccount 却成功了")
	}
	if !strings.Contains(rawErr.Error(), "mail_accounts") || !strings.Contains(rawErr.Error(), "SQLSTATE") {
		t.Fatalf("反证失败：原始错误应带表名与 SQLSTATE，实际 %v", rawErr)
	}

	rec := mailPOST(engine, "/admin/mail/account/save", url.Values{
		"name":       {"营销账号"},
		"from_email": {"news@example.com"},
		"host":       {"smtp.example.com"},
		"port":       {"587"},
		"purpose":    {"marketing"},
		"password":   {"secret"},
	})
	body := rec.Body.String()
	assertMailLeakFree(t, "保存发信账号的错误片段", body)
	if rec.Code != http.StatusInternalServerError || rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(body, `"code":500`) {
		t.Fatalf("基础设施错误应返回 500 动作错误 JSON：%d %s", rec.Code, mailHead(body))
	}
}

func TestMailAutomationPageHidesInternalError(t *testing.T) {
	f := newMailFeatureFixture(t)
	if f == nil {
		return
	}
	engine := newMailLeakRouter(t, f)
	if err := f.db.Exec("DROP TABLE IF EXISTS mail_automations CASCADE").Error; err != nil {
		t.Fatalf("制造故障失败：%v", err)
	}
	_, rawErr := f.svc.ListAutomations(context.Background(), &maildto.AutomationListReq{Page: 1, PageSize: 20})
	if rawErr == nil {
		t.Fatal("反证失败：表已删除，ListAutomations 却成功了")
	}
	if !strings.Contains(rawErr.Error(), "mail_automations") || !strings.Contains(rawErr.Error(), "SQLSTATE") {
		t.Fatalf("反证失败：原始错误应带表名与 SQLSTATE，实际 %v", rawErr)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/mail/automation", nil))
	assertMailReadFailure(t, rec, "自动化列表页响应体")
}

func TestMailContactsPageHidesInternalError(t *testing.T) {
	f := newMailFeatureFixture(t)
	if f == nil {
		return
	}
	engine := newMailLeakRouter(t, f)
	if err := f.db.Exec("DROP TABLE IF EXISTS mail_contacts CASCADE").Error; err != nil {
		t.Fatalf("制造故障失败：%v", err)
	}
	_, rawErr := f.svc.ListContacts(context.Background(), &maildto.ContactFilterReq{Page: 1, PageSize: 10})
	if rawErr == nil {
		t.Fatal("反证失败：表已删除，ListContacts 却成功了")
	}
	if !strings.Contains(rawErr.Error(), "mail_contacts") || !strings.Contains(rawErr.Error(), "SQLSTATE") {
		t.Fatalf("反证失败：原始错误应带表名与 SQLSTATE，实际 %v", rawErr)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/mail/contacts", nil))
	assertMailReadFailure(t, rec, "联系人页响应体")
}

// mailInvalidParamText 与词库（迁移 058 的 ErrInvalidParam/zh-CN）一致。
// 声明处只给 key，成品句归词库，所以这里必须注入同一条词条才能验出
// 「业务错误仍可读」——不注入的话任何业务 key 都会落成归口文案。
const mailInvalidParamText = "请求参数无效"

func TestMailBusinessMessageStillVisible(t *testing.T) {
	f := newMailFeatureFixture(t)
	if f == nil {
		return
	}
	i18n.InjectForTest(map[string]map[string]string{
		mailenums.ErrInvalidParam: {"zh-CN": mailInvalidParamText},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	engine := newMailLeakRouter(t, f)

	rec := mailPOST(engine, "/admin/mail/template/save", url.Values{"locale": {"zh-CN"}})
	body := rec.Body.String()
	assertMailLeakFree(t, "业务错误片段", body)

	if rec.Code != http.StatusBadRequest || !strings.Contains(body, mailInvalidParamText) {
		t.Fatalf("业务错误应渲染 400 错误片段并给出原因：%d %s", rec.Code, mailHead(body))
	}
	if strings.Contains(body, mailInternText) {
		t.Error("白名单业务错误被误吞成归口文案 —— 运营再也看不到「哪一项不合法」")
	}

}

type mailTemplateReader struct {
	mailcontract.MailService
	filter maildto.TemplateFilter
}

func (m *mailTemplateReader) ListTemplatesPage(_ context.Context, filter maildto.TemplateFilter, _, _ int) ([]*maildto.TemplateItem, pagination.Page, error) {
	m.filter = filter
	return nil, pagination.NewPage(0, 1, 20), nil
}
func (*mailTemplateReader) TemplateLocales(context.Context) ([]string, error) {
	return nil, errors.New("SQLSTATE mail_templates")
}

func TestMailTemplateLocaleFailureAndFilter(t *testing.T) {
	svc := &mailTemplateReader{}
	r := mailSplitEngine(t)
	r.GET("/admin/mail/templates", mailhttp.NewHandle(svc, nil, nil).MailTemplatesPage).Page(mailhttp.TemplatesPageTemplate)
	if err := r.Group("/admin/mail/templates").BindViews(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query string
		want  maildto.TemplateFilter
	}{
		{"locale=", maildto.TemplateFilter{}},
		{"locale=__common__", maildto.TemplateFilter{HasLocale: true, HasFilter: true}},
		{"locale=zh-CN", maildto.TemplateFilter{Locale: "zh-CN", HasLocale: true, HasFilter: true}},
		{"keyword=welcome&locale=", maildto.TemplateFilter{Keyword: "welcome", HasFilter: true}},
	} {
		rec := mailSplitGET(t, r, "/admin/mail/templates?"+tc.query)
		assertMailReadFailure(t, rec, tc.query)
		if svc.filter != tc.want {
			t.Errorf("%s 筛选条件为 %+v，期望 %+v", tc.query, svc.filter, tc.want)
		}
	}
}
