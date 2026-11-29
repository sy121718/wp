package countdown

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestCountdownCSSRules(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	out := b.String()
	for _, want := range []string{
		".sky-c-t {",
		"font-variant-numeric: tabular-nums",
		"max-width: 100%",
		"min-width: 0",
		"flex-wrap: wrap",
		".sky-c-t .cd-group {",
		"flex: 0 0 auto",
		".sky-c-t .cd-item {",
		"flex-direction: column",
		".sky-c-t .cd-num {",
		"min-width: 2ch",
		".sky-c-t .cd-sep {",
		"opacity: 0.5",
		".sky-c-t .cd-label {",
		"opacity: 0.8",
		"color: var(--sky-c-text-mute, #6b7280)",
		"background: rgba(0,0,0,0.05)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "{{") || strings.Contains(out, "&") {
		t.Errorf("产物里有未展开的占位或未替换的作用域前缀:\n%s", out)
	}
}
