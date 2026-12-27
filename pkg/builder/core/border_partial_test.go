package core

import (
	"strings"
	"testing"
)

// 边框三项（粗细 / 线型 / 颜色）在检查器里是三个独立字段，作者只会改其中一项。
// 这批断言钉住「只填一项也能编译」—— 施工中这里曾要求三项同时提供，
// 于是「只想改边框颜色」直接 422，用户看到的是「调颜色就报错」。

func TestBorderAcceptsPartialFields(t *testing.T) {
	cases := []struct {
		name   string
		border BorderProps
		want   string
	}{
		{"只填颜色", BorderProps{Color: "#ff0000"}, "border: var(--sky-border-width, 1px) solid #ff0000"},
		{"只填宽度", BorderProps{Width: "2px"}, "border: 2px solid currentColor"},
		{"只填线型", BorderProps{Style: "dashed"}, "border: var(--sky-border-width, 1px) dashed currentColor"},
		{"三项齐全", BorderProps{Width: "2px", Style: "dotted", Color: "#0f0"}, "border: 2px dotted #0f0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateAdvanced(&AdvancedProps{Border: tc.border}, "n1", map[string]bool{}); err != nil {
				t.Fatalf("部分字段不应报错: %v", err)
			}
			b := &CSSBuckets{}
			CompileAdvanced("n1", &AdvancedProps{Border: tc.border}, b)
			if !strings.Contains(b.String(), tc.want) {
				t.Errorf("缺少 %q\n%s", tc.want, b.String())
			}
		})
	}
}

func TestBorderStillRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name   string
		border BorderProps
	}{
		{"线型不认识", BorderProps{Style: "wavy"}},
		{"宽度含注入", BorderProps{Width: "1px; color: red"}},
		{"颜色含注入", BorderProps{Color: "red; background: url(x)"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateAdvanced(&AdvancedProps{Border: tc.border}, "n1", map[string]bool{}); err == nil {
				t.Fatal("非法值必须报错")
			}
		})
	}
}
