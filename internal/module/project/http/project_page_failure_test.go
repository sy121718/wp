package projecthttp

import (
	"context"
	"errors"
	projectenums "go_wp/internal/module/project/enums"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

type projectReadFailure struct {
	fakeShippingProjects
	listErr, themeErr, localeErr, impactErr error
}

func (p *projectReadFailure) List(context.Context) ([]projectdto.ProjectResp, error) {
	return []projectdto.ProjectResp{{ID: "p1"}}, p.listErr
}
func (p *projectReadFailure) ListThemes(context.Context, string) ([]projectdto.ThemeResp, error) {
	return nil, p.themeErr
}
func (p *projectReadFailure) ListLocales(context.Context, string) ([]projectdto.LocaleResp, error) {
	return []projectdto.LocaleResp{{Lang: "zh-CN"}}, p.localeErr
}
func (p *projectReadFailure) LocaleRetireImpacts(context.Context, string, []string) (map[string]int, error) {
	return nil, p.impactErr
}

func TestProjectReadFailuresReturnErrorPage(t *testing.T) {
	raw := errors.New("private settings query")
	for _, tc := range []struct {
		name, path string
		projects   projectReadFailure
		status     int
	}{
		{"主题工程", "/admin/themes", projectReadFailure{listErr: raw}, 500},
		{"主题列表", "/admin/themes", projectReadFailure{themeErr: raw}, 500},
		{"设置工程", "/admin/settings", projectReadFailure{listErr: raw}, 500},
		{"设置详情", "/admin/settings", projectReadFailure{fakeShippingProjects: fakeShippingProjects{detailErr: raw}}, 500},
		{"工程已删除", "/admin/settings", projectReadFailure{fakeShippingProjects: fakeShippingProjects{missing: true}}, 404},
		{"语言清单", "/admin/settings", projectReadFailure{localeErr: raw}, 500},
		{"语言下线影响", "/admin/settings", projectReadFailure{impactErr: raw}, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newProjectUITestEngine(t)
			r.GET("/admin/settings", (&siteSettingsAdminHandle{projects: &tc.projects}).SiteSettings)
			r.GET("/admin/themes", (&themeAdminHandle{list: tc.projects.List, listThemes: tc.projects.ListThemes}).ThemeManage)
			if err := r.Group("/admin").BindViews(); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			body := rec.Body.String()
			if rec.Code != tc.status || !strings.Contains(body, "data-ui-error") || strings.Contains(body, raw.Error()) || strings.Contains(body, "/admin/settings/save") || strings.Contains(body, "<table") {
				t.Fatalf("返回 HTTP %d，预期脱敏错误页 %d", rec.Code, tc.status)
			}
		})
	}
}

func (p *projectReadFailure) ExportTheme(context.Context, string) (string, json.RawMessage, error) {
	return "", nil, p.themeErr
}
func (p *projectReadFailure) ApplyThemePreset(context.Context, string, string) (*projectdto.ThemeResp, error) {
	return nil, p.themeErr
}

func TestThemeReadErrorStatus(t *testing.T) {
	raw := errors.New("private database query")
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"数据源", raw, 500},
		{"主题不存在", projectservice.ErrThemeNotFound, 404},
		{"保留服务状态", facing.WithStatus(projectservice.ErrThemeNotFound, 403), 403},
		{"配置错误", projectservice.ErrInvalidThemeSettings, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newProjectUITestEngine(t)
			projects := &projectReadFailure{themeErr: tc.err}
			h := &themeAdminHandle{exportTheme: projects.ExportTheme, applyThemePreset: projects.ApplyThemePreset}
			r.Stream().GET("/admin/themes/export", h.ExportTheme)
			r.SuccessFragment().POST("/admin/themes/preset", h.PresetTheme).OnSuccess(projectenums.ThemeSettingsOKSaved, themeSettingsSavedTextFallback)
			for _, req := range []*http.Request{
				httptest.NewRequest(http.MethodGet, "/admin/themes/export?id=1", nil),
				httptest.NewRequest(http.MethodPost, "/admin/themes/preset", strings.NewReader("id=1&preset=reset")),
			} {
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				if rec.Code != tc.status || strings.Contains(rec.Body.String(), raw.Error()) || rec.Header().Get("Content-Disposition") != "" {
					t.Fatalf("%s 应为 %d，实际 %d", req.URL.Path, tc.status, rec.Code)
				}
			}
		})
	}
}
