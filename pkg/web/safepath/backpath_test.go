package safepath

import "testing"

func TestWithParams(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		params map[string]string
		want   string
	}{
		{"nil 参数保持原样", "/admin/orders", nil, "/admin/orders"},
		{"空 map 保持原样", "/admin/orders", map[string]string{}, "/admin/orders"},
		{"空值丢弃", "/admin/orders", map[string]string{"project": ""}, "/admin/orders"},
		{"全空白值丢弃", "/admin/orders", map[string]string{"project": "  "}, "/admin/orders"},
		{"单参数", "/admin/orders", map[string]string{"project": "p1"}, "/admin/orders?project=p1"},
		{"键有序", "/admin/orders", map[string]string{"b": "2", "a": "1"}, "/admin/orders?a=1&b=2"},
		{"空格编码成 +", "/admin/orders", map[string]string{"q": "a b"}, "/admin/orders?q=a+b"},
		{"值里的分隔符转义", "/admin/orders", map[string]string{"q": "a&b=c"}, "/admin/orders?q=a%26b%3Dc"},

		{"保留输入值首尾空格", "/admin/orders", map[string]string{"q": " a "}, "/admin/orders?q=+a+"},
		{"path 自带 query 时按字符串拼（既有行为）", "/admin/orders?filter=1", map[string]string{"project": "p1"}, "/admin/orders?filter=1?project=p1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := WithParams(tc.path, tc.params); got != tc.want {
				t.Errorf("WithParams(%q, %v) = %q，应为 %q", tc.path, tc.params, got, tc.want)
			}
		})
	}
}
