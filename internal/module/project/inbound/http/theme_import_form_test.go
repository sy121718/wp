package projecthttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

type stubImportProjectService struct {
	projectcontract.ProjectService
	failure     error
	gotID       string
	gotSettings json.RawMessage
}

func (s *stubImportProjectService) ImportTheme(_ context.Context, id string, settings json.RawMessage) (*projectdto.ThemeResp, error) {
	if s.failure != nil {
		return nil, s.failure
	}
	s.gotID = id
	s.gotSettings = append(json.RawMessage(nil), settings...)
	return &projectdto.ThemeResp{ID: id, Settings: settings}, nil
}

type noopThemePages struct{}

func (noopThemePages) AttachThemeToUnassigned(context.Context, string, string) error { return nil }
func (noopThemePages) MarkStaleForTheme(context.Context, string) ([]string, error)   { return nil, nil }
func (noopThemePages) RebuildStale(context.Context, []string) error                  { return nil }

func TestImportThemeAcceptsFormJSON(t *testing.T) {
	svc := &stubImportProjectService{}
	h := NewThemeAdminHandle(svc, noopThemePages{})

	router := newProjectUITestEngine(t)
	router.SuccessFragment().POST("/admin/themes/import", h.ImportTheme).OnSuccess(projectenums.ThemeSettingsOKSaved, themeSettingsSavedTextFallback)

	form := url.Values{
		"id":       {"theme-1"},
		"settings": {`{"colors":{"primary":"#112233"}}`},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/themes/import", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if svc.gotID != "theme-1" {
		t.Fatalf("期望导入主题 id=theme-1，实际 %q（status=%d body=%s）", svc.gotID, w.Code, w.Body.String())
	}
	if string(svc.gotSettings) != `{"colors":{"primary":"#112233"}}` {
		t.Fatalf("期望导入原始 JSON 设置，实际 %q", string(svc.gotSettings))
	}

	badForm := url.Values{
		"id":       {"theme-1"},
		"settings": {`{not-json`},
	}
	badReq := httptest.NewRequest(http.MethodPost, "/admin/themes/import", strings.NewReader(badForm.Encode()))
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badW := httptest.NewRecorder()
	router.ServeHTTP(badW, badReq)
	if badW.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应返回 400，实际 %d", badW.Code)
	}
}

func TestThemeWriteErrorsKeepStatus(t *testing.T) {
	svc := &stubImportProjectService{}
	h := NewThemeAdminHandle(svc, noopThemePages{})
	router := newProjectUITestEngine(t)
	router.SuccessFragment().POST("/admin/themes/import", h.ImportTheme).OnSuccess(projectenums.ThemeSettingsOKSaved, themeSettingsSavedTextFallback)
	router.SuccessFragment().POST("/admin/themes/create", h.CreateTheme).OnSuccess(projectenums.ThemeOKCreated, "主题已创建")
	for path, form := range map[string]string{"/admin/themes/create": "projectId=project-1&name=test", "/admin/themes/import": "id=theme-1&settings=%7B%7D"} {
		for _, status := range []int{http.StatusConflict, http.StatusInternalServerError} {
			svc.failure = errors.New("private theme failure")
			if status == http.StatusConflict {
				svc.failure = facing.WithStatus(projectenums.Err(projectenums.ErrThemeDuplicateName), status)
			}
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != status || !strings.Contains(w.Body.String(), "data-ui-error") || strings.Contains(w.Body.String(), "private theme failure") {
				t.Fatalf("%s 期望 %d，实际 %d %s", path, status, w.Code, w.Body)
			}
		}
	}
}

func (s *stubImportProjectService) CreateTheme(_ context.Context, _ *projectdto.ThemeCreateReq) (*projectdto.ThemeResp, error) {
	return nil, s.failure
}
