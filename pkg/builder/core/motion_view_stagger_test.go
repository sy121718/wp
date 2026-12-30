package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func scrollStaggerProps() InteractionProps {
	return InteractionProps{AnimationTracks: []AnimationTrack{{Name: "column-arrival", Target: "item", DurationMs: 600, StaggerMs: 90, Easing: "linear", Scroll: &AnimationScroll{Once: true}, Frames: []AnimationFrame{{Offset: 0, Opacity: "0"}, {Offset: 100, Opacity: "1"}}}}}
}
func TestScrollColumnStaggerBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置GOWP_JET_BROWSER=1验收视口逐列入场")
	}
	b := NewCSSBuckets()
	compileTargetTracks(".card", "item", scrollStaggerProps(), nil, b)
	var html strings.Builder
	html.WriteString(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>body{margin:0}.grid{display:grid;grid-template-columns:repeat(var(--sky-stagger-columns),1fr);gap:40px;margin-top:1000px;margin-bottom:1000px}.card{height:200px;background:#467667} ` + b.String() + `</style>`)
	for _, n := range []int{1, 2, 4} {
		html.WriteString(fmt.Sprintf(`<div class="grid" data-columns="%d" style="--sky-stagger-columns:%d">`, n, n))
		for i := 0; i < n*3; i++ {
			html.WriteString(fmt.Sprintf(`<div class="card" style="--sky-item-index:%d">%d</div>`, i, i))
		}
		html.WriteString(`</div>`)
	}
	file := filepath.Join(t.TempDir(), "stagger.html")
	if err := os.WriteFile(file, []byte(html.String()), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/motion_view_stagger.py", file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("逐列滚动验收失败 %v\n%s", err, out)
	}
}

func TestScrollStaggerOnlyOffsetsOnceItems(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		once, scrub  bool
	}{
		{"once-list", "item", true, false}, {"scrub-list", "item", false, true}, {"scrub-and-once", "item", true, true}, {"plain-list", "item", false, false}, {"normal-siblings", "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := scrollStaggerProps()
			p.AnimationTracks[0].Target = tc.target
			p.AnimationTracks[0].DelayMs = 75
			p.AnimationTracks[0].Scroll = &AnimationScroll{Once: tc.once, Scrub: tc.scrub}
			b := NewCSSBuckets()
			compileTargetTracks(".x", tc.target, p, nil, b)
			css := b.String()
			useRange := tc.target == "item" && tc.once && !tc.scrub
			if strings.Contains(css, "mod(var(--sky-item-index") != useRange {
				t.Fatal(css)
			}
			if useRange {
				for _, want := range []string{"entry min(60%", "var(--sky-stagger-columns, 1)", "* 15%", "entry 100%", "animation-delay: 0.075s"} {
					if !strings.Contains(css, want) {
						t.Error(want, css)
					}
				}
			} else if !strings.Contains(css, "animation-delay: calc(0.075s + min(var(--sky-stagger-cap") {
				t.Fatal("已有延迟语义变化", css)
			}
		})
	}
}
