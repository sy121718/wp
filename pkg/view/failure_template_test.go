package view_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
	"go_wp/pkg/web"
)

// 真实公共模板与错误模板自身失效的应急出口使用同一组协议断言。
func TestFailureTemplates(t *testing.T) {
	for _, mode := range []string{"embed", "broken", "absent"} {
		t.Run(mode, func(t *testing.T) {
			var renderer web.Renderer
			if mode != "absent" {
				paths := []string{"admin/errors/page.html", "admin/errors/failure.html"}
				if mode == "broken" {
					paths = nil
				}
				renderer = jet.NewJetHTMLRenderWithSource(jet.Source{ReleaseLoader: jet.NewFSLoader(ui.TemplatesFS(), paths)}, false)
			}
			r := web.New(renderer)
			view.InstallOnRouter(r)
			batch := facing.WithBlockedItems(facing.NewMessage("batchRejected", "批量拒绝"), []facing.BlockedItem{
				{ID: "1", Name: "<img>", ReasonKey: "blockedOne", Fallback: "原因 <one>"},
				{ID: "item-2", ReasonKey: "blockedTwo", Fallback: "原因 2"},
			})
			handler := func(c *web.Ctx) (web.Result, error) {
				return nil, facing.WithStatus(batch, http.StatusConflict)
			}
			r.GET("/page", handler).Page()
			r.GET("/fragment", handler).Fragment()
			r.GET("/text", func(c *web.Ctx) (web.Result, error) {
				return nil, facing.WithStatus(facing.NewText("节点 <abc> 缺少内容"), 422)
			}).Fragment()
			r.GET("/internal", func(c *web.Ctx) (web.Result, error) { return nil, errors.New("sql: raw error") }).Page()
			for _, tc := range []struct {
				path   string
				code   int
				page   bool
				expect []string
			}{
				{"/page", 409, true, []string{"批量拒绝", "&lt;img&gt;", "原因 &lt;one&gt;", "item-2", "原因 2"}},
				{"/fragment", 409, false, []string{"批量拒绝", "&lt;img&gt;", "原因 &lt;one&gt;", "item-2", "原因 2"}},
				{"/text", 422, false, []string{"节点 &lt;abc&gt; 缺少内容"}},
				{"/internal", 500, true, nil},
			} {
				req := httptest.NewRequest("GET", tc.path, nil)
				req.Header.Set("Accept-Language", "en-US")
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req.WithContext(logger.WithRequestID(req.Context(), "trace-53")))
				body := rec.Body.String()
				if rec.Code != tc.code || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || rec.Header().Get("Cache-Control") != "no-store" || strings.Count(body, "data-ui-error") != 1 || strings.Contains(body, "<html") != tc.page || strings.Contains(body, "<ul") != (tc.code == 409) || strings.Contains(body, "sql: raw") || strings.Contains(body, "<img>") || strings.Contains(body, "<abc>") {
					t.Fatalf("%s: %d %v %s", tc.path, rec.Code, rec.Header(), body)
				}
				if tc.page {
					tc.expect = append(tc.expect, `lang="en-US"`)
				}
				if tc.page && mode == "embed" {
					tc.expect = append(tc.expect, "theme.min.css")
				}
				for _, v := range append(tc.expect, "trace-53") {
					if !strings.Contains(body, v) {
						t.Errorf("%s 缺少 %s: %s", tc.path, v, body)
					}
				}
			}
		})
	}
}

// 字段错误（facing.FieldError）必须渲染 data-error-field，实体明细（facing.BlockedError）
// 不得冒充字段名，且重复 ID、名称、无 ID 项与请求 ID 须完整保留。
func TestFailureTemplatesSeparateFieldsFromItems(t *testing.T) {
	for _, mode := range []string{"embed", "absent"} {
		t.Run(mode, func(t *testing.T) {
			var renderer web.Renderer
			if mode == "embed" {
				paths := []string{"admin/errors/page.html", "admin/errors/failure.html"}
				renderer = jet.NewJetHTMLRenderWithSource(jet.Source{ReleaseLoader: jet.NewFSLoader(ui.TemplatesFS(), paths)}, false)
			}
			r := web.New(renderer)
			view.InstallOnRouter(r)
			mixed := facing.WithFields(
				facing.WithBlockedItems(facing.NewMessage("mixedRejected", "混合拒绝"), []facing.BlockedItem{
					{ID: "17", Name: "导航甲", ReasonKey: "dupA", Fallback: "路径冲突"},
					{ID: "17", Name: "导航甲", ReasonKey: "dupB", Fallback: "来源无效"},
					{Name: "导航乙", ReasonKey: "noID", Fallback: "地址无效"},
				}),
				map[string]facing.Msg{
					"customerEmail": {Key: "badEmail", Fallback: "邮箱格式不正确"},
					"shippingTotal": {Key: "badShip", Fallback: "运费最多两位小数"},
				},
			)
			r.GET("/mixed", func(c *web.Ctx) (web.Result, error) {
				return nil, facing.WithStatus(mixed, http.StatusUnprocessableEntity)
			}).Fragment()

			req := httptest.NewRequest("GET", "/mixed", nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req.WithContext(logger.WithRequestID(req.Context(), "req-mix-1")))
			body := rec.Body.String()
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status=%d body=%s", rec.Code, body)
			}
			for _, want := range []string{"混合拒绝", "导航甲", "路径冲突", "来源无效", "导航乙", "地址无效", "customerEmail", "邮箱格式不正确", "shippingTotal", "运费最多两位小数", "req-mix-1"} {
				if !strings.Contains(body, want) {
					t.Errorf("缺少 %q: %s", want, body)
				}
			}
			if mode == "embed" {
				if strings.Contains(body, `data-error-field="17"`) {
					t.Errorf("实体明细 ID 不得输出为 data-error-field: %s", body)
				}
				if !strings.Contains(body, `data-error-field="customerEmail"`) || !strings.Contains(body, `data-error-field="shippingTotal"`) {
					t.Errorf("字段错误必须输出 data-error-field: %s", body)
				}
			}
		})
	}
}
