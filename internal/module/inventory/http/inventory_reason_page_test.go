package inventoryhttp

import (
	"context"
	"errors"
	"fmt"
	inventoryservice "go_wp/internal/module/inventory/service"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	bulkids "go_wp/pkg/web/bulkids"
)

type reasonUpdateSpy struct {
	*inventoryservice.Service
	calls  []*inventorydto.UpdateReasonReq
	failID string
}

func (s *reasonUpdateSpy) UpdateReason(_ context.Context, req *inventorydto.UpdateReasonReq) (*inventorydto.ReasonResp, error) {
	s.calls = append(s.calls, req)
	if req.ID == s.failID {
		return nil, errors.New("failure")
	}
	return &inventorydto.ReasonResp{ID: req.ID}, nil
}

// BulkUpdateReasonStatus 复刻真实语义：任一失败整批拒绝，不落库。
func (s *reasonUpdateSpy) BulkUpdateReasonStatus(_ context.Context, req *inventorydto.BulkReasonStatusReq) error {
	for _, id := range req.IDs {
		s.calls = append(s.calls, &inventorydto.UpdateReasonReq{ProjectID: req.ProjectID, ID: id, Status: &req.Status})
	}
	for _, id := range req.IDs {
		if id == s.failID {
			return inventoryenums.Err(inventoryenums.ErrReasonStatusInvalid)
		}
	}
	return nil
}

func TestInventoryReasonsBulkStatus(t *testing.T) {
	for _, tc := range []struct {
		name      string
		values    url.Values
		failID    string
		wantCalls int
		wantTitle string
	}{
		// 任一条失败整批拒绝：失败只给一句提示，不渲染逐条明细。
		{"partial", url.Values{"projectId": {"p1"}, "status": {"disabled"}, "ids": {"1", "2"}}, "1", 2, `"code":400`},
		{"duplicate", url.Values{"projectId": {"p1"}, "status": {"disabled"}, "ids": {"1", "2", "1"}}, "", 0, `"code":400`},

		// 没注入词库：业务错误落到共享归口文案，不泄漏裸 key。
		{"invalid status", url.Values{"projectId": {"p1"}, "status": {"unknown"}, "ids": {"1"}}, "", 0, "参数有误"},
		{"empty selection", url.Values{"projectId": {"p1"}, "status": {"active"}}, "", 0, `"code":400`},
		{"limit", func() url.Values {
			v := url.Values{"projectId": {"p1"}, "status": {"active"}}
			for i := 0; i <= bulkids.MaxIDs; i++ {
				v.Add("ids", fmt.Sprint(i))
			}
			return v
		}(), "", 0, fmt.Sprintf(bulkids.TooManyTemplate, strconv.Itoa(bulkids.MaxIDs), strconv.Itoa(bulkids.MaxIDs+1))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spy := &reasonUpdateSpy{failID: tc.failID}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/admin/inventory/reasons/bulk-status",
				strings.NewReader(tc.values.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			engine := inventoryFormEngine((newInventoryTestHandle(spy)).InventoryReasonsBulkStatus)
			engine.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("状态码 %d，want 400", rec.Code)
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.wantTitle) {
				t.Errorf("响应文案 %q 缺少 %q", body, tc.wantTitle)
			}
			if len(spy.calls) != tc.wantCalls {
				t.Fatalf("calls = %d, want %d", len(spy.calls), tc.wantCalls)
			}
			for _, req := range spy.calls {
				if req.ProjectID != "p1" || req.Status == nil || req.Name != nil || req.Sort != nil {
					t.Errorf("update changed non-target fields: %+v", req)
				}
			}
		})
	}
}

func TestInventoryReasonBulkUsesUpdatePermission(t *testing.T) {
	body, err := os.ReadFile("inventory_router.go")
	if err != nil {
		t.Fatal(err)
	}

	route := regexp.MustCompile(`pages\.POST\("/inventory/reasons/bulk-status",\s*mw\.CasbinMiddlewareForPath\("/admin/inventory/reason/update"\),\s*[\w.]+\.InventoryReasonsBulkStatus\)`)
	if !route.Match(body) {
		t.Fatal("bulk route must share reason_update enforcement")
	}
}

type editableReasonSpy struct {
	inventoryPageRenderStub
	project, id string
}

func (s *editableReasonSpy) EditableReason(_ context.Context, project, id string) (*inventorydto.ReasonResp, error) {
	s.project, s.id = project, id
	if id != "7" {
		return nil, inventoryenums.Err(inventoryenums.ErrReasonNotFound)
	}
	return s.reasons[0], nil
}

func TestInventoryReasonViews(t *testing.T) {
	spy := &editableReasonSpy{inventoryPageRenderStub: inventoryPageRenderStub{reasons: []*inventorydto.ReasonResp{{ID: "7", Code: "sample_reason", Direction: "in", Name: "sampleReason", Status: "disabled", CanEdit: true, NextStatus: "active"}}}}
	router := newInventoryPageTestRouter(t, spy, &inventoryPageRenderProjects{})
	for _, tc := range []struct {
		path   string
		status int
		want   []string
	}{
		{"?project=project-1", 200, []string{"sample_reason", `form="reason-status-7"`, `name="status" value="active"`, `data-drawer-src="/admin/inventory/reasons/new?`, `data-drawer-src="/admin/inventory/reasons/edit?`, `data-write-reload`}},
		{"/new?project=project-1", 200, []string{`id="reason-new-form"`, `data-drawer-fragment`, `action="/admin/inventory/reason/create?project=project-1"`, `name="projectId" value="project-1"`, `name="direction"`}},
		{"/edit?project=project-1&id=7", 200, []string{`id="reason-edit-form"`, `data-drawer-fragment`, `action="/admin/inventory/reason/update?project=project-1"`, `name="id" value="7"`, "sample_reason"}},
		{"/edit?project=project-1", 400, []string{"data-ui-error"}},
		{"/edit?project=project-1&id=8", 404, []string{"data-ui-error"}},
	} {
		for _, header := range []string{"", "true"} {
			t.Run(tc.path+"/hx="+header, func(t *testing.T) {
				spy.project, spy.id = "", ""
				req := httptest.NewRequest(http.MethodGet, "/admin/inventory/reasons"+tc.path, nil)
				if header != "" {
					req.Header.Set("HX-Request", header)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				body := rec.Body.String()
				if rec.Code != tc.status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
					t.Fatalf("预期 HTML %d，实际 %d %.240s", tc.status, rec.Code, body)
				}
				for _, want := range tc.want {
					if !strings.Contains(body, want) {
						t.Errorf("响应缺少 %q", want)
					}
				}
				if id := req.URL.Query().Get("id"); spy.id != id || (id != "" && spy.project != "project-1") {
					t.Fatalf("编辑读取范围错误 %q/%q", spy.project, spy.id)
				}
				if tc.status == 200 && strings.HasPrefix(tc.path, "/") {
					for _, marker := range []string{`data-write-close="[data-drawer]"`, `data-write-reload`, `data-write-status`, `data-write-result`} {
						if !strings.Contains(body, marker) {
							t.Errorf("原因抽屉缺少 %q", marker)
						}
					}
				}
				if strings.HasPrefix(tc.path, "/") && strings.Contains(body, "</html>") {
					t.Error("抽屉不能返回整页")
				}
			})
		}
	}
}

func TestInventoryReasonUpdateNotice(t *testing.T) {
	spy := &reasonUpdateSpy{}
	router := inventoryFormRouter()
	router.Group("").POST("/admin/inventory/reason/update", (newInventoryTestHandle(spy)).InventoryReasonUpdate)
	for _, header := range []string{"", "true"} {
		t.Run("hx="+header, func(t *testing.T) {
			spy.calls = nil
			req := httptest.NewRequest(http.MethodPost, "/admin/inventory/reason/update?project=project-1", strings.NewReader("projectId=project-1&id=7&status=disabled"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if header != "" {
				req.Header.Set("HX-Request", header)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Body.String(), `"code":200`) || !strings.Contains(rec.Body.String(), "操作成功") || rec.Header().Get("Location") != "" || rec.Header().Get("HX-Redirect") != "" {
				t.Fatalf("写入成功应返回动作成功 JSON：%d %s", rec.Code, rec.Body.String())
			}
			if len(spy.calls) != 1 {
				t.Fatalf("更新次数 %d", len(spy.calls))
			}
			got := spy.calls[0]
			if got.ProjectID != "project-1" || got.ID != "7" || got.Name != nil || got.Sort != nil || got.Status == nil || *got.Status != "disabled" {
				t.Fatalf("停用不应覆盖其他字段：%+v", got)
			}
		})
	}
}
