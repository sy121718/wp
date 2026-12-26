package producthttp

import (
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
)

// 商品删除与标签重算入口通过统一表单绑定和校验。
// 这条判据锁定「协议唯一」的事实 —— 退回兼容入口会让契约重新报 unknown。
func TestProductWriteDTOsAcceptFormdataThroughExplicitFormEntry(t *testing.T) {
	cases := []struct {
		name string
		body string
		bind func(c *web.Ctx) bool
	}{
		{"DeleteBrandReq", "id=b1&projectId=p1", func(c *web.Ctx) bool {
			_, err := binding.Form[productdto.DeleteBrandReq](c)
			return err == nil
		}},
		{"DeleteCategoryReq", "id=c1&projectId=p1", func(c *web.Ctx) bool {
			_, err := binding.Form[productdto.DeleteCategoryReq](c)
			return err == nil
		}},
		{"DeleteTagReq", "id=t1&projectId=p1", func(c *web.Ctx) bool {
			_, err := binding.Form[productdto.DeleteTagReq](c)
			return err == nil
		}},
		{"DeleteAttributeReq", "id=a1&projectId=p1", func(c *web.Ctx) bool {
			_, err := binding.Form[productdto.DeleteAttributeReq](c)
			return err == nil
		}},
		{"BulkDeleteReq", "projectId=p1&ids=x&ids=y", func(c *web.Ctx) bool {
			_, err := binding.Form[productdto.BulkDeleteReq](c)
			return err == nil
		}},
		{"RecalcTagsReq", "projectId=p1", func(c *web.Ctx) bool {
			_, err := binding.Form[productdto.RecalcTagsReq](c)
			return err == nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := web.New(nil)
			var bound bool
			r.POST("/x", func(c *web.Ctx) { bound = tc.bind(c) })
			w := httptest.NewRecorder()
			rq := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(tc.body))
			rq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.ServeHTTP(w, rq)
			if !bound {
				t.Fatalf("%s 走显式表单入口时应接受表单编码", tc.name)
			}
		})
	}
}

// 收窄后 JSON 编码必须被拒：这是有意行为，不是回归。
func TestProductWriteFormEndpointsRejectJSONBody(t *testing.T) {
	r := web.New(nil)
	var bound bool
	r.POST("/x", func(c *web.Ctx) {
		_, err := binding.Form[productdto.DeleteBrandReq](c)
		bound = err == nil
	})
	rq := httptest.NewRequest(http.MethodPost, "/x",
		strings.NewReader(`{"id":"b1","projectId":"p1"}`))
	rq.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(httptest.NewRecorder(), rq)
	if bound {
		t.Fatal("表单端点不应接受 JSON 编码（协议必须唯一）")
	}
}
