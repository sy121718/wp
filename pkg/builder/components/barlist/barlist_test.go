package barlist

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
		{"空列表拒绝", &Props{}, true},
		{"负数数值拒绝", &Props{Items: []Item{{Label: "a", Value: -1}}}, true},
		{"非法链接拒绝", &Props{Items: []Item{{Label: "a", Value: 10, Href: "javascript:alert(1)"}}}, true},
		{"非法模式拒绝", &Props{Mode: "pie", Items: []Item{{Label: "a", Value: 10}}}, true},
		{"合法条形排行", &Props{Mode: ModeBars, ShowPercent: true, Items: []Item{{Label: "搜索", Value: 60}, {Label: "直接", Value: 40}}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateExtra(tc.props, "b1")
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateExtra err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestBuildViewAndCSSDeterminism(t *testing.T) {
	p := &Props{
		Title:       "渠道占比",
		Mode:        ModeBars,
		ShowPercent: true,
		Palette:     core.PalettePrimary,
		Items: []Item{
			{Label: "自然搜索", Value: 60, Href: "/search"},
			{Label: "外部推荐", Value: 40, DisplayValue: "40 次"},
		},
	}
	v := buildViewWithLink(p, func(s string) string { return "https://site.test" + s })
	if len(v.Items) != 2 || v.Items[0].PercentText != "60.0%" || v.Items[0].Href != "https://site.test/search" || v.Items[1].ValueText != "40 次" {
		t.Fatalf("BuildView 结果异常: %+v", v)
	}

	b1, b2 := &core.CSSBuckets{}, &core.CSSBuckets{}
	compileCSS("b1", p, b1)
	compileCSS("b1", p, b2)
	if !bytes.Equal([]byte(b1.String()), []byte(b2.String())) {
		t.Fatal("bars compileCSS 不确定")
	}
	if !strings.Contains(b1.String(), "width: 100.0%;") || !strings.Contains(b1.String(), "width: 66.7%;") {
		t.Errorf("bars 宽度比例异常:\n%s", b1.String())
	}

	seg := &Props{
		Mode: ModeSegment,
		Items: []Item{
			{Label: "A", Value: 30},
			{Label: "B", Value: 70},
		},
	}
	bs := &core.CSSBuckets{}
	compileCSS("b2", seg, bs)
	cssSeg := bs.String()
	for _, want := range []string{"width: 30.0%;", "width: 70.0%;", "var(--sky-c-accent, #38bdf8)"} {
		if !strings.Contains(cssSeg, want) {
			t.Errorf("segment CSS 缺少 %q:\n%s", want, cssSeg)
		}
	}
}
