package templates

import (
	"strings"
	"testing"
)

func TestProductStatusRendersInPages(t *testing.T) {
	for _, tpl := range []string{"product/products.html", "product/product_detail.html"} {
		out := renderAdminPage(t, tpl, productCatalogData(nil))
		if !strings.Contains(out, "badge badge-warning") || !strings.Contains(out, "草稿") {
			t.Fatalf("%s 的草稿状态应渲染成「草稿」徽标，实际未命中", tpl)
		}
		if strings.Contains(out, `<span class="badge">draft</span>`) {
			t.Fatalf("%s 仍把原始状态值直接塞进徽标", tpl)
		}
	}
}
