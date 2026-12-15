package core

import (
	"strings"
	"testing"
)

func TestMergeScopeSiblingsNaked(t *testing.T) {
	in := []string{
		".sky-c-a {\n  color: red;\n}",
		".sky-c-b {\n  color: red;\n}",
		".sky-c-c {\n  color: red;\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 1 {
		t.Fatalf("同族相邻规则应合并成 1 条，got %d 条：%v", len(got), got)
	}
	want := ".sky-c-a, .sky-c-b, .sky-c-c {\n  color: red;\n}"
	if got[0] != want {
		t.Errorf("合并结果\n got: %q\nwant: %q", got[0], want)
	}
}

func TestMergeScopeSiblingsDeclarationDiffers(t *testing.T) {
	in := []string{
		".sky-c-a {\n  color: red;\n}",
		".sky-c-b {\n  color: blue;\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 2 {
		t.Fatalf("声明不同不能合并，got %d 条：%v", len(got), got)
	}
}

func TestMergeScopeSiblingsNotAdjacent(t *testing.T) {
	// 中间夹着与本节点无关的规则时仍可合并：把后者并进首次出现的那条，
	// 两条同族规则之间没有任何针对 b 的声明，层叠结果不变。
	in := []string{
		".sky-c-a .x {\n  color: red;\n}",
		".sky-c-c .y {\n  color: blue;\n}",
		".sky-c-b .x {\n  color: red;\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 2 {
		t.Fatalf("不相邻同族规则应合并，got %d 条：%v", len(got), got)
	}
	if !strings.HasPrefix(got[0], ".sky-c-a .x, .sky-c-b .x {") {
		t.Errorf("合并组不对：%q", got[0])
	}
	if got[1] != ".sky-c-c .y {\n  color: blue;\n}" {
		t.Errorf("别的节点规则被改动：%q", got[1])
	}
}

func TestMergeScopeSiblingsKeepsLaterOverride(t *testing.T) {
	// 层叠安全：b 的两条规则之间若已产出「同节点 + 同选择器」的声明，
	// 把后一条提前并进 a 的组会改变 b 的最终颜色，必须放弃合并。
	in := []string{
		".sky-c-a {\n  color: red;\n}",
		".sky-c-b {\n  color: blue;\n}",
		".sky-c-b {\n  color: red;\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 3 {
		t.Fatalf("会改变层叠结果的规则不能合并，got %d 条：%v", len(got), got)
	}
	if got[2] != ".sky-c-b {\n  color: red;\n}" {
		t.Errorf("覆盖规则被改动：%q", got[2])
	}
}

func TestMergeScopeSiblingsInterleaved(t *testing.T) {
	in := []string{
		".sky-c-a .x {\n  color: red;\n}",
		".sky-c-b .x {\n  color: red;\n}",
		".sky-c-a .y {\n  color: blue;\n}",
		".sky-c-b .y {\n  color: blue;\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 2 {
		t.Fatalf("应合并成 2 组，got %d 条：%v", len(got), got)
	}
	if !strings.HasPrefix(got[0], ".sky-c-a .x, .sky-c-b .x {") {
		t.Errorf("第 1 组选择器不对：%q", got[0])
	}
	if !strings.HasPrefix(got[1], ".sky-c-a .y, .sky-c-b .y {") {
		t.Errorf("第 2 组选择器不对：%q", got[1])
	}
}

func TestMergeScopeSiblingsMultipleScopesPerSelector(t *testing.T) {
	in := []string{
		".sky-c-a .inner .sky-c-a {\n  color: red;\n}",
		".sky-c-b .inner .sky-c-b {\n  color: red;\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 1 {
		t.Fatalf("应合并成 1 条，got %d 条：%v", len(got), got)
	}
	want := ".sky-c-a .inner .sky-c-a, .sky-c-b .inner .sky-c-b {\n  color: red;\n}"
	if got[0] != want {
		t.Errorf("合并结果\n got: %q\nwant: %q", got[0], want)
	}
}

func TestMergeScopeSiblingsWrappedSameShell(t *testing.T) {
	rule := " {\n  .sky-c-a:hover {\n  color: red;\n\n}\n}"
	in := []string{
		"@media (hover: hover)" + rule,
		"@media (hover: hover)" + strings.Replace(rule, ".sky-c-a", ".sky-c-b", 1),
	}
	got := mergeScopeSiblings(in)
	if len(got) != 1 {
		t.Fatalf("同外壳相邻规则应合并成 1 条，got %d 条：%v", len(got), got)
	}
	if !strings.HasPrefix(got[0], "@media (hover: hover) {\n  .sky-c-a:hover, .sky-c-b:hover {") {
		t.Errorf("外壳内的选择器没有并列：%q", got[0])
	}
	if !strings.HasSuffix(got[0], "\n}") {
		t.Errorf("外壳没有闭合：%q", got[0])
	}
}

func TestMergeScopeSiblingsWrappedShellDiffers(t *testing.T) {
	body := " {\n  .sky-x {\n  color: red;\n\n}\n}"
	in := []string{
		"@media (hover: hover)" + body,
		"@media (hover: none)" + strings.Replace(body, ".sky-x", ".sky-y", 1),
	}
	got := mergeScopeSiblings(in)
	if len(got) != 2 {
		t.Fatalf("外壳不同不能合并，got %d 条：%v", len(got), got)
	}
}

func TestMergeScopeSiblingsKeyframesUntouched(t *testing.T) {
	in := []string{
		"@keyframes sky-a {\n  from { opacity: 0 }\n}",
		"@keyframes sky-b {\n  from { opacity: 0 }\n}",
		"@property --sky-x {\n  syntax: '<color>';\n}",
		"@property --sky-y {\n  syntax: '<color>';\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 4 {
		t.Fatalf("顶层注册规则不能合并，got %d 条：%v", len(got), got)
	}
	for i := range in {
		if got[i] != in[i] {
			t.Errorf("第 %d 条被改动：%q", i, got[i])
		}
	}
}

func TestMergeScopeSiblingsNonScopedRulesUntouched(t *testing.T) {
	in := []string{
		".sky-c-a .x {\n  color: red;\n}",
		".sky-c-b .y {\n  color: red;\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 2 {
		t.Fatalf("选择器结构不同不能合并，got %d 条：%v", len(got), got)
	}
}

func TestMergeScopeSiblingsBlocksSharedScope(t *testing.T) {
	// 同一节点内跨过它自己的另一条规则时，提前合并可能改变层叠，一律不合并。
	in := []string{
		".sky-c-a .x {\n  color: red;\n}",
		".sky-c-a .y {\n  color: blue;\n}",
		".sky-c-a .x {\n  color: red;\n}",
	}
	if got := mergeScopeSiblings(in); len(got) != 3 {
		t.Fatalf("跨过同节点规则时不能合并，got %d 条：%v", len(got), got)
	}
}

func TestMergeScopeSiblingsMergesAcrossGlobalIntervening(t *testing.T) {
	// @global 规则不共享节点作用域，不能阻断同族作用域规则的合并；全局规则仍在原位输出。
	in := []string{
		".sky-c-a .x {\n  color: red;\n}",
		".unrelated {\n  color: blue;\n}",
		".sky-c-b .x {\n  color: red;\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 2 {
		t.Fatalf("应跨过全局规则合并为 2 条，got %d 条：%v", len(got), got)
	}
	if got[0] != ".sky-c-a .x, .sky-c-b .x {\n  color: red;\n}" || got[1] != ".unrelated {\n  color: blue;\n}" {
		t.Fatalf("合并结果或全局规则位置不符：%v", got)
	}
}

func TestMergeScopeSiblingsKeepsMergedSelectors(t *testing.T) {
	// 同一族规则后面又被挡回来时，先前并进组里的选择器不能丢。
	in := []string{
		".sky-c-a .x {\n  color: red;\n}",
		".sky-c-b .x {\n  color: red;\n}",
		".sky-c-b .y {\n  color: blue;\n}",
		".sky-c-b .x {\n  color: red;\n}",
	}
	got := mergeScopeSiblings(in)
	if len(got) != 3 {
		t.Fatalf("应得 3 条，got %d 条：%v", len(got), got)
	}
	if got[0] != ".sky-c-a .x, .sky-c-b .x {\n  color: red;\n}" {
		t.Errorf("组内选择器丢失：%q", got[0])
	}
	if got[2] != ".sky-c-b .x {\n  color: red;\n}" {
		t.Errorf("被挡回的规则没有原样输出：%q", got[2])
	}
}
func TestNormalizeNodeScope(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{".sky-c-a", ".sky-c-#"},
		{".sky-c-abc123 .x", ".sky-c-# .x"},
		{".sky-c-a.x", ".sky-c-#.x"},
		{".sky-c-a:hover", ".sky-c-#:hover"},
		{".sky-c-a .sky-c-b", ".sky-c-# .sky-c-#"},
		{".other", ".other"},
	}
	for _, c := range cases {
		if got := normalizeNodeScope(c.in); got != c.want {
			t.Errorf("normalizeNodeScope(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	if normalizeNodeScope(".sky-c-a .x") == normalizeNodeScope(".sky-c-a.x") {
		t.Error("折叠把「后代选择器」与「复合选择器」混为一谈")
	}
}

func TestMergeScopeSiblingsPreservesRuleMapping(t *testing.T) {
	in := []string{
		".sky-c-a .x {\n  color: red;\n}",
		".sky-c-b .x {\n  color: red;\n}",
		".sky-c-a .y {\n  color: blue;\n}",
		".sky-c-b .y {\n  color: blue;\n}",
		".sky-c-b .x {\n  color: red;\n}",
		"@media (hover: hover) {\n  .sky-c-a:hover {\n  opacity: .9;\n\n}\n}",
		"@media (hover: hover) {\n  .sky-c-b:hover {\n  opacity: .9;\n\n}\n}",
		"@keyframes sky-a {\n  from { opacity: 0 }\n}",
		".unrelated {\n  margin: 0;\n}",
	}
	before := ruleMapping(in)
	after := ruleMapping(mergeScopeSiblings(in))
	if len(before) != len(after) {
		t.Fatalf("映射条目数变了：%d → %d\nbefore=%v\nafter=%v", len(before), len(after), before, after)
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("映射 %q 变了：%d → %d", k, v, after[k])
		}
	}
}

func ruleMapping(rules []string) map[string]int {
	out := map[string]int{}
	for _, raw := range rules {
		p, ok := splitRuleParts(raw)
		if !ok {
			continue
		}
		body := p.head + "\x00" + p.body
		for _, sel := range strings.Split(p.sel, ",") {
			out[normalizeNodeScope(strings.TrimSpace(sel))+"\x00"+body]++
		}
	}
	return out
}
