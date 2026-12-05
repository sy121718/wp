package fxhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	fxdto "go_wp/internal/module/fx/dto"
	"go_wp/pkg/web/webtest"
)

// failingSettingsService 只实现设置页能力，并让数据聚合失败：
// 用来验证 service 出错时控制器回的是 500，而不是把失败吞成空白页面。
type failingSettingsService struct {
	PageService
}

func (failingSettingsService) SettingsPageData(context.Context, *fxdto.SettingsQuery) (*fxdto.SettingsPageResp, error) {
	return nil, errors.New("fx aggregate failed")
}

func TestFxSettingsPageReportsInternalError(t *testing.T) {
	rec := httptest.NewRecorder()
	c := webtest.Context(httptest.NewRequest(http.MethodGet, "/admin/system/fx", nil), rec)
	NewFxSettingsHandle(failingSettingsService{}).FxSettingsPage(c)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("service 失败应回 500，实际 %d %s", rec.Code, rec.Body.String())
	}
}
