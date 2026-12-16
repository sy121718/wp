package userforms

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestUserFormsCSSOverrides(t *testing.T) {
	var b core.CSSBuckets
	CompileCSS("uf", &Props{
		Color:       "#0f766e",
		MaxWidth:    "520px",
		CardBg:      "#f8fafc",
		BorderColor: "#cbd5e1",
		Radius:      "16px",
		BtnColor:    "#fefce8",
	}, &b)
	out := b.String()
	for _, want := range []string{"#0f766e", "520px", "#f8fafc", "#cbd5e1", "16px", "#fefce8"} {
		if !strings.Contains(out, want) {
			t.Fatalf("账号中心自定义样式缺少 %q:\n%s", want, out)
		}
	}
}
