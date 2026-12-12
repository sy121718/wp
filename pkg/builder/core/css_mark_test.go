package core

import (
	"strings"
	"testing"
)

// TestCSSRulesSinceReplaysByteEqual 校验 Mark→RulesSince→AddRule 往返产出一致的 CSS。
func TestCSSRulesSinceReplaysByteEqual(t *testing.T) {
	cases := []struct {
		name string
		add  func(b *CSSBuckets)
	}{
		{
			name: "三种断点与悬停激活",
			add: func(b *CSSBuckets) {
				b.Add(BreakpointDesktop, ".a", []string{"color: red", "margin: 0"})
				b.AddHover(".a:hover", []string{"color: blue"})
				b.AddActive(".a:active", []string{"color: green"})
				b.Add(BreakpointTablet, ".a", []string{"padding: 8px"})
				b.Add(BreakpointMobile, ".a", []string{"padding: 4px"})
			},
		},
		{
			name: "容器查询与顶层规则",
			add: func(b *CSSBuckets) {
				b.AddContainer("(min-width: 40rem)", ".b", []string{"display: grid"})
				b.AddThemeQuery("card", "--sky-c-surface", "#fff", ".b", []string{"background: var(--sky-c-surface)"})
				b.AddKeyframes("spin", "@keyframes spin {\n  from { transform: rotate(0); }\n}")
				b.AddPropertyDecls("--x", []string{"syntax: \"<length>\"", "inherits: false"})
			},
		},
		{
			name: "重置与节点覆写三层回放",
			add: func(b *CSSBuckets) {
				b.AddReset(BreakpointDesktop, "body", []string{"margin: 0"})
				b.Add(BreakpointDesktop, ".d", []string{"padding: 0"})
				b.AddLocal(BreakpointDesktop, ".d", []string{"padding: 16px"})
				b.AddLocalHover(".d:hover", []string{"opacity: 0.9"})
				b.AddLocalActive(".d:active", []string{"transform: scale(0.98)"})
			},
		},
		{
			name: "重复规则只入桶一次",
			add: func(b *CSSBuckets) {
				b.Add(BreakpointDesktop, ".c", []string{"color: red"})
				b.Add(BreakpointDesktop, ".c", []string{"color: red"})
				b.AddHover(".c:hover", []string{"opacity: 0.8"})
				b.AddHover(".c:hover", []string{"opacity: 0.8"})
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := NewCSSBuckets()
			mark := src.Mark()
			tc.add(src)
			rules := src.RulesSince(mark)
			if len(rules) == 0 {
				t.Fatal("RulesSince 未捕获任何规则")
			}

			replay := NewCSSBuckets()
			for _, rule := range rules {
				replay.AddRule(rule)
			}
			if got, want := replay.String(), src.String(); got != want {
				t.Fatalf("回放后 CSS 不一致：\n原=%q\n回放=%q", want, got)
			}
			if got, want := replay.LayeredCSS(), src.LayeredCSS(); got != want {
				t.Fatalf("回放后 LayeredCSS 不一致：\n原=%q\n回放=%q", want, got)
			}
			if got, want := replay.ContainerQueryCSS(), src.ContainerQueryCSS(); got != want {
				t.Fatalf("回放后容器查询不一致：\n原=%q\n回放=%q", want, got)
			}
			if got, want := replay.TopLevelCSS(), src.TopLevelCSS(); got != want {
				t.Fatalf("回放后顶层规则不一致：\n原=%q\n回放=%q", want, got)
			}

			// 第二次回放同一批规则必须全部被去重。
			before := replay.String()
			for _, rule := range rules {
				if replay.AddRule(rule) {
					t.Fatalf("重复回放写入了一次规则：%s", rule.Rule)
				}
			}
			if replay.String() != before {
				t.Fatal("重复回放改变了 CSS 内容")
			}
		})
	}
}

// TestCSSRulesSinceOnlyNewRules 校验 Mark 只截取标记之后的新增规则。
func TestCSSRulesSinceOnlyNewRules(t *testing.T) {
	b := NewCSSBuckets()
	b.Add(BreakpointDesktop, ".keep", []string{"color: red"})
	mark := b.Mark()
	b.Add(BreakpointDesktop, ".new", []string{"color: blue"})

	rules := b.RulesSince(mark)
	if len(rules) != 1 {
		t.Fatalf("应只捕获 1 条新增规则，实际 %d：%+v", len(rules), rules)
	}
	if !strings.Contains(rules[0].Rule, ".new") {
		t.Fatalf("捕获到错误规则：%q", rules[0].Rule)
	}
}

// TestCSSRulesSinceKeyframesReplay 校验自定义 keyframes 按名字回放。
func TestCSSRulesSinceKeyframesReplay(t *testing.T) {
	src := NewCSSBuckets()
	mark := src.Mark()
	frames := "@keyframes fade {\n  from { opacity: 0; }\n}"
	src.AddKeyframes("fade", frames)

	rules := src.RulesSince(mark)
	if len(rules) != 1 || rules[0].Kind != CSSKindKeyframes || rules[0].Name != "fade" {
		t.Fatalf("keyframes 未按名字捕获：%+v", rules)
	}

	dst := NewCSSBuckets()
	if !dst.AddRule(rules[0]) {
		t.Fatal("首次回放 keyframes 应写入")
	}
	if dst.AddRule(rules[0]) {
		t.Fatal("同名 keyframes 第二次回放应被去重")
	}
}

// TestFeatureSetOrderedMark 校验特征事实按登记顺序截取与回放。
func TestFeatureSetOrderedMark(t *testing.T) {
	src := NewFeatureSet()
	src.UseAttr("data-write")
	mark := src.Mark()
	src.UseAttr("data-site-cart")
	src.UseClass("has-cart")

	entries := src.EntriesSince(mark)
	if len(entries) != 2 {
		t.Fatalf("应捕获 2 条特征事实，实际 %d：%+v", len(entries), entries)
	}
	if entries[0].Kind != "attr" || entries[0].Name != "data-site-cart" {
		t.Fatalf("第一条特征事实不符：%+v", entries[0])
	}
	if entries[1].Kind != "class" || entries[1].Name != "has-cart" {
		t.Fatalf("第二条特征事实不符：%+v", entries[1])
	}

	dst := NewFeatureSet()
	for _, entry := range entries {
		dst.AddEntry(entry)
	}
	if _, ok := dst.Attrs()["data-site-cart"]; !ok {
		t.Fatal("回放后缺少 data-site-cart")
	}
	if _, ok := dst.Classes()["has-cart"]; !ok {
		t.Fatal("回放后缺少 has-cart")
	}
	if dst.AddEntry(entries[0]) {
		t.Fatal("重复回放应被去重")
	}
}
