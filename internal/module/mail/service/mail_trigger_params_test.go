package mailservice

import "testing"

// TestTriggerParamsMatchSegmentID 覆盖 segment_id 在 JSON 里的两种形态：
// 数字（jsonb 读出 float64）与字符串，事件侧都是 uint64。
func TestTriggerParamsMatchSegmentID(t *testing.T) {
	cases := []struct {
		name   string
		params map[string]any
		extra  map[string]any
		want   bool
	}{
		{"数字匹配", map[string]any{"segment_id": float64(42)}, map[string]any{"segment_id": uint64(42)}, true},
		{"数字不匹配", map[string]any{"segment_id": float64(42)}, map[string]any{"segment_id": uint64(7)}, false},
		{"字符串匹配", map[string]any{"segment_id": "42"}, map[string]any{"segment_id": uint64(42)}, true},
		{"字符串不匹配", map[string]any{"segment_id": "42"}, map[string]any{"segment_id": uint64(7)}, false},
		{"int 形态", map[string]any{"segment_id": 42}, map[string]any{"segment_id": 42}, true},
		{"空参数放行", map[string]any{}, map[string]any{"segment_id": uint64(42)}, true},
		{"标签参数仍生效", map[string]any{"tag": "vip"}, map[string]any{"tag": "vip"}, true},
		{"标签参数不匹配", map[string]any{"tag": "vip"}, map[string]any{"tag": "normal"}, false},
	}
	for _, c := range cases {
		if got := triggerParamsMatch(c.params, c.extra); got != c.want {
			t.Errorf("%s: triggerParamsMatch(%v,%v)=%v want %v", c.name, c.params, c.extra, got, c.want)
		}
	}
}
