package core

import (
	json "go_wp/pkg/jsonx"
	"testing"
)

func TestResponsiveStringUnmarshalJSON(t *testing.T) {
	var fromStr ResponsiveString
	if err := json.Unmarshal([]byte(`"13px"`), &fromStr); err != nil {
		t.Fatalf("单值字符串反序列化失败: %v", err)
	}
	if fromStr.Desktop != "13px" || fromStr.Tablet != "" || fromStr.Mobile != "" {
		t.Fatalf("单值字符串应落入 Desktop: %+v", fromStr)
	}

	var fromObj ResponsiveString
	if err := json.Unmarshal([]byte(`{"desktop":"24px","tablet":"16px","mobile":"12px"}`), &fromObj); err != nil {
		t.Fatalf("三端对象反序列化失败: %v", err)
	}
	if fromObj.Desktop != "24px" || fromObj.Tablet != "16px" || fromObj.Mobile != "12px" {
		t.Fatalf("三端对象结果不符: %+v", fromObj)
	}

	fromNull := ResponsiveString{Desktop: "old"}
	if err := json.Unmarshal([]byte(`null`), &fromNull); err != nil {
		t.Fatalf("null 反序列化失败: %v", err)
	}
	if fromNull != (ResponsiveString{}) {
		t.Fatalf("null 应清零结构体: %+v", fromNull)
	}
}
