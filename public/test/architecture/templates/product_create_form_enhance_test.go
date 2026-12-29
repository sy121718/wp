package templates

import (
	"os"
	"strings"
	"testing"
)

func TestProductCreateFormUsesNativeControls(t *testing.T) {
	src, err := os.ReadFile("admin/product/components/product_create_form.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{`list="create-sku-candidates"`, `<datalist id="create-sku-candidates"`, `data-show-if-key="setDefaultPrice"`, `data-show-if-field="setDefaultPrice"`, `data-show-if-value="1"`} {
		if !strings.Contains(string(src), token) {
			t.Errorf("商品新建缺少原生候选或公共字段联动 %q", token)
		}
	}
}
