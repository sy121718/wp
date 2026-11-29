package numberstepper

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

func TestValidateRange(t *testing.T) {
	c := &Component{}
	cases := []struct{ name, raw, want string }{
		{"最大小于最小", `{"value":1,"min":10,"max":5}`, "必须大于最小值"},
		{"值超上界", `{"value":50,"min":0,"max":10}`, "超出范围"},
		{"值超下界", `{"value":-5,"min":0,"max":10}`, "超出范围"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(tc.raw)}, map[string]bool{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("期望含 %q，实际 %v", tc.want, err)
			}
		})
	}
}

func TestWidthClamp(t *testing.T) {
	for in, want := range map[int]int{0: 140, 50: 90, 200: 200, 999: 400} {
		if got := widthOf(&Props{Width: in}); got != want {
			t.Errorf("width=%d → %d, want %d", in, got, want)
		}
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(parseProps(t, `{"value":3,"min":1,"max":10,"step":2,"name":"qty"}`))
	if v.Value != "3" || v.Min != "1" || v.Max != "10" || v.Step != "2" || v.Name != "qty" {
		t.Errorf("View 不符: %+v", v)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("n", parseProps(t, `{"value":1,"width":160}`), &b)
	css := b.String()
	for _, want := range []string{
		"width: min(100%, 160px)",
		".sky-c-n .sky-numstep-btn",
		"sky-ns-bump",
		"var(--sky-c-primary, #2563eb)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}
}

func TestEnhanceRegistered(t *testing.T) {
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, f := range b.Feats {
			if f == "data-number-stepper" {
				return
			}
		}
	}
	t.Error("增强脚本应以 data-number-stepper 为触发特征")
}
