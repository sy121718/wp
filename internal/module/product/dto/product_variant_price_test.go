package productdto

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
)

func TestBulkVariantPriceForm(t *testing.T) {
	parse := func(s string) (*BulkVariantPriceReq, error) {
		c := webtest.Context(nil, httptest.NewRecorder())
		c.SetRequest(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("productId=p&"+s)))
		c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return binding.Form[BulkVariantPriceReq](c)
	}
	for _, bad := range []string{"", "price=", "price=+", "price=NaN", "price=Inf", "price=-1.5", "price=abc", "price=10&comparePrice=-2"} {
		if _, err := parse(bad); err == nil {
			t.Errorf("没有拒绝非法设价 %q", bad)
		}
	}
	r, err := parse("price=+0+&comparePrice=+&clearCompare=1&variantIds=v1&variantIds=v2")
	if err != nil || r.Price != 0 || r.ComparePrice != nil || !r.ClearCompare || len(r.VariantIDs) != 2 {
		t.Fatalf("零价和清空语义异常 %+v %v", r, err)
	}
	r, err = parse("price=12.5&comparePrice=+13+&clearCompare=true")
	if err != nil || r.Price != 12.5 || r.ComparePrice == nil || *r.ComparePrice != 13 || r.ClearCompare {
		t.Fatalf("价格字段异常 %+v %v", r, err)
	}
}
