package projecthttp

import (
	"context"
	"errors"
	projectenums "go_wp/internal/module/project/enums"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type themeSaveFailureStore struct {
	projectcontract.ProjectService
	reads int
	err   error
}

func (s *themeSaveFailureStore) GetTheme(context.Context, string) (*projectdto.ThemeResp, error) {
	s.reads++
	if s.err != nil {
		return nil, s.err
	}
	return &projectdto.ThemeResp{ID: "t-1", Name: "默认主题", Settings: []byte("{}")}, nil
}

func TestThemeSettingsSaveFailureIsFragment(t *testing.T) {
	for _, tc := range []struct {
		name          string
		form          url.Values
		err           error
		status, reads int
	}{
		{"missing-id", url.Values{}, nil, 400, 0},
		{"invalid-color", url.Values{"id": {"t-1"}, "colors.primary": {"not-a-color;invalid"}}, nil, 400, 1},
		{"missing-theme", url.Values{"id": {"t-1"}}, projectservice.ErrThemeNotFound, 404, 1},
		{"conflict", url.Values{"id": {"t-1"}}, facing.WithStatus(facing.New("ErrConflict"), 409), 409, 1},
		{"storage", url.Values{"id": {"t-1"}}, errors.New("raw backend details"), 500, 1},
	} {
		for _, header := range []string{"", "true"} {
			t.Run(tc.name+"/hx="+header, func(t *testing.T) {
				store := &themeSaveFailureStore{err: tc.err}
				h := &themeAdminHandle{projects: store}
				engine := web.New(nil)
				pageview.InstallOnRouter(engine)
				engine.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
				engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
				engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
				engine.Group("").SuccessFragment().POST("/admin/themes/settings/save", h.SaveThemeSettings).OnSuccess(projectenums.ThemeSettingsOKSaved, themeSettingsSavedTextFallback)
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, "/admin/themes/settings/save", strings.NewReader(tc.form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				if header != "" {
					req.Header.Set("HX-Request", header)
				}
				engine.ServeHTTP(rec, req)
				body := rec.Body.String()
				if rec.Code != tc.status || !strings.Contains(body, "data-ui-error") || !strings.Contains(body, `role="alert"`) {
					t.Fatalf("期望 %d 错误片段，实际 %d %s", tc.status, rec.Code, body)
				}
				for _, bad := range []string{"<!DOCTYPE", "theme-settings-form", "not-a-color;invalid", "raw backend details"} {
					if strings.Contains(body, bad) {
						t.Fatalf("失败响应不应包含 %q", bad)
					}
				}
				if store.reads != tc.reads {
					t.Fatalf("失败后不应重读主题，读取 %d 次，预期 %d 次", store.reads, tc.reads)
				}
			})
		}
	}
}
