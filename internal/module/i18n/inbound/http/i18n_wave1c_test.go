package i18nhttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	i18ndto "go_wp/internal/module/i18n/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func TestI18nWriteReqLengthValidation(t *testing.T) {
	valid := i18ndto.I18nWriteReq{
		Action:   "create",
		Key:      strings.Repeat("k", 100),
		Lang:     "zh-CN",
		Value:    "你好",
		Category: strings.Repeat("类", 20),
		Remark:   strings.Repeat("注", 200),
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("符合 Unicode 字符上限的输入应通过校验: %v", err)
	}

	cases := []struct {
		name string
		mod  func(*i18ndto.I18nWriteReq)
	}{
		{"key>100", func(r *i18ndto.I18nWriteReq) { r.Key = strings.Repeat("k", 101) }},
		{"lang>10", func(r *i18ndto.I18nWriteReq) { r.Lang = strings.Repeat("l", 11) }},
		{"category>20", func(r *i18ndto.I18nWriteReq) { r.Category = strings.Repeat("c", 21) }},
		{"remark>200", func(r *i18ndto.I18nWriteReq) { r.Remark = strings.Repeat("r", 201) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := valid
			tc.mod(&req)
			if err := req.Validate(); err == nil {
				t.Fatalf("%s 应被拒绝", tc.name)
			}
		})
	}
}

func TestI18nListEditLinkUsesFirstNonMissingLang(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(*web.Ctx, string, string) bool { return true },
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	engine.GET("/admin/i18n", func(c *web.Ctx) (web.Result, error) {
		data := &i18ndto.I18nListView{
			Langs: []string{"zh-CN", "en-US"},
			Rows: []i18n.KeyRow{
				{
					FirstExistingLang: "en-US", Key: "onlyEnKey",
					Cells: []i18n.KeyCell{
						{Lang: "zh-CN", Missing: true},
						{Lang: "en-US", Value: "Hello", Missing: false},
					},
				},
			},
			Pagination: pagination.NewPage(1, 1, 50),
		}
		return c.View("admin/system/i18n.html", data), nil
	})
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/i18n", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	want := `href="/admin/i18n/edit?key=onlyEnKey&amp;lang=en-US"`
	if !strings.Contains(body, want) {
		t.Fatalf("首列缺译时编辑链接应指向首个非缺译语言 en-US，未找到 %q：\n%s", want, body)
	}
}
