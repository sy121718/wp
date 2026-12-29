package inventoryhttp

import (
	"context"
	"errors"
	inventoryservice "go_wp/internal/module/inventory/service"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

type warehouseFailure struct {
	*inventoryservice.Service
	err   error
	calls int
}

func (s *warehouseFailure) GetWarehouse(context.Context, *inventorydto.GetWarehouseReq) (*inventorydto.WarehouseResp, error) {
	s.calls++
	return nil, s.err
}
func (s *warehouseFailure) DeleteWarehouse(context.Context, *inventorydto.DeleteWarehouseReq) error {
	s.calls++
	return s.err
}

func TestInventoryServiceErrorStatus(t *testing.T) {
	raw := errors.New("private warehouse query")
	for _, tc := range []struct {
		name, method, path, body string
		err                      error
		status, calls            int
	}{
		{"绑定缺 ID", "GET", "/warehouse", "", raw, 400, 0},
		{"查询失败", "GET", "/warehouse?id=1", "", raw, 500, 1},
		{"仓库不存在", "GET", "/warehouse?id=1", "", inventoryenums.Err(inventoryenums.ErrWarehouseNotFound), 404, 1},
		{"请求体无效", "POST", "/delete", "id=%zz", raw, 400, 0},
		{"删除失败", "POST", "/delete", "id=1", raw, 500, 1},
		{"删除默认仓库", "POST", "/delete", "id=1", inventoryenums.Err(inventoryenums.ErrWarehouseIsDefault), 409, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &warehouseFailure{err: tc.err}
			h := newInventoryTestHandle(svc, InventoryPagePorts{})
			r := web.New(nil)
			view.InstallOnRouter(r)
			r.Scene(inventoryErrScene).GET("/warehouse", h.GetWarehouse).JSON().OnSuccess(inventoryenums.MsgDetailSuccess)
			r.Scene(inventoryErrScene).POST("/delete", h.InventoryWarehouseDelete)
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.method == http.MethodPost {
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if tc.method == http.MethodPost && rec.Header().Get("X-UI-Action") != "1" {
				t.Fatalf("删除失败应返回操作回执，实际 %s", rec.Body.String())
			}
			var result struct {
				Code int `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Code != tc.status || rec.Code != tc.status || svc.calls != tc.calls || strings.Contains(rec.Body.String(), raw.Error()) {
				t.Fatalf("HTTP %d 查询 %d 次，响应 %s", rec.Code, svc.calls, rec.Body.String())
			}
		})
	}
}
