package templates

import (
	"strings"
	"testing"
)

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
