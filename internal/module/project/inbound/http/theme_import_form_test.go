package projecthttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"
)

type stubImportProjectService struct {
	projectcontract.ProjectService
	gotID       string
	gotSettings json.RawMessage
}

func (s *stubImportProjectService) ImportTheme(_ context.Context, id string, settings json.RawMessage) (*projectdto.ThemeResp, error) {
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
	h := NewThemeAdminHandle(svc, noopThemePages{}, nil)

	router := newProjectUITestEngine(t)
	router.Fragment().POST("/admin/themes/import", h.ImportTheme)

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
