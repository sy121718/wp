package image

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestImageSizesFollowGeometry(t *testing.T) {
	for _, tc := range []struct{ advanced, want string }{
		{`{}`, "100vw"},
		{`{"maxWidth":"640px"}`, "min(100vw, 640px)"},
		{`{"width":"320px","maxWidth":"900px"}`, "min(100vw, 320px)"},
		{`{"width":"1200px","maxWidth":"480px"}`, "min(100vw, 480px)"},
		{`{"width":"50%","maxWidth":"600px"}`, "min(50vw, 600px)"},
		{`{"width":"fit-content","maxWidth":"none"}`, "100vw"},
		{`{"width":"auto","maxWidth":"65%"}`, "65vw"},
		{`{"width":"40rem","maxWidth":"none"}`, "40rem"},
		{`{"width":"50%, 1px","maxWidth":"unknown"}`, "100vw"},
		{`{"width":{"desktop":"75%","tablet":"80%"},"maxWidth":{"desktop":"640px","mobile":"none"}}`, "(max-width: 767px) 80vw, (max-width: 1024px) min(80vw, 640px), min(75vw, 640px)"},
		{`{"width":"100%","maxWidth":{"desktop":"800px","tablet":"420px"}}`, "(max-width: 1024px) min(100vw, 420px), min(100vw, 800px)"},
	} {
		p := decodeProps(t, `{"advanced":`+tc.advanced+`}`)
		if got := sizesFor(&p); got != tc.want {
			t.Errorf("%s 的 sizes = %q，期望 %q", tc.advanced, got, tc.want)
		}
	}
}

func TestImageProbeUsesOnlyCompleteDimensions(t *testing.T) {
	const raw = `{"src":{"desktop":"https://cdn.test/d.jpg","mobile":"https://cdn.test/m.jpg"}}`
	v := viewOf(t, raw, func(src string) []core.AssetVariant {
		if strings.HasSuffix(src, "m.jpg") {
			return []core.AssetVariant{{URL: "https://cdn.test/m-small.jpg", Width: 300, Height: 600}}
		}
		return []core.AssetVariant{{URL: "https://cdn.test/d-small.jpg", Width: 800}, {URL: "javascript:void(1)", Width: 900, Height: 900}}
	})
	if v.Width != 0 || v.Height != 0 || v.Srcset != "https://cdn.test/d-small.jpg 800w" {
		t.Fatalf("桌面图误用窄端或无效候选: %+v", v)
	}
	v = viewOf(t, raw, func(string) []core.AssetVariant {
		return []core.AssetVariant{
			{URL: "https://cdn.test/first.jpg", Width: 400, Height: 300},
			{URL: "https://cdn.test/next.jpg", Width: 800, Height: 600, OriginalWidth: 1600, OriginalHeight: 900},
			{URL: "https://cdn.test/last.jpg", Width: 1800, Height: 0},
		}
	})
	if v.Width != 1600 || v.Height != 900 {
		t.Fatalf("原始宽高应优先: %+v", v)
	}
}
