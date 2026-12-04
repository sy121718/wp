package core

import (
	"fmt"
	"strings"
)

const (
	HeaderStickyOff   = "off"
	HeaderStickyStick = "stick"
	HeaderStickySmart = "smart"

	DefaultHeaderScrollThreshold = 80
	MaxHeaderScrollThreshold     = 600
)

// HeaderBehavior 描述页眉结构模板的扁平滚动与叠压行为。
type HeaderBehavior struct {
	Overlap           bool   `json:"overlap,omitempty"`
	StickyMode        string `json:"stickyMode,omitempty" l10n:"-"`
	StickyBg          string `json:"stickyBg,omitempty" l10n:"-"`
	StickyTextColor   string `json:"stickyTextColor,omitempty" l10n:"-"`
	StickyBlur        bool   `json:"stickyBlur,omitempty"`
	StickyShadow      bool   `json:"stickyShadow,omitempty"`
	ScrollThresholdPx int    `json:"scrollThresholdPx,omitempty"`
}

// Validate 检查页眉滚动行为配置的合法性与 CSS 值安全性。
func (h *HeaderBehavior) Validate() error {
	if h == nil {
		return nil
	}
	switch strings.TrimSpace(h.StickyMode) {
	case "", HeaderStickyOff, HeaderStickyStick, HeaderStickySmart:
	default:
		return fmt.Errorf("无效的页眉吸顶模式: %q", h.StickyMode)
	}
	if bg := strings.TrimSpace(h.StickyBg); bg != "" && !IsSafeCSSValue(bg) {
		return fmt.Errorf("无效的吸顶背景色: %q", h.StickyBg)
	}
	if fg := strings.TrimSpace(h.StickyTextColor); fg != "" && !IsSafeCSSValue(fg) {
		return fmt.Errorf("无效的吸顶文字色: %q", h.StickyTextColor)
	}
	if h.ScrollThresholdPx < 0 || h.ScrollThresholdPx > MaxHeaderScrollThreshold {
		return fmt.Errorf("滚动触发阈值必须在 0~%d px 之间: %d", MaxHeaderScrollThreshold, h.ScrollThresholdPx)
	}
	return nil
}

// EffectiveStickyMode 返回归一后的吸顶模式（空串等同 off）。
func (h *HeaderBehavior) EffectiveStickyMode() string {
	if h == nil {
		return HeaderStickyOff
	}
	switch strings.TrimSpace(h.StickyMode) {
	case HeaderStickyStick:
		return HeaderStickyStick
	case HeaderStickySmart:
		return HeaderStickySmart
	default:
		return HeaderStickyOff
	}
}

// IsActive 报告页眉是否启用了任意前端壳行为（叠压或吸顶）。
func (h *HeaderBehavior) IsActive() bool {
	if h == nil {
		return false
	}
	mode := h.EffectiveStickyMode()
	return h.Overlap || mode == HeaderStickyStick || mode == HeaderStickySmart
}

// NormalizedThreshold 返回有效的滚动阈值（未设置时默认 80px）。
func (h *HeaderBehavior) NormalizedThreshold() int {
	if h == nil || h.ScrollThresholdPx <= 0 {
		return DefaultHeaderScrollThreshold
	}
	return h.ScrollThresholdPx
}

// MergeHeaderBehavior 用单页级覆写（overlapOverride / stickyOverride）合成最终页眉行为。
func MergeHeaderBehavior(base *HeaderBehavior, overlapOverride, stickyOverride string) *HeaderBehavior {
	var out HeaderBehavior
	if base != nil {
		out = *base
	}
	switch strings.TrimSpace(overlapOverride) {
	case "on":
		out.Overlap = true
	case "off":
		out.Overlap = false
	}
	switch strings.TrimSpace(stickyOverride) {
	case HeaderStickyOff:
		out.StickyMode = HeaderStickyOff
	case HeaderStickyStick:
		out.StickyMode = HeaderStickyStick
	case HeaderStickySmart:
		out.StickyMode = HeaderStickySmart
	}
	if !out.IsActive() {
		return nil
	}
	return &out
}
