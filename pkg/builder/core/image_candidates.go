package core

import (
	"fmt"
	"strings"

	"go_wp/pkg/storage/upload"
)

// SafeImageSource 归一媒体地址并拒绝危险协议：手填值不能进 src。
func SafeImageSource(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u := upload.StorageURL(raw)
	if !IsSafeURL(u) {
		return ""
	}
	return u
}

type ImageCandidates struct {
	// SourceWebP 单独放在 picture 的带类型来源中，img 仍使用能保留透明度的原图。
	SourceWebP string
	Srcset     string
	WebPURL    string
	Width      int
	Height     int
}

// ProbeImage 优先使用原图尺寸。没有完整的原图宽高时，退到同一端最大的完整候选。
func ProbeImage(probe func(string) []AssetVariant, u string) ImageCandidates {
	if probe == nil || u == "" {
		return ImageCandidates{}
	}
	return ImageCandidatesOf(probe(u))
}

func ImageCandidatesOf(refs []AssetVariant) ImageCandidates {
	if len(refs) == 1 {
		ref := refs[0]
		if ref.URL == "" && ref.Width > 0 && ref.Height > 0 && strings.HasSuffix(ref.WebPURL, ".webp") && IsSafeMediaURL(ref.WebPURL) {
			return ImageCandidates{Width: ref.Width, Height: ref.Height, SourceWebP: SafeImageSource(ref.WebPURL)}
		}
	}
	parts := make([]string, 0, len(refs))
	seen := make(map[int]bool, len(refs))
	var info ImageCandidates
	var largest AssetVariant
	var originalWidth, originalHeight int
	for _, ref := range refs {
		if originalWidth == 0 && ref.OriginalWidth > 0 && ref.OriginalHeight > 0 {
			originalWidth, originalHeight = ref.OriginalWidth, ref.OriginalHeight
		}
		if ref.Width <= 0 || seen[ref.Width] {
			continue
		}
		src := SafeImageSource(ref.URL)
		if src == "" {
			continue
		}
		seen[ref.Width] = true
		if ref.Width > largest.Width {
			largest = ref
		}
		if ref.Width > info.Width && ref.Height > 0 {
			info.Width, info.Height = ref.Width, ref.Height
		}
		parts = append(parts, fmt.Sprintf("%s %dw", src, ref.Width))
	}
	if originalWidth > 0 {
		info.Width, info.Height = originalWidth, originalHeight
	}
	if largest.Width == info.Width && largest.Height == info.Height &&
		strings.HasSuffix(largest.WebPURL, ".webp") && IsSafeMediaURL(largest.WebPURL) {
		info.WebPURL = SafeImageSource(largest.WebPURL)
	}
	info.Srcset = strings.Join(parts, ", ")
	return info
}

// ImageSizes 合并相邻断点相同的尺寸，与构建器的三端 CSS 断点保持一致。
func ImageSizes(d, t, m string) string {
	out := d
	if t != d {
		out = "(max-width: 1024px) " + t + ", " + out
	}
	if m != t {
		out = "(max-width: 767px) " + m + ", " + out
	}
	return out
}
