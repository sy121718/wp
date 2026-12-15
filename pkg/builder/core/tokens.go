package core

import (
	"fmt"
	"strings"
)

// 语义色板常量：与 ThemeVarsCSS 输出的 --sky-c-* 令牌一一对应。
const (
	PalettePrimary   = "primary"
	PaletteSecondary = "secondary"
	PaletteAccent    = "accent"
	PaletteSuccess   = "success"
	PaletteWarning   = "warning"
	PaletteDanger    = "danger"
	PaletteNeutral   = "neutral"
)

// 视觉变体常量：统一基础组件的实心、描边、浅底与幽灵四种外观语义。
const (
	VisualVariantSolid   = "solid"
	VisualVariantOutline = "outline"
	VisualVariantSoft    = "soft"
	VisualVariantGhost   = "ghost"
)

// SizeTokens 描述统一尺寸档位对应的间距、字号、圆角与元素间隙。
type SizeTokens struct {
	Padding  string
	FontSize string
	Radius   string
	Gap      string
}

var paletteColorVars = map[string]string{
	"":               "var(--sky-c-primary, #2563eb)",
	PalettePrimary:   "var(--sky-c-primary, #2563eb)",
	PaletteSecondary: "var(--sky-c-secondary, #64748b)",
	PaletteAccent:    "var(--sky-c-accent, #38bdf8)",
	PaletteSuccess:   "var(--sky-c-success, #16a34a)",
	PaletteWarning:   "var(--sky-c-warning, #f59e0b)",
	PaletteDanger:    "var(--sky-c-danger, #dc2626)",
	PaletteNeutral:   "var(--sky-c-text, #111827)",
}

var sizeTokenPresets = map[string]SizeTokens{
	"xs": {
		Padding:  "var(--sky-space-1, 2px) var(--sky-space-5, 10px)",
		FontSize: "var(--sky-fs-sm, 0.75rem)",
		Radius:   "var(--sky-radius-sm, 4px)",
		Gap:      "var(--sky-space-2, 4px)",
	},
	"sm": {
		Padding:  "var(--sky-space-3, 6px) var(--sky-space-6, 14px)",
		FontSize: "var(--sky-fs-md, 0.875rem)",
		Radius:   "var(--sky-radius-md, 6px)",
		Gap:      "var(--sky-space-3, 6px)",
	},
	"md": {
		Padding:  "var(--sky-space-5, 10px) var(--sky-space-7, 20px)",
		FontSize: "var(--sky-fs-lg, 1.125rem)",
		Radius:   "var(--sky-radius-lg, 8px)",
		Gap:      "var(--sky-space-4, 8px)",
	},
	"lg": {
		Padding:  "var(--sky-space-6, 12px) var(--sky-space-8, 26px)",
		FontSize: "var(--sky-fs-lg, 1.125rem)",
		Radius:   "var(--sky-radius-lg, 8px)",
		Gap:      "var(--sky-space-4, 8px)",
	},
	"xl": {
		Padding:  "var(--sky-space-7, 16px) var(--sky-space-8, 34px)",
		FontSize: "var(--sky-fs-xl, 1.25rem)",
		Radius:   "var(--sky-radius-xl, 12px)",
		Gap:      "var(--sky-space-5, 10px)",
	},
}

// ResolvePaletteColor 按「显式颜色覆盖优先，否则按语义色板映射」返回 CSS 颜色表达式。
// 未填或未知色板统一兜底到主题主色 --sky-c-primary。
func ResolvePaletteColor(palette, customColor string) string {
	if c := strings.TrimSpace(customColor); c != "" {
		return c
	}
	if v, ok := paletteColorVars[strings.TrimSpace(palette)]; ok {
		return v
	}
	return paletteColorVars[""]
}

// ValidateColorPalette 校验语义色板取值：空串表示跟随组件默认主色。
func ValidateColorPalette(v string) error {
	if _, ok := paletteColorVars[strings.TrimSpace(v)]; !ok {
		return fmt.Errorf("无效的语义色板: %q", v)
	}
	return nil
}

// NormalizeVisualVariant 将外观变体归一化到 solid/outline/soft/ghost，未知值回退到 fallback。
func NormalizeVisualVariant(v, fallback string) string {
	switch strings.TrimSpace(v) {
	case VisualVariantSolid, VisualVariantOutline, VisualVariantSoft, VisualVariantGhost:
		return strings.TrimSpace(v)
	}
	switch strings.TrimSpace(fallback) {
	case VisualVariantSolid, VisualVariantOutline, VisualVariantSoft, VisualVariantGhost:
		return strings.TrimSpace(fallback)
	default:
		return VisualVariantSolid
	}
}

// ResolveSizeTokens 返回尺寸档位（xs/sm/md/lg/xl）对应的令牌集合，未知档位兜底 md。
func ResolveSizeTokens(size string) SizeTokens {
	if t, ok := sizeTokenPresets[strings.TrimSpace(size)]; ok {
		return t
	}
	return sizeTokenPresets["md"]
}
