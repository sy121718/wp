package core

import (
	"strings"
	"testing"
)

func TestResolvePaletteColorAndValidation(t *testing.T) {
	cases := []struct {
		palette string
		custom  string
		want    string
	}{
		{"", "", "var(--sky-c-primary, #2563eb)"},
		{PalettePrimary, "", "var(--sky-c-primary, #2563eb)"},
		{PaletteSecondary, "", "var(--sky-c-secondary, #64748b)"},
		{PaletteAccent, "", "var(--sky-c-accent, #38bdf8)"},
		{PaletteSuccess, "", "var(--sky-c-success, #16a34a)"},
		{PaletteWarning, "", "var(--sky-c-warning, #f59e0b)"},
		{PaletteDanger, "", "var(--sky-c-danger, #dc2626)"},
		{PaletteNeutral, "", "var(--sky-c-text, #111827)"},
		{"unknown", "", "var(--sky-c-primary, #2563eb)"},
		{PaletteDanger, "#123456", "#123456"},
	}
	for _, tc := range cases {
		if got := ResolvePaletteColor(tc.palette, tc.custom); got != tc.want {
			t.Errorf("ResolvePaletteColor(%q, %q) = %q, want %q", tc.palette, tc.custom, got, tc.want)
		}
	}

	for _, valid := range []string{"", PalettePrimary, PaletteSecondary, PaletteAccent, PaletteSuccess, PaletteWarning, PaletteDanger, PaletteNeutral} {
		if err := ValidateColorPalette(valid); err != nil {
			t.Errorf("ValidateColorPalette(%q) unexpected error: %v", valid, err)
		}
	}
	if err := ValidateColorPalette("neon"); err == nil {
		t.Error("ValidateColorPalette(\"neon\") should fail")
	}
}

func TestNormalizeVisualVariantAndSizeTokens(t *testing.T) {
	if got := NormalizeVisualVariant("soft", VisualVariantSolid); got != VisualVariantSoft {
		t.Errorf("got %q, want soft", got)
	}
	if got := NormalizeVisualVariant("weird", VisualVariantOutline); got != VisualVariantOutline {
		t.Errorf("got %q, want outline", got)
	}
	if got := NormalizeVisualVariant("", "invalid"); got != VisualVariantSolid {
		t.Errorf("got %q, want solid", got)
	}

	sm := ResolveSizeTokens("sm")
	if !strings.Contains(sm.Padding, "--sky-space-") || !strings.Contains(sm.Radius, "--sky-radius-") {
		t.Errorf("sm size tokens should reference --sky-* tokens, got %+v", sm)
	}
	fallback := ResolveSizeTokens("nonexistent")
	if fallback != ResolveSizeTokens("md") {
		t.Errorf("unknown size should fall back to md, got %+v", fallback)
	}
}
