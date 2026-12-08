package fxservice

import "testing"

// defaultQuoteFor 是「不能自己对自己报价」这条规则的唯一实现：
// 主币种是 USD 时默认对照币必须是 EUR，否则汇率恒为 1，同步与手工录入都失去意义。
func TestDefaultQuoteForNeverEqualsBase(t *testing.T) {
	cases := []struct {
		base string
		want string
	}{
		{"USD", "EUR"},
		{"usd", "EUR"},
		{" USD ", "EUR"},
		{"CNY", "USD"},
		{"EUR", "USD"},
		{"", "USD"},
	}
	for _, tc := range cases {
		if got := defaultQuoteFor(tc.base); got != tc.want {
			t.Errorf("defaultQuoteFor(%q) = %q，期望 %q", tc.base, got, tc.want)
		}
		if got := defaultQuoteFor(tc.base); got == tc.base {
			t.Errorf("defaultQuoteFor(%q) 返回了基准币本身", tc.base)
		}
	}
}
