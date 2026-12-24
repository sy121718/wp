package sysconfighttp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type missingOptions struct {
	sysconfigcontract.Service
	failure string
}

func (m missingOptions) GetGroup(_ context.Context, key string) (*sysconfigcontract.Group, error) {
	if key == m.failure {
		return nil, errors.New("SQLSTATE PRIVATE")
	}
	return &sysconfigcontract.Group{Key: key}, nil
}
func (m missingOptions) ListDictOptions(_ context.Context, kind string) ([]sysconfigdto.DictOption, error) {
	if kind == m.failure {
		return nil, facing.WithStatus(facing.New("optionsFailed|"+kind), http.StatusConflict)
	}
	return nil, nil
}
func (m missingOptions) ListCountryOptions(_ context.Context, lang string) ([]sysconfigdto.CountryOption, error) {
	return nil, facing.WithStatus(facing.New("optionsFailed|country"), http.StatusConflict)
}
func TestSettingsLoadFailureKeepsLanguageAndArguments(t *testing.T) {
	text.InstallRenderScope()
	i18n.InjectForTest(map[string]map[string]string{
		"optionsFailed": {"zh-CN": "无法加载 %s", "en-US": "Cannot load %s"},
		"uiInternalErr": {"zh-CN": "系统错误", "en-US": "Internal error"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	for _, source := range []string{"language", "currency", "country", "i18n", "trade"} {
		router := web.New(templates.NewJetHTMLRender("", false))
		pageview.InstallOnRouter(router)
		// /admin/system 前缀下含其他模块的 @route 声明（如 fx_settings.html），单测使用独立叶子路径做 BindViews。
		router.GET("/admin/system", sysconfighttp.NewAdminHandle(missingOptions{failure: source}).SystemPage)
		if err := router.Group("/admin/system").BindViews(); err != nil {
			t.Fatal(err)
		}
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
