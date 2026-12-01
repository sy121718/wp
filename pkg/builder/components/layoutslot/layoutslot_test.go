package layoutslot

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func validate(t *testing.T, props string) error {
	t.Helper()
	return (&Component{}).Validate(&core.Node{ID: "slot", Type: Type, Props: json.RawMessage(props)}, map[string]bool{})
}

func TestValidateSlotIncompleteSemantics(t *testing.T) {
	cases := []struct {
		name         string
		props        string
		incomplete   bool
		wantContains string
	}{
		{name: "空槽位", props: `{}`, incomplete: true, wantContains: "尚未选择槽位"},
		{name: "合法槽位缺块", props: `{"slot":"header"}`, incomplete: true, wantContains: "尚未选择全局块"},
		{name: "未知槽位", props: `{"slot":"bogus","blockId":"b1"}`, incomplete: false, wantContains: "未知槽位"},
		{name: "块 ID 超长", props: `{"slot":"header","blockId":"` + strings.Repeat("a", 65) + `"}`, incomplete: false, wantContains: "超长"},
		{name: "非法 props 类型", props: `{"slot":[]}`, incomplete: false, wantContains: "props 反序列化失败"},
		{name: "完整配置", props: `{"slot":"footer","blockId":"b1"}`, incomplete: false},
		{name: "弹窗槽位配置", props: `{"slot":"popup","blockId":"b1"}`, incomplete: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validate(t, tc.props)
			if tc.incomplete {
				if !errors.Is(err, core.ErrIncompleteNode) {
					t.Fatalf("期望未完成错误，得到 %v", err)
				}
				if !strings.Contains(err.Error(), tc.wantContains) {
					t.Fatalf("错误文案缺少 %q: %v", tc.wantContains, err)
				}
				return
			}
			if tc.wantContains == "" {
				if err != nil {
					t.Fatalf("完整配置不应报错: %v", err)
				}
				return
			}
			if err == nil || errors.Is(err, core.ErrIncompleteNode) {
				t.Fatalf("期望普通错误，得到 %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantContains) {
				t.Fatalf("错误文案缺少 %q: %v", tc.wantContains, err)
			}
		})
	}
}

func TestValidateSlotInvalidPrecedesIncomplete(t *testing.T) {
	// 槽位为空时同时带超长 blockId：格式错误必须保持普通错误。
	err := validate(t, `{"blockId":"`+strings.Repeat("a", 65)+`"}`)
	if err == nil || errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("非法配置不得降级为未完成: %v", err)
	}
}
