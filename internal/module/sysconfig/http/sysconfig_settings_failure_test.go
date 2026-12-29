package sysconfighttp_test

import (
	"errors"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	sysconfighttp "go_wp/internal/module/sysconfig/http"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// 只在指定配置或字典查询上注入错误，保留真实的加载顺序和错误处理。
func injectSettingsFailure(t *testing.T, db *gorm.DB, source string, failure error) {
	t.Helper()
	inject := func(tx *gorm.DB) {
		where, ok := tx.Statement.Clauses["WHERE"].Expression.(clause.Where)
		if !ok {
			return
		}
		for _, e := range where.Exprs {
			if expr, ok := e.(clause.Expr); ok && len(expr.Vars) == 1 && expr.Vars[0] == source {
				tx.AddError(failure)
				return
			}
		}
	}
	if err := db.Callback().Query().Before("gorm:query").Register("test:settings_group", inject); err != nil {
		t.Fatal(err)
	}
	if err := db.Callback().Row().Before("gorm:row").Register("test:settings_options", inject); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsLoadFailureKeepsLanguageAndArguments(t *testing.T) {
	text.InstallRenderScope()
	i18n.InjectForTest(map[string]map[string]string{
		"optionsFailed": {"zh-CN": "无法加载 %s", "en-US": "Cannot load %s"},
		"uiInternalErr": {"zh-CN": "系统错误", "en-US": "Internal error"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	for _, source := range []string{"language", "currency", "country", "i18n", "trade"} {
		db := support.NewMigratedPGTestDB(t)
		failure := facing.WithStatus(facing.New("optionsFailed|"+source), http.StatusConflict)
		if source == "i18n" || source == "trade" {
			failure = errors.New("SQLSTATE PRIVATE")
		}
		injectSettingsFailure(t, db, source, failure)
		router := web.New(templates.NewJetHTMLRender("", false))
		pageview.InstallOnRouter(router)
		// /admin/system 前缀下含其他模块的 @route 声明（如 fx_settings.html），单测使用独立叶子路径做 BindViews。
		router.GET("/admin/system", sysconfighttp.NewAdminHandle(sysconfigservice.NewService(db, nil)).SystemPage)
		if err := router.Group("/admin/system").BindViews(); err != nil {
			t.Fatal(err)
		}
		for _, lang := range []string{"zh-CN", "en-US"} {
			req := httptest.NewRequest("GET", "/admin/system", nil)
			req.Header.Set("Accept-Language", lang)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			status := 409
			want := map[string]string{"zh-CN": "无法加载 ", "en-US": "Cannot load "}[lang] + source
			if source == "i18n" || source == "trade" {
				status = 500
				want = map[string]string{"zh-CN": "系统错误", "en-US": "Internal error"}[lang]
			}
			body := rec.Body.String()
			if rec.Code != status || !strings.Contains(body, want) || !strings.Contains(body, "data-ui-error") || strings.Contains(body, "PRIVATE") || strings.Contains(body, "optionsFailed") || strings.Contains(body, "/api/sysconfig/system/save") {
				t.Errorf("%s %s 状态=%d，预期=%d，页面应含 %q，实际 %s", source, lang, rec.Code, status, want, body)
			}
		}
	}
}
