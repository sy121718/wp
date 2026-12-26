package productdto_test

import (
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAttributeValuesJSON(t *testing.T) {
	for _, tc := range []struct {
		raw string
		bad bool
	}{
		{`[]`, false}, {`[{"id":"v1","key":"red","label":"红","sort":2,"enabled":false}]`, false},
		{`{}`, true}, {`[{"sort":"bad"}]`, true}, {`[{"enabled":"maybe"}]`, true},
	} {
		c := webtest.Context(nil, httptest.NewRecorder())
		c.SetRequest(httptest.NewRequest("POST", "/", strings.NewReader(`{"id":"a1","values":`+tc.raw+`}`)))
		c.Request().Header.Set("Content-Type", "application/json")
		req, err := binding.JSON[productdto.SetAttributeValuesReq](c)
		if (err != nil) != tc.bad {
			t.Fatalf("属性值 %s 解析结果不符 %v", tc.raw, err)
		}
		if !tc.bad && (req.Values == nil || (tc.raw != "[]" && (len(req.Values) != 1 || req.Values[0].Enabled == nil || *req.Values[0].Enabled || req.Values[0].Sort != 2))) {
			t.Fatalf("显式 false、排序或空集合丢失 %+v", req.Values)
		}
	}
}
func TestAttributeVariationJSON(t *testing.T) {
	for _, raw := range []string{`true`, `false`, `null`, `"false"`} {
		c := webtest.Context(nil, httptest.NewRecorder())
		c.SetRequest(httptest.NewRequest("POST", "/", strings.NewReader(`{"id":"a1","isVariation":`+raw+`}`)))
		c.Request().Header.Set("Content-Type", "application/json")
		req, err := binding.JSON[productdto.UpdateAttributeReq](c)
		if (err != nil) != (raw == `"false"`) || (err == nil && ((req.IsVariation == nil) != (raw == "null") || req.IsVariation != nil && *req.IsVariation != (raw == "true"))) {
			t.Fatalf("属性开关 %s 解析结果不符 %v", raw, err)
		}
	}
}
