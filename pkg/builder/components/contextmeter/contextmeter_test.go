package contextmeter

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestParseSegments(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		max     int
		want    []Segment
		wantErr bool
	}{
		{"空串为空段", "", 100, nil, false},
		{"逗号空白为空段", "  ", 100, nil, false},
		{"两段解析", "Chat:42,Files:20", 100, []Segment{{"Chat", 42}, {"Files", 20}}, false},
		{"标签含冒号按最后一段取", "Q&A:42", 100, []Segment{{"Q&A", 42}}, false},
		{"段前后空白与空项跳过", " Chat:42 , , Files:20 ", 100, []Segment{{"Chat", 42}, {"Files", 20}}, false},
		{"零值合法", "A:0,B:5", 100, []Segment{{"A", 0}, {"B", 5}}, false},
		{"总和等于上限", "A:60,B:40", 100, []Segment{{"A", 60}, {"B", 40}}, false},
		{"总和超过上限拒绝", "A:60,B:41", 100, nil, true},
		{"负数拒绝", "A:-1", 100, nil, true},
		{"非数字拒绝", "A:x", 100, nil, true},
		{"小数拒绝", "A:1.5", 100, nil, true},
		{"缺冒号拒绝", "Chat42", 100, nil, true},
		{"空标签拒绝", ":42", 100, nil, true},
		{"空数值拒绝", "A:", 100, nil, true},
		{"极端大数拒绝而非溢出", "A:9223372036854775807,B:1", 1000000000, nil, true},
		{"段数超限拒绝", "A:1,B:1,C:1,D:1,E:1,F:1,G:1,H:1,I:1,J:1,K:1,L:1,M:1", 1000000000, nil, true},
		{"自定义上限按该上限算", "A:150,B:50", 200, []Segment{{"A", 150}, {"B", 50}}, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSegments(tt.raw, tt.max)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseSegments(%q, %d) err=%v, wantErr=%v", tt.raw, tt.max, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("parseSegments(%q) 段数=%d, want=%d", tt.raw, len(got), len(tt.want))
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("第 %d 段=%+v, want=%+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestValidateExtra(t *testing.T) {
	cases := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空 props 合法", &Props{}, false},
		{"正常分段合法", &Props{Segments: "Chat:42,Files:20"}, false},
		{"总和等于上限合法", &Props{Segments: "A:50,B:50", Max: 100}, false},
		{"总和超过默认上限拒绝", &Props{Segments: "A:60,B:41"}, true},
		{"总和超过自定义上限拒绝", &Props{Segments: "A:60,B:41", Max: 80}, true},
		{"非法数值拒绝", &Props{Segments: "A:abc"}, true},
		{"负上限拒绝", &Props{Max: -1}, true},
		{"负段值拒绝", &Props{Segments: "A:-5"}, true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			err := validateExtra(tt.props, "n1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", tt.props, err, tt.wantErr)
			}
		})
	}
}

func TestEffectiveMax(t *testing.T) {
	if got := effectiveMax(&Props{}); got != defaultMax {
		t.Fatalf("缺省 max=%d, want=%d", got, defaultMax)
	}
	if got := effectiveMax(&Props{Max: 250}); got != 250 {
		t.Fatalf("显式 max=%d, want=250", got)
	}
}

func TestClampSegments(t *testing.T) {
	segments := []Segment{{"A", 60}, {"B", 41}, {"C", 5}}
	got := clampSegments(segments, 100)
	want := []Segment{{"A", 60}, {"B", 40}, {"C", 0}}
	if len(got) != len(want) {
		t.Fatalf("夹取后段数=%d, want=%d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("第 %d 段=%+v, want=%+v", i, got[i], want[i])
		}
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(&Props{Segments: "Chat:42,Files:20", Label: "上下文", Max: 200})
	if !v.HasLabel || v.Label != "上下文" {
		t.Fatalf("标签错误: HasLabel=%v Label=%q", v.HasLabel, v.Label)
	}
	if v.AccessibleName != "上下文：Chat 42，Files 20" {
		t.Fatalf("可访问名称=%q", v.AccessibleName)
	}
	if len(v.Segments) != 2 || v.Segments[0].Label != "Chat" || v.Segments[0].Value != "42" || v.Segments[0].Index != 1 {
		t.Fatalf("分段视图错误: %+v", v.Segments)
	}

	compact := BuildView(&Props{Segments: "A:60,B:40", Compact: true})
	if !compact.Compact {
		t.Fatal("紧凑模式未生效")
	}
	if compact.Segments[1].Value != "40" {
		t.Fatalf("分段视图异常: %+v", compact.Segments)
	}

	broken := BuildView(&Props{Segments: "bad"})
	if len(broken.Segments) != 0 {
		t.Fatalf("非法配置应视图为空, got=%+v", broken.Segments)
	}
	if broken.HasLabel {
		t.Fatal("空标题不应标记 HasLabel")
	}
}

func TestCompileCSS(t *testing.T) {
	cases := []struct {
		name  string
		props *Props
		wants []string
		not   []string
	}{
		{
			name:  "两段循环配色与宽度",
			props: &Props{Segments: "Chat:42,Files:20", Max: 100},
			wants: []string{
				".sky-c-n1 .sky-cm-seg[data-index=\"1\"]", "width: 42%", "background: var(--sky-c-primary, #2563eb)",
				".sky-c-n1 .sky-cm-seg[data-index=\"2\"]", "width: 20%", "background: var(--sky-c-success, #059669)",
			},
		},
		{
			name:  "五色之后从头循环",
			props: &Props{Segments: "A:10,B:10,C:10,D:10,E:10,F:10", Max: 100},
			wants: []string{
				"background: var(--sky-c-warning, #f59e0b)",
				"background: var(--sky-c-danger, #dc2626)",
				"background: var(--sky-c-info, #2563eb)",
				".sky-c-n1 .sky-cm-seg[data-index=\"6\"]",
			},
		},
		{
			name:  "自定义上限按比例算宽度",
			props: &Props{Segments: "A:40", Max: 200},
			wants: []string{"width: 20%"},
		},
		{
			name:  "紧凑模式隐藏标签",
			props: &Props{Segments: "A:10", Compact: true},
			wants: []string{"display: none"},
		},
		{
			name:  "非紧凑模式保留标签",
			props: &Props{Segments: "A:10"},
			wants: []string{".sky-c-n1 .sky-cm-label {", ".sky-c-n1 .sky-cm-legend {"},
			not:   []string{"display: none"},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			b := &core.CSSBuckets{}
			compileCSS("n1", tt.props, b)
			css := b.String()
			for _, want := range tt.wants {
				if !strings.Contains(css, want) {
					t.Errorf("CSS 缺少 %q\n%s", want, css)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(css, n) {
					t.Errorf("CSS 不应包含 %q\n%s", n, css)
				}
			}
		})
	}
}
