package rangeslider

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

func TestBuildViewPct(t *testing.T) {
	v := BuildView(parseProps(t, `{"min":0,"max":1000,"low":200,"high":800}`))
	if v.LowPct != "20%" || v.HighPct != "80%" {
		t.Errorf("百分比位置不符: low=%s high=%s", v.LowPct, v.HighPct)
	}
}

func TestValidateRange(t *testing.T) {
	c := &Component{}
	cases := []struct{ name, raw string }{
		{"最大小于最小", `{"min":10,"max":5,"low":6,"high":8}`},
		{"下限越界", `{"min":0,"max":100,"low":-1,"high":50}`},
		{"下限大于上限", `{"min":0,"max":100,"low":80,"high":20}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(tc.raw)}, map[string]bool{}); err == nil {
				t.Errorf("应报错: %s", tc.name)
			}
		})
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("r", parseProps(t, `{"min":0,"max":100,"low":20,"high":80}`), &b)
	css := b.String()
	for _, want := range []string{"--sky-range-low", "sky-range-input", "var(--sky-c-primary, #2563eb)", "sky-range-bubble"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}

func TestEnhanceRegistered(t *testing.T) {
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, f := range b.Feats {
			if f == "data-range-slider" {
				return
			}
		}
	}
	t.Error("缺少 data-range-slider 增强特征")
}
