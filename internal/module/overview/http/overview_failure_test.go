package overviewhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// failingProjectLister 让工程列表读取失败：用来验证聚合出错时回 500，
// 而不是拿空列表渲染出一张「没有数据」的假正常页面。
type failingProjectLister struct {
	projectcontract.ProjectLister
}

func (failingProjectLister) List(context.Context) ([]projectdto.ProjectResp, error) {
	return nil, errors.New("project list failed")
}

func TestOverviewPageReportsInternalError(t *testing.T) {
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	h := &overviewHandle{projects: failingProjectLister{}}
	r.Scene("overview").GET("/admin/inventory/overview", h.WarehouseOverviewPage)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/inventory/overview", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("工程列表失败应回 500，实际 %d %s", rec.Code, rec.Body.String())
	}
}
