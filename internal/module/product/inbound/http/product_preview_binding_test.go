package producthttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
)

// 预览端点声明为表单写：选择项由 attr:<id> 重复键提交，由表单入口按声明前缀收集。
func TestVariantPreviewBindsFormSelections(t *testing.T) {
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/api/product/variant/preview",
		strings.NewReader("productId=p1&projectId=pr1&mode=sync&attr:a2=b&attr:a1=v1&attr:a1=v2&optionValues=%7B%7D&skuCode=X&optionValues=%7B%7D&skuCode=")))
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	form, err := binding.Form[productdto.PreviewVariantReq](c)
	if err != nil {
		t.Fatal(err)
	}
	if form.ProductID != "p1" || form.Mode != "sync" || len(form.Attributes) != 2 || strings.Join(form.Attributes["a1"], ",") != "v1,v2" || strings.Join(form.SKUCodes, ",") != "X," || len(form.OptionValues) != 2 {
		t.Fatalf("绑定丢失选择：%+v err=%v", form, err)
	}
}
