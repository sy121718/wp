package producthotspot

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestLabelsOptIn(t *testing.T) {
	for _, show := range []bool{false, true} {
		var css core.CSSBuckets
		CompileCSS("hot", &Props{ShowLabels: show}, &css)
		if strings.Contains(css.String(), "attr(aria-label)") != show {
			t.Fatalf("标注开关无效: %t", show)
		}
	}
}
