package blockservice

import (
	"strings"
	"testing"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestValidateDocumentAcceptsComponentInterface(t *testing.T) {
	raw := json.RawMessage(`{
		"settings":{"layout":{"mode":"full"}},
		"componentInterface":{
			"props":[
				{"name":"headingText","type":"text","nodeId":"hd","field":"text","default":"默认标题"},
				{"name":"show","type":"visibility","nodeId":"hd","default":"true"}
			],
			"variants":[{"key":"dark","label":"深色","params":{"headingText":"深色标题"}}],
			"slots":[{"name":"default"}]
		},
		"root":[{"id":"hd","type":"core.heading","props":{"text":"默认标题","tag":"h2"}}]
	}`)
	out, err := validateDocument(raw)
	if err != nil {
		t.Fatalf("validateDocument 应接纳 ComponentInterface: %v", err)
	}
	if !strings.Contains(string(out), `"componentInterface"`) {
		t.Fatalf("保存后的文档应保留顶层 componentInterface 字段: %s", out)
	}
	page, err := builder.ParsePage(out)
	if err != nil {
		t.Fatal(err)
	}
	iface, cleaned, err := core.ExtractComponentInterface(page.Root)
	if err != nil {
		t.Fatal(err)
	}
	if iface == nil || len(iface.Props) != 2 || len(iface.Variants) != 1 || len(iface.Slots) != 1 {
		t.Fatalf("root 内承载节点的接口定义应可读回: %+v", iface)
	}
	if len(cleaned) != 1 || cleaned[0].ID != "hd" {
		t.Fatalf("承载节点剔除后应只剩业务节点: %#v", cleaned)
	}
	// 二次保存幂等：不会叠加多个承载节点。
	out2, err := validateDocument(out)
	if err != nil {
		t.Fatalf("二次保存应通过: %v", err)
	}
	page2, _ := builder.ParsePage(out2)
	if _, cleaned2, err := core.ExtractComponentInterface(page2.Root); err != nil || len(cleaned2) != 1 {
		t.Fatalf("二次保存后节点数异常: cleaned=%d err=%v", len(cleaned2), err)
	}
}

func TestValidateDocumentRejectsBadComponentInterface(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{
			name: "指向不存在的节点",
			raw:  `{"settings":{"layout":{"mode":"full"}},"componentInterface":{"props":[{"name":"t","type":"text","nodeId":"ghost","field":"text"}]},"root":[{"id":"hd","type":"core.heading","props":{"text":"x","tag":"h2"}}]}`,
		},
		{
			name: "不支持的属性类型",
			raw:  `{"settings":{"layout":{"mode":"full"}},"componentInterface":{"props":[{"name":"t","type":"color","nodeId":"hd","field":"text"}]},"root":[{"id":"hd","type":"core.heading","props":{"text":"x","tag":"h2"}}]}`,
		},
		{
			name: "变体引用未暴露属性",
			raw:  `{"settings":{"layout":{"mode":"full"}},"componentInterface":{"props":[{"name":"t","type":"text","nodeId":"hd","field":"text"}],"variants":[{"key":"dark","params":{"missing":"x"}}]},"root":[{"id":"hd","type":"core.heading","props":{"text":"x","tag":"h2"}}]}`,
		},
		{
			name: "顶层与承载节点定义不一致",
			raw:  `{"settings":{"layout":{"mode":"full"}},"componentInterface":{"props":[{"name":"t","type":"text","nodeId":"hd","field":"text"}]},"root":[{"id":"__i","type":"core.slot","props":{"name":"__component-interface","interface":{"props":[{"name":"t","type":"text","nodeId":"hd","field":"title"}]}}},{"id":"hd","type":"core.heading","props":{"text":"x","tag":"h2"}}]}`,
		},
	}
	for _, tc := range cases {
		if _, err := validateDocument(json.RawMessage(tc.raw)); err == nil {
			t.Errorf("%s: 应拒绝非法文档", tc.name)
		}
	}
}
