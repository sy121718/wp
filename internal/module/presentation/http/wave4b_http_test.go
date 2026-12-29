package presentationhttp

import (
	"context"
	presentationenums "go_wp/internal/module/presentation/enums"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	presentationdto "go_wp/internal/module/presentation/dto"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type stubWave4BPresSvc struct {
	gotPreview *presentationdto.PreviewInstanceReq
}

func (s *stubWave4BPresSvc) PreviewInstance(_ context.Context, req *presentationdto.PreviewInstanceReq) (*presentationdto.PreviewInstanceResp, error) {
	copy := *req
	s.gotPreview = &copy
	return &presentationdto.PreviewInstanceResp{HTML: "<p>ok</p>"}, nil
}

func (s *stubWave4BPresSvc) FormInboxExport(_ context.Context, _ *presentationdto.SiteFormInboxQuery) ([]byte, error) {
	return []byte("id,email\n1,a@example.com\n"), nil
}

func TestWave4BPreviewBindsJSONDraftDocument(t *testing.T) {
	svc := &stubWave4BPresSvc{}
	h := &Handle{previewInstance: svc.PreviewInstance, formInboxExport: svc.FormInboxExport}
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.Group("").Scene("presentation").JSON().POST("/api/presentation/preview", h.Preview).OnSuccess(presentationenums.MsgPreviewSuccess)

	w := httptest.NewRecorder()
	body := `{"entityType":"product","entityId":"p1","draftDocument":{"settings":{},"root":[]},"lang":"en-US"}`
	req := httptest.NewRequest(http.MethodPost, "/api/presentation/preview", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK || svc.gotPreview == nil || string(svc.gotPreview.DraftDocument) != `{"settings":{},"root":[]}` || svc.gotPreview.Lang != "en-US" {
		t.Fatalf("JSON 预览绑定失败: status=%d got=%+v body=%s", w.Code, svc.gotPreview, w.Body.String())
	}
}

func TestWave4BFormInboxExportSetsNoStoreHeader(t *testing.T) {
	svc := &stubWave4BPresSvc{}
	h := &Handle{previewInstance: svc.PreviewInstance, formInboxExport: svc.FormInboxExport}
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.Group("").Scene("presentation").GET("/admin/pages/form-inbox/export", web.NoStore, h.FormInboxExport)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/pages/form-inbox/export", nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("导出失败: status=%d body=%s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("期望 Cache-Control: no-store，实际 %q", got)
	}
}
