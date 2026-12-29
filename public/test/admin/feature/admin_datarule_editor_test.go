package feature

import (
	adminhttp "go_wp/internal/module/admin/http"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/internal/templates"
	"go_wp/pkg/datarule"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

func TestAdminDataruleEditorPageUsesLocalTemplates(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	initAdminPolicyTest(t, db)
	var words []struct{ ItemKey, Lang, ItemValue string }
	if err := db.Table("sys_i18n").Where("item_key IN ?", []string{"ruleEdDomClash", "ruleEdLoadFail", "ruleEdLoading"}).Find(&words).Error; err != nil {
		t.Fatal(err)
	}
	lexicon := map[string]map[string]string{}
	for _, word := range words {
		if lexicon[word.ItemKey] == nil {
			lexicon[word.ItemKey] = map[string]string{}
		}
		lexicon[word.ItemKey][word.Lang] = word.ItemValue
	}
	i18n.InjectForTest(lexicon, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	const domain = "EDITOR_LOCAL_TEST"
	if err := datarule.RegisterDomain(datarule.DomainConfig{Domain: domain, DomainLabel: "测试域", TableName: "sys_admin", WhiteList: []datarule.FieldDef{{Field: "username", Label: "账号", Operators: []string{"EQ", "LIKE"}}}}); err != nil {
		t.Fatal(err)
	}
	rule := adminmodel.SysRuleEntity{RuleName: "编辑器真实配置", Domain: domain, Status: 1, Config: "{\"omit_fields\":[\"username\"],\"condition_groups\":[{\"logic\":\"OR\",\"conditions\":[{\"field\":\"username\",\"op\":\"LIKE\",\"value\":\"alice\"}]}]}"}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	svc := adminservice.NewService(db)
	h := adminhttp.NewHandleWithDeps(svc, svc, svc, svc)
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Use(func(c *web.Ctx) {
		c.Next()
		if len(c.Errors()) > 0 {
			t.Errorf("页面渲染错误: %v", c.Errors())
		}
	})
	// 表单已迁入右抽屉：渲染的是片段，走 Fragment 出口（仍是同一份模板与同一套字段）。
	engine.Scene("admin.datarule").GET("/admin/datarules/edit", h.DatarulesEditDrawer).Fragment()
	if err := engine.Group("/admin/datarules").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/datarules/edit?id="+strconv.FormatUint(rule.ID, 10), nil))
	if rec.Code != 200 {
		t.Fatalf("页面状态=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`<datalist data-field-operators hidden><option value="EQ">EQ</option><option value="LIKE">LIKE</option></datalist>`, `<datalist data-rule-option-template><option></option></datalist>`, "data-datarule-editor", "data-rule-group-template", "data-rule-row-template", "data-initial-field=\"username\"", "data-initial-op=\"LIKE\"", "value=\"alice\"", "name=\"omit_fields\" value=\"username\" checked", "请选择字段"} {
		if !strings.Contains(body, want) {
			t.Errorf("首屏缺少真实配置或模板 %q", want)
		}
	}
	if strings.Contains(body, "/admin/datarules/config-editor") {
		t.Fatal("页面仍依赖已退役HTML端点")
	}
	for _, lang := range []string{"zh-CN", "en-US", "zh-CN"} {
		translated := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/admin/datarules/edit?id="+strconv.FormatUint(rule.ID, 10), nil)
		req.Header.Set("Accept-Language", lang)
		engine.ServeHTTP(translated, req)
		for key, entries := range lexicon {
			if translated.Code != 200 || !strings.Contains(translated.Body.String(), entries[lang]) {
				t.Errorf("%s 的 %s 未按数据库词库渲染", lang, key)
			}
		}
	}
	if err := os.WriteFile("/tmp/wp-admin-datarule-editor-page.html", rec.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}
