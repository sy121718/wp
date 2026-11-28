package counter

import (
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

func validateNode(t *testing.T, p *Props) error {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("props 序列化失败: %v", err)
	}
	node := &core.Node{ID: "n1", Type: Type, Name: "计数器", Props: raw}
	return (&Component{}).Validate(node, map[string]bool{})
}

// 整数模式（小数位 0）最终用 CSS counter(<integer>) 显示，非整数入参只会被
// strconv 'f',0 静默取整：编辑器显示 4.5、发布页显示 5，两处不一致且无人知道
// 为什么。整数模式对非整数入参必须给可行动的校验错误。
func TestValidateIntegerModeRejectsFraction(t *testing.T) {
	tests := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"整数模式起始值带小数", &Props{Start: 4.5, End: 100}, true},
		{"整数模式结束值带小数", &Props{Start: 0, End: 99.5}, true},
		{"整数模式整数入参", &Props{Start: 4, End: 100}, false},
		{"小数位模式允许小数", &Props{Start: 4.5, End: 99.5, Decimals: 2}, false},
		{"缺省零值", &Props{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateNode(t, tt.props)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v, wantErr=%v", err, tt.wantErr)
			}
			if !tt.wantErr {
				return
			}
			msg := err.Error()
			if !strings.Contains(msg, "整数模式") || !strings.Contains(msg, "小数位") {
				t.Errorf("错误文案要指出模式与改法，got: %s", msg)
			}
			if !strings.Contains(msg, "4.5") && !strings.Contains(msg, "99.5") {
				t.Errorf("错误文案要带出实际取值，got: %s", msg)
			}
		})
	}
}
