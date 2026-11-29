package reactions

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func reactionsCSSFor(p *Props) string {
	var b core.CSSBuckets
	compileCSS("t", p, &b)
	return b.String()
}

func TestReactionsCSSOutput(t *testing.T) {
	out := reactionsCSSFor(&Props{})
	for _, want := range []string{
		".sky-c-t {",
		"display: inline-flex",
		"flex-wrap: wrap",
		"font-size: var(--sky-fs-md, 15px)",
		"gap: var(--sky-space-2, 4px)",
		".sky-c-t .sky-reaction-chip {",
		"border-radius: var(--sky-radius-pill, 9999px)",
		".sky-c-t .sky-reaction-chip[aria-pressed=\"true\"] {",
		"@keyframes sky-reactions-select {",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "&") {
		t.Errorf("产物里残留未替换的 &:\n%s", out)
	}
}

func TestReactionsCSSSizes(t *testing.T) {
	for size, want := range map[string]string{
		"":   "font-size: var(--sky-fs-md, 15px)",
		"sm": "font-size: var(--sky-fs-sm, 13px)",
		"md": "font-size: var(--sky-fs-md, 15px)",
		"lg": "font-size: var(--sky-fs-lg, 18px)",
	} {
		out := reactionsCSSFor(&Props{Size: size})
		if !strings.Contains(out, want) {
			t.Errorf("size=%q 应输出 %q:\n%s", size, want, out)
		}
	}
}

func TestReactionsCSSHoverInHoverBucket(t *testing.T) {
	out := reactionsCSSFor(&Props{})
	if !strings.Contains(out, "@media (hover: hover) {\n  .sky-c-t .sky-reaction-chip:hover {") {
		t.Errorf("hover 规则必须进 (hover: hover) 桶:\n%s", out)
	}
	// 选中态不能在 hover 桶里：触屏也要看得见当前选中项。
	idx := strings.Index(out, `aria-pressed="true"`)
	hover := strings.Index(out, "@media (hover: hover)")
	if idx < 0 || hover < 0 || idx > hover {
		t.Errorf("选中态规则应写在 hover 桶之前（桌面触屏都生效）:\n%s", out)
	}
}
