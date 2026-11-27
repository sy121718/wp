package video

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestVideoCSSRatio(t *testing.T) {
	cases := []struct {
		name  string
		ratio string
		pad   string
	}{
		{"缺省 16:9", "", "16 / 9"},
		{"4:3", "4:3", "4 / 3"},
		{"1:1", "1:1", "1 / 1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var b core.CSSBuckets
			p := &Props{Advanced: core.AdvancedProps{AspectRatio: core.ResponsiveString{Desktop: c.pad}}}
			compileCSS("t", p, &b)
			core.CompileAdvanced("t", &p.Advanced, &b)
			out := b.String()
			if !strings.Contains(out, "aspect-ratio: "+c.pad) {
				t.Errorf("产物缺少 aspect-ratio: %s\n%s", c.pad, out)
			}
		})
	}

	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	if strings.Contains(b.String(), "padding-top") {
		t.Errorf("auto 不该产出 padding-top:\n%s", b.String())
	}
}

func TestVideoCSSAlignAndOptional(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	out := b.String()
	for _, want := range []string{"margin-left: auto", "margin-right: auto", "max-width: 100%", "border-radius: inherit"} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	if !strings.Contains(out, ".sky-c-t .sky-video-frame {") {
		t.Errorf("缺少比例框规则:\n%s", out)
	}
	if !strings.Contains(out, ".sky-c-t .sky-video-frame iframe, .sky-c-t .sky-video-frame video {") {
		t.Errorf("缺少播放器本体规则:\n%s", out)
	}

	var l core.CSSBuckets
	compileCSS("t", &Props{Align: "left", Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "100%"}}, Radius: "12px"}, &l)
	out2 := l.String()
	for _, want := range []string{"margin-left: 0", "margin-right: auto", "border-radius: 12px"} {
		if !strings.Contains(out2, want) {
			t.Errorf("产物缺少 %q\n%s", want, out2)
		}
	}
}
