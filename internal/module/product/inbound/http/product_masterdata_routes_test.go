package producthttp

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestProductMasterDataPageRoutesAreRegistered 固定商品主数据四类页面的新建 / 编辑路由：
// 列表模板直接链接这些地址，漏挂会在运行期变成 404。
func TestProductMasterDataPageRoutesAreRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	pages := r.Group("/admin")
	handle := &ProductPageHandle{}

	registerProductAttributePages(pages, handle)
	registerProductTaxonomyPages(pages, handle)
	registerProductTagPages(pages, handle)

	got := map[string]bool{}
	for _, route := range r.Routes() {
		if route.Method == http.MethodGet {
			got[route.Path] = true
		}
	}

	want := []string{
		"/admin/product-attributes/new",
		"/admin/product-attributes/edit",
		"/admin/product-categories/new",
		"/admin/product-categories/edit",
		"/admin/product-brands/new",
		"/admin/product-brands/edit",
		"/admin/product-tags/new",
		"/admin/product-tags/edit",
	}
	for _, path := range want {
		if !got[path] {
			t.Errorf("缺少页面路由 %s", path)
		}
	}
}
