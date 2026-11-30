package builder

import (
	"errors"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// TestValidationLocationCarriesNodeIDAndField 校验错误必须带可定位事实：
// 节点 id、字段名与期望格式，而不是只有「顶级节点 N 的配置不合法」。
func TestValidationLocationCarriesNodeIDAndField(t *testing.T) {
	cases := []struct {
		name     string
		nodeID   string
		props    string
		field    string
		expected string
	}{
		{
			name:     "button 站内动作配外链",
			nodeID:   "btn-1",
			props:    `{"text":"Go","action":"internal","value":"https://example.test"}`,
			field:    "value",
			expected: "http(s)",
		},
		{
			name:     "button 锚点带井号",
			nodeID:   "btn-2",
			props:    `{"text":"Demo","action":"anchor","value":"#demo"}`,
			field:    "value",
			expected: "ID",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page := &Page{
				Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
				Root: []*core.Node{{
					ID: tc.nodeID, Type: "core.button", Props: json.RawMessage(tc.props),
				}},
			}
			err := ValidatePage(page)
			if err == nil {
				t.Fatal("非法配置必须校验失败")
			}
			var invalid *NodeInvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("错误应包装为 NodeInvalidError，实际 %T: %v", err, err)
			}
			nodeID, field, expected := invalid.Location()
			if nodeID != tc.nodeID {
				t.Errorf("定位节点 id 不符: got %q want %q", nodeID, tc.nodeID)
			}
			if field != tc.field {
				t.Errorf("定位字段不符: got %q want %q", field, tc.field)
			}
			if !strings.Contains(expected, tc.expected) {
				t.Errorf("期望格式不符: got %q want contains %q", expected, tc.expected)
			}
			// 对外文案不含组件内部实现细节（只给定位事实，不泄漏内部原文）。
			if strings.Contains(err.Error(), "example.test") {
				t.Errorf("对外错误不应泄漏原始输入: %v", err)
			}
		})
	}
}

// TestValidationLocationNoFieldKeepsNodeID 没有通用字段名时仍要给出节点 id。
func TestValidationLocationNoFieldKeepsNodeID(t *testing.T) {
	page := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{{
			ID: "btn-1", Type: "core.button",
			Props: json.RawMessage(`{"action":"link","value":"javascript:alert(1)"}`),
		}},
	}
	err := ValidatePage(page)
	if err == nil {
		t.Fatal("非法链接协议应校验失败")
	}
	var invalid *NodeInvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("错误应包装为 NodeInvalidError，实际 %T: %v", err, err)
	}
	if id, _, _ := invalid.Location(); id != "btn-1" {
		t.Errorf("节点 id 丢失: got %q want %q", id, "btn-1")
	}
}
