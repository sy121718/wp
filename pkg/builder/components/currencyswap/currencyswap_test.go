package currencyswap

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"fromCurrency":"CNY"}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺币种应报未完成")
	}
}

func TestBuildViewUpper(t *testing.T) {
	v := BuildView(parseProps(t, `{"fromCurrency":"cny","toCurrency":"usd","fromAmount":"100"}`))
	if v.FromCurrency != "CNY" || v.ToCurrency != "USD" {
		t.Errorf("币种应转大写，实际 %q / %q", v.FromCurrency, v.ToCurrency)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("c", parseProps(t, `{"fromCurrency":"CNY","toCurrency":"USD"}`), &b)
	css := b.String()
	for _, want := range []string{"sky-cs-block", "sky-cs-swap", "rotate(180deg)", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}

func TestEnhanceRegistered(t *testing.T) {
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, f := range b.Feats {
			if f == "data-currency-swap" {
				return
			}
		}
	}
	t.Error("缺少 data-currency-swap 增强特征")
}
