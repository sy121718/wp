package core

import (
	"strings"
	"testing"
)

func TestAdvancedLayoutAndTypographyPolish(t *testing.T) {
	adv := &AdvancedProps{
		ColSpan:       ResponsiveString{Desktop: "6", Tablet: "12", Mobile: "full"},
		RowSpan:       ResponsiveString{Desktop: "2"},
		Order:         ResponsiveString{Desktop: "1", Mobile: "-1"},
		FlexGrow:      "1",
		FontFamily:    "heading",
		FontWeight:    ResponsiveString{Desktop: "700", Mobile: "600"},
		LetterSpacing: "-0.02em",
		Height:        ResponsiveString{Desktop: "100dvh"},
		Position:      ResponsiveString{Desktop: "absolute"},
		OffsetXDir:    ResponsiveString{Desktop: "both"},
		OffsetYDir:    ResponsiveString{Desktop: "both"},
		Border: BorderProps{
			Side:  "bottom",
			Color: "#e5e7eb",
		},
	}
	if err := ValidateAdvanced(adv, "bento-1", map[string]bool{}); err != nil {
		t.Fatalf("ValidateAdvanced 返回错误: %v", err)
	}
	b := NewCSSBuckets()
	CompileAdvanced("bento-1", adv, b)
	css := b.String()
	for _, want := range []string{
		"grid-column: span 6",
		"grid-column: 1 / -1",
		"grid-row: span 2",
		"order: 1",
		"order: -1",
		"flex-grow: 1",
		"font-family: var(--sky-heading-font,",
		"font-weight: 700",
		"font-weight: 600",
		"letter-spacing: -0.02em",
		"height: 100dvh",
		"left: 0px",
		"right: 0px",
		"top: 0px",
		"bottom: 0px",
		"border-bottom: var(--sky-border-width, 1px) solid #e5e7eb",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少期望声明 %q:\n%s", want, css)
		}
	}
	if strings.Contains(css, "\n  border: ") {
		t.Errorf("单边边框不应输出四边 border 简写:\n%s", css)
	}
}
