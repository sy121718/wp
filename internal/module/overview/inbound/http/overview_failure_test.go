package overviewhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/web/webtest"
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
	rec := httptest.NewRecorder()
	c := webtest.Context(httptest.NewRequest(http.MethodGet, "/admin/inventory/overview", nil), rec)
	h := &overviewHandle{projects: failingProjectLister{}}
	h.WarehouseOverviewPage(c)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("工程列表失败应回 500，实际 %d %s", rec.Code, rec.Body.String())
	}
}
