package datalist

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
		{"缺标签项拒绝", &Props{Items: []Item{{Text: "v"}}}, true},
		{"非法布局拒绝", &Props{Items: []Item{{Label: "a", Text: "1"}}, Layout: "radial"}, true},
		{"网格列数超限拒绝", &Props{Items: []Item{{Label: "a", Text: "1"}}, Layout: LayoutGrid, Columns: 8}, true},
		{"合法网格配置", &Props{Title: "规格", Layout: LayoutGrid, Columns: 3, Items: []Item{{Label: "重量", Text: "180g", Highlight: true}}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateExtra(tc.props, "d1")
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateExtra err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestBuildViewAndCSSDeterminism(t *testing.T) {
	p := &Props{
		Title:    "技术参数",
		Layout:   LayoutGrid,
		Columns:  3,
		Dividers: true,
		Striped:  true,
		Palette:  core.PaletteAccent,
		Items: []Item{
			{Label: "处理器", Text: "M4", Note: "10 核", Highlight: true},
			{Label: "内存", Text: "32GB"},
		},
	}
	v1 := BuildView(p)
	if !v1.HasTitle || len(v1.Items) != 2 || !v1.Items[0].HasNote || !v1.Items[0].Highlight {
		t.Fatalf("BuildView 结果异常: %+v", v1)
	}

	b1, b2 := &core.CSSBuckets{}, &core.CSSBuckets{}
	compileCSS("d1", p, b1)
	compileCSS("d1", p, b2)
	if !bytes.Equal([]byte(b1.String()), []byte(b2.String())) {
		t.Fatal("compileCSS 不确定")
	}
	css := b1.String()
	for _, want := range []string{
		"grid-template-columns: repeat(3, minmax(0, 1fr))",
		"var(--sky-c-accent, #38bdf8)",
		".sky-datalist-item:nth-child(even)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q:\n%s", want, css)
		}
	}
}
