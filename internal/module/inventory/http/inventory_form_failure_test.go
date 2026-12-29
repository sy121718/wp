package inventoryhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// inventoryFormRouter 复刻生产接线，包含成功、失败出口和请求取词作用域。
func inventoryFormRouter() *web.Router {
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(r)
	r.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	return r
}

func inventoryFormEngine(handler any) *web.Router {
	r := inventoryFormRouter()
	r.Group("").POST("/admin/inventory/form", handler)
	r.Group("").POST("/admin/inventory/reasons/bulk-status", handler)
	return r
}

type rejectedInventory struct {
	inventoryPageRenderStub
	err error
}

func (s *rejectedInventory) CreateWarehouse(context.Context, *inventorydto.CreateWarehouseReq) (*inventorydto.WarehouseResp, error) {
	return nil, s.err
}

func (s *rejectedInventory) CreateReason(context.Context, *inventorydto.CreateReasonReq) (*inventorydto.ReasonResp, error) {
	return nil, s.err
}

func (s *rejectedInventory) UpdateReason(context.Context, *inventorydto.UpdateReasonReq) (*inventorydto.ReasonResp, error) {
	return nil, s.err
}

func TestInventoryDrawerFailureReturnsActionError(t *testing.T) {
	for _, tt := range []struct {
		name, path string
		err        error
		status     int
	}{
		{"reason edit business", "reason/update", inventoryenums.Err(inventoryenums.ErrReasonStatusInvalid), http.StatusBadRequest},
		{"reason builtin", "reason/update", inventoryenums.Err(inventoryenums.ErrReasonBuiltin), http.StatusConflict},
		{"warehouse not found", "warehouse/create", inventoryenums.Err(inventoryenums.ErrWarehouseNotFound), http.StatusNotFound},
		{"warehouse code taken", "warehouse/create", inventoryenums.Err(inventoryenums.ErrWarehouseCodeTaken), http.StatusConflict},
		{"reason code taken", "reason/create", inventoryenums.Err(inventoryenums.ErrReasonCodeTaken), http.StatusConflict},
		{"warehouse internal", "warehouse/create", errors.New(`pq: relation "inventory_warehouses" does not exist`), http.StatusInternalServerError},
		{"reason internal", "reason/update", errors.New("SQLSTATE private"), http.StatusInternalServerError},
	} {
		for _, header := range []string{"", "true"} {
			t.Run(tt.name+"/hx="+header, func(t *testing.T) {
				h := newInventoryTestHandle(&rejectedInventory{err: tt.err})
				engine := inventoryFormRouter()
				route := engine.Group("/admin/inventory")
				route.POST("/reason/create", h.InventoryReasonCreate)
				route.POST("/reason/update", h.InventoryReasonUpdate)
				route.POST("/warehouse/create", h.InventoryWarehouseCreate)
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, "/admin/inventory/"+tt.path, strings.NewReader(url.Values{"projectId": {"p1"}, "id": {"7"}, "name": {"测试"}, "code": {"sample"}, "direction": {"in"}}.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				if header != "" {
					req.Header.Set("HX-Request", header)
				}
				engine.ServeHTTP(rec, req)

				if rec.Code != tt.status {
					t.Fatalf("status = %d，want %d", rec.Code, tt.status)
				}
				if got := rec.Header().Get("HX-Redirect"); got != "" {
					t.Fatalf("失败不该整页跳转，HX-Redirect = %q", got)
				}
				if rec.Header().Get("X-UI-Action") != "1" {
					t.Fatalf("X-UI-Action = %q，want 1", rec.Header().Get("X-UI-Action"))
				}
				if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
					t.Fatalf("Content-Type = %q，want application/json", ct)
				}
				body := rec.Body.String()
				if !strings.Contains(body, `"message"`) {
					t.Fatalf("失败应返回动作错误 JSON：%s", body)
				}
				for _, leak := range []string{"pq:", "SQLSTATE", "inventory_warehouses"} {
					if strings.Contains(body, leak) {
						t.Fatalf("内部原文泄漏到对外文案：%q", body)
					}
				}
				if strings.Contains(body, response.InternalFallback+"系统内部错误，请稍后重试") {
					t.Fatalf("归口文案重复：%s", body)
				}
			})
		}
	}
}
