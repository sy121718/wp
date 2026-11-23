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

// 详情页的「商品不存在」分支已经删掉：取不到商品时控制器直接交 JSON 失败，
// 成功页永远有 Product，模板里不该再留 isset(.Product) 的空态分支。
func TestProductDetailTemplateHasNoNotFoundBranch(t *testing.T) {
	text := adminTemplateSource(t, "product_detail.html")
	if strings.Contains(text, "admin.product_detail.notFound") {
		t.Fatalf("详情模板仍保留不可达的「商品不存在」空态分支")
	}
	if strings.Contains(text, "isset(.Product)") {
		t.Fatalf("详情模板仍在按 Product 是否存在分叉：成功页必然带 Product，失败走 JSON")
	}
}
