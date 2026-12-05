package unit

import (
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"strings"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
)

func TestRuleConfigBinding(t *testing.T) {
	accept := []struct{ name, body string }{
		{"空配置", `{"rule_name":"r","domain":"ADMIN","config":{},"status":1}`},
		{"完整配置", `{"rule_name":"r","domain":"ADMIN","config":{"omit_fields":["phone"],"condition_groups":[{"logic":"OR","conditions":[{"field":"status","op":"IN","value":"1,2"}]}]},"status":1}`},
	}
	for _, c := range accept {
		t.Run("通过/"+c.name, func(t *testing.T) {
			if err := bindRuleCreate(c.body); err != nil {
				t.Fatalf("合法配置应通过绑定: %v", err)
			}
		})
	}

	reject := []struct{ name, body string }{
		{"条件组缺 logic", `{"rule_name":"r","domain":"ADMIN","config":{"condition_groups":[{"conditions":[{"field":"status","op":"EQ"}]}]},"status":1}`},
		{"logic 取值非法", `{"rule_name":"r","domain":"ADMIN","config":{"condition_groups":[{"logic":"XOR","conditions":[{"field":"status","op":"EQ"}]}]},"status":1}`},
		{"op 取值非法", `{"rule_name":"r","domain":"ADMIN","config":{"condition_groups":[{"logic":"AND","conditions":[{"field":"status","op":"CONTAINS"}]}]},"status":1}`},
		{"条件缺 field", `{"rule_name":"r","domain":"ADMIN","config":{"condition_groups":[{"logic":"AND","conditions":[{"op":"EQ"}]}]},"status":1}`},
		{"condition_groups 元素不是对象", `{"rule_name":"r","domain":"ADMIN","config":{"condition_groups":["x"]},"status":1}`},
		{"domain 超长", `{"rule_name":"r","domain":"` + strings.Repeat("A", 51) + `","config":{},"status":1}`},
	}
	for _, c := range reject {
		t.Run("拒绝/"+c.name, func(t *testing.T) {
			if err := bindRuleCreate(c.body); err == nil {
				t.Fatalf("非法配置应被绑定层拒绝: %s", c.body)
			}
		})
	}
}

func bindRuleCreate(body string) error {
	req := httptest.NewRequest("POST", "/api/admin/datarule/create", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var target admindto.RuleCreateReq
	c := webtest.Context(req, httptest.NewRecorder())
	return c.BindJSONInto(&target)
}
