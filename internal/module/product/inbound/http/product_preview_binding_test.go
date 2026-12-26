package producthttp

import (
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 预览端点声明为表单写：选择项由 attr:<id> 重复键提交，由表单入口按声明前缀收集。
func TestVariantPreviewBindsFormSelections(t *testing.T) {
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/api/product/variant/preview",
		strings.NewReader("productId=p1&projectId=pr1&attr:a2=b&attr:a1=v1&attr:a1=v2")))
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	form, err := binding.Form[productdto.VariantPreviewFormReq](c)
	if err != nil {
		t.Fatal(err)
	}
	r := previewFromForm(form)
	if r.ProductID != "p1" || len(r.Selections) != 2 || r.Selections[1].AttributeID != "a2" ||
		r.Selections[0].AttributeID != "a1" || len(r.Selections[0].ValueIDs) != 2 || r.Selections[0].ValueIDs[1] != "v2" || r.Selections[0].ValueIDs[0] != "v1" {
		t.Fatalf("绑定丢失选择：%+v err=%v", r, err)
	}
}
