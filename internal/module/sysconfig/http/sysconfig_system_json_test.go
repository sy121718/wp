package sysconfighttp_test

import (
	"errors"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfighttp "go_wp/internal/module/sysconfig/http"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func TestSystemJSONAggregate(t *testing.T) {
	cases := []struct {
		name, body string
		dictErr    error
		status     int
	}{
		{name: "atomic aggregate", body: `defaultLang=en-US&siteLangURLMode=off&defaultCountry=US&defaultCurrency=USD&i18nVersion=7&tradeVersion=9`, status: 200},
		{name: "conflict", body: `defaultLang=en-US&siteLangURLMode=off&defaultCountry=US&defaultCurrency=USD&i18nVersion=7&tradeVersion=9`, status: 409},
		{name: "unknown option", body: `defaultLang=xx&siteLangURLMode=off&defaultCountry=US&defaultCurrency=USD&i18nVersion=7&tradeVersion=9`, status: 400},
		{name: "dictionary fails closed", body: `defaultLang=en-US&siteLangURLMode=off&defaultCountry=US&defaultCurrency=USD&i18nVersion=7&tradeVersion=9`, dictErr: errors.New("private SQL error"), status: 500},
		{name: "bad form", body: `i18nVersion=abc`, status: 400},
		{name: "missing version", body: `defaultLang=en-US&siteLangURLMode=off&defaultCountry=US&defaultCurrency=USD`, status: 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := support.NewMigratedPGTestDB(t)
			tradeVersion := int64(9)
			if tc.status == http.StatusConflict {
				tradeVersion++
			}
			seedSettings(t, db, map[string]sysconfigdto.Group{
				"i18n":  {Version: 7, Data: map[string]any{"expert": "retained"}},
				"trade": {Version: tradeVersion, Data: map[string]any{"expert": "retained"}},
			})
			if tc.dictErr != nil {
				injectSettingsFailure(t, db, "language", tc.dictErr)
			}
			svc := sysconfigservice.NewService(db, nil)
			h := sysconfighttp.NewAdminHandle(svc)
			engine := web.New(nil)
			engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
			engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
			pageview.InstallOnRouter(engine)
			engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Set("user_id", uint64(42)); c.Next() })
			engine.POST("/api/sysconfig/system/save", h.APISystemSave)
			req := httptest.NewRequest(http.MethodPost, "/api/sysconfig/system/save", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "private SQL") {
				t.Fatal("internal error leaked")
			}
			for key, want := range map[string]int64{"i18n": 7, "trade": tradeVersion} {
				if tc.status == http.StatusOK {
					want++
				}
				g := readSetting(t, svc, key)
				if g.Version != want || g.Data["expert"] != "retained" {
					t.Fatalf("配置须原子更新并保留未提交字段，期望 %s 版本 %d，实际 %+v", key, want, g)
				}
			}
		})
	}
}
