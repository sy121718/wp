package middleware

import (
	"go_wp/pkg/jsonx"
	"testing"
)

func TestDiscoveryEmbeddedRequest(t *testing.T) {
	type Rule struct {
		Scope   string           `json:"scope" form:"scope" binding:"required"`
		Params  jsonx.RawMessage `json:"params" form:"-" doc:"参数对象"`
		Private string           `json:"-" form:"-"`
	}
	type Apply struct {
		*Rule
		Note string `json:"note" form:"note"`
	}
	schema := OpenAPIJSONSchema(Apply{})
	props := schema["properties"].(map[string]any)
	if len(props) != 3 || props["scope"] == nil || props["note"] == nil || len(schema["required"].([]string)) != 1 {
		t.Fatal(schema)
	}
	params := props["params"].(map[string]any)
	if params["type"] != nil || params["description"] != "参数对象" {
		t.Fatal(params)
	}
	if len(OpenAPIParamSchema(Apply{})) != 2 {
		t.Fatal("内嵌查询参数未展开")
	}
	type Hidden struct {
		Rule `json:"-"`
	}
	if len(OpenAPIJSONSchema(Hidden{})["properties"].(map[string]any)) > 0 {
		t.Fatal("忽略字段不能暴露")
	}
}
