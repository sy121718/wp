package image

import (
	"testing"

	"go_wp/pkg/builder/core"
)

func TestImageWebPRequiresFullWidthWithoutAlternate(t *testing.T) {
	const url = "https://cdn.test/medium.webp"
	probe := func(string) []core.AssetVariant {
		return []core.AssetVariant{{URL: "https://cdn.test/medium.jpg", Width: 960, Height: 540, WebPURL: url}}
	}
	for _, tc := range []struct{ advanced, want string }{
		{`{}`, url},
		{`{"width":"100vw"}`, url},
		{`{"width":"100%","maxWidth":"none"}`, url},
		{`{"width":"fit-content"}`, ""},
		{`{"width":"50%"}`, ""},
		{`{"maxWidth":"400px"}`, ""},
		{`{"maxWidth":{"mobile":"min-content"}}`, ""},
		{`{"width":{"desktop":"100vw","tablet":"480px"}}`, ""},
	} {
		v := viewOf(t, `{"src":"https://cdn.test/a.jpg","advanced":`+tc.advanced+`}`, probe)
		if v.WebPURL != tc.want || v.ImgSrcset != "https://cdn.test/medium.jpg 960w" {
			t.Errorf("宽度设置 %s 得到非预期候选 %+v", tc.advanced, v)
		}
	}
	v := viewOf(t, `{"src":{"desktop":"https://cdn.test/d.jpg","mobile":"https://cdn.test/m.jpg"}}`, probe)
	if !v.HasPicture || v.WebPURL != "" || v.MobileSrcset != "https://cdn.test/medium.jpg 960w" {
		t.Fatalf("分端替代图不应被桌面 WebP 覆写 %+v", v)
	}
}

func TestImageWebPOnlyOnLargestSafeCandidate(t *testing.T) {
	first := core.AssetVariant{URL: "https://cdn.test/s.jpg", Width: 320, Height: 180, WebPURL: "https://cdn.test/s.webp"}
	largest := core.AssetVariant{URL: "https://cdn.test/l.jpg", Width: 960, Height: 540}
	probe := func(string) []core.AssetVariant {
		return []core.AssetVariant{largest, first, {URL: "https://cdn.test/repeated.jpg", Width: 320}}
	}
	for _, bad := range []string{"", "javascript:bad.webp", "//cdn.test/photo.webp", "https://user@cdn.test/a.webp", "https://cdn.test/a.webp,https://cdn.test/b.webp", "https://cdn.test/l.jpg"} {
		largest.WebPURL = bad
		got := core.ProbeImage(probe, "https://cdn.test/a.jpg")
		if got.WebPURL != "" || got.Srcset != "https://cdn.test/l.jpg 960w, https://cdn.test/s.jpg 320w" {
			t.Errorf("不安全或非最大档的 WebP 与重复宽度应被跳过 %+v", got)
		}
	}
	largest.WebPURL = "https://cdn.test/l.webp"
	largest.OriginalWidth, largest.OriginalHeight = 1280, 720
	if got := core.ProbeImage(probe, "https://cdn.test/a.jpg"); got.WebPURL != "" {
		t.Fatalf("全尺寸与最大候选尺寸不符 %+v", got)
	}
}
