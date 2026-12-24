package mediahttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// deleteProbeMedia 只记录删除是否真的落到 service：本用例只关心绑定层放不放行。
type deleteProbeMedia struct {
	mediacontract.MediaService
	got *mediadto.DeleteReq
}

func (s *deleteProbeMedia) Delete(_ context.Context, req *mediadto.DeleteReq) error {
	copied := *req
	s.got = &copied
	return nil
}

// TestDeleteWithoutProjectIDIsAccepted：sys_attachment 不是工程隔离表，前端删除请求从不带
// projectId；把 projectId 声明成必填会让单条与批量删除整体 400。
func TestDeleteWithoutProjectIDIsAccepted(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "仅 id", body: `{"id":12}`},
		{name: "空 projectId", body: `{"id":12,"projectId":""}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &deleteProbeMedia{}
			router := web.New(nil)
			view.InstallOnRouter(router)
			router.Scene("media").JSON().POST("/delete", NewHandle(svc).Delete)
			req := httptest.NewRequest(http.MethodPost, "/delete", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("删除请求被绑定层拒绝：status=%d body=%s", rec.Code, rec.Body.String())
			}
			if svc.got == nil || svc.got.ID != 12 {
				t.Fatalf("删除未落到 service：%+v", svc.got)
			}
		})
	}
}

// TestDeleteStillRequiresID：放宽 projectId 不等于放宽 id。
func TestDeleteStillRequiresID(t *testing.T) {
	svc := &deleteProbeMedia{}
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.Scene("media").JSON().POST("/delete", NewHandle(svc).Delete)
	req := httptest.NewRequest(http.MethodPost, "/delete", strings.NewReader(`{"projectId":"p-1"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK || svc.got != nil {
		t.Fatalf("缺 id 必须被拒：status=%d service=%+v", rec.Code, svc.got)
	}
}
