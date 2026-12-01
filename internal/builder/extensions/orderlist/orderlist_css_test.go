package orderlist

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestOrderListCSSOverrides(t *testing.T) {
	var b core.CSSBuckets
	CompileCSS("ol", &Props{
		Color:       "#1d4ed8",
		CardBg:      "#f8fafc",
		BorderColor: "#cbd5e1",
		Radius:      "16px",
		BtnRadius:   "999px",
	}, &b)
	out := b.String()
	for _, want := range []string{"#1d4ed8", "#f8fafc", "#cbd5e1", "16px", "999px"} {
		if !strings.Contains(out, want) {
			t.Fatalf("订单列表自定义样式缺少 %q:\n%s", want, out)
		}
	}
}
