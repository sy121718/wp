package l10nhttp

import "testing"

// TestWithAvailableLangsDedupesAndFills：翻译中心的语种下拉不能出现两个默认语言，
// 也不能只剩一种语言（只剩一种时整页没有可译目标）。
func TestWithAvailableLangsDedupesAndFills(t *testing.T) {
	cases := []struct {
		name string
		out  []string
		want []string
	}{
		{
			name: "只有默认语言时补上可用语言",
			out:  []string{"zh-CN"},
			want: []string{"zh-CN", "en-US"},
		},
		{
			name: "工程已给出第二语言时原样保留",
			out:  []string{"zh-CN", "ja"},
			want: []string{"zh-CN", "ja"},
		},
		{
			name: "工程给的语言与默认语言重复时不重复追加",
			out:  []string{"zh-CN"},
			want: []string{"zh-CN", "en-US"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			seen := map[string]bool{}
			for _, lang := range tc.out {
				seen[lang] = true
			}
			got := withAvailableLangs(append([]string{}, tc.out...), seen)
			if len(got) != len(tc.want) {
				t.Fatalf("语言数不对：got=%v want=%v", got, tc.want)
			}
			unique := map[string]bool{}
			for i, lang := range got {
				if lang != tc.want[i] {
					t.Fatalf("第 %d 个语言不对：got=%v want=%v", i, got, tc.want)
				}
				if unique[lang] {
					t.Fatalf("语言重复：%v", got)
				}
				unique[lang] = true
			}
			if len(got) < 2 {
				t.Fatalf("至少要有两种语言可选：%v", got)
			}
		})
	}
}
