package statcard

import (
	"bytes"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestValidateExtra(t *testing.T) {
	cases := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空配置拒绝", &Props{}, true},
		{"标准指标卡合法", &Props{Label: "营收", Value: "12,400", Delta: "+8%", DeltaTone: DeltaUp, Sparkline: "10,12,15,18"}, false},
		{"非法趋势方向拒绝", &Props{Label: "营收", Value: "100", DeltaTone: "sideways"}, true},
		{"非法语义色板拒绝", &Props{Label: "营收", Value: "100", Palette: "neon"}, true},
		{"趋势点数不足 2 拒绝", &Props{Label: "营收", Value: "100", Sparkline: "10"}, true},
		{"趋势含非数字拒绝", &Props{Label: "营收", Value: "100", Sparkline: "10,abc"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateExtra(tc.props, "s1")
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateExtra err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestBuildViewAndSparklineDeterminism(t *testing.T) {
	p := &Props{
		Label:     "月活",
		Value:     "24,800",
		Prefix:    "$",
		Suffix:    "USD",
		Delta:     "+12%",
		DeltaTone: DeltaUp,
		Sparkline: "10, 20, 15, 30",
	}
	v1 := buildViewForNode(p, "n1")
	v2 := buildViewForNode(p, "n1")
	if !v1.HasSpark || v1.SparkLine == "" || v1.SparkArea == "" {
		t.Fatalf("未生成 SVG 折线几何数据: %+v", v1)
	}
	if v1 != v2 {
		t.Fatalf("同一输入两次构建视图不一致:\nv1=%+v\nv2=%+v", v1, v2)
	}

	b1, b2 := &core.CSSBuckets{}, &core.CSSBuckets{}
	compileCSS("n1", &Props{Label: "月活", Value: "10", Variant: VariantSoft, Palette: core.PaletteSuccess}, b1)
	compileCSS("n1", &Props{Label: "月活", Value: "10", Variant: VariantSoft, Palette: core.PaletteSuccess}, b2)
	if !bytes.Equal([]byte(b1.String()), []byte(b2.String())) {
		t.Fatal("compileCSS 结果不确定")
	}
	if !strings.Contains(b1.String(), "var(--sky-c-success, #16a34a)") {
		t.Errorf("未应用 success 语义色板:\n%s", b1.String())
	}
}
