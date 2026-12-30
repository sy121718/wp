package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHideOnIndependentDevicesBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置GOWP_JET_BROWSER=1验收HideOn独立断点")
	}
	b := NewCSSBuckets()
	var body strings.Builder
	for mask := 0; mask < 8; mask++ {
		for _, mode := range []string{"flex", "grid", "inline", "authored"} {
			id := fmt.Sprintf("hide-%d-%s", mask, mode)
			sel := "." + NodeClass(id)
			if mode == "flex" || mode == "grid" {
				b.Add(BreakpointDesktop, sel, []string{"display: " + mode})
			}
			a := AdvancedProps{HideOn: HideOn{Desktop: mask&1 != 0, Tablet: mask&2 != 0, Mobile: mask&4 != 0}}
			if mode == "authored" {
				a.CustomCSS = "display: flex"
				a.TabletCSS = "display: grid"
				a.MobileCSS = "display: inline-flex"
			}
			CompileAdvanced(id, &a, b)
			tag := "div"
			if mode == "inline" {
				tag = "span"
			}
			body.WriteString(fmt.Sprintf(`<%s class="%s" data-mask="%d" data-mode="%s">item</%s>`, tag, NodeClass(id), mask, mode, tag))
		}
	}
	file := filepath.Join(t.TempDir(), "hide.html")
	document := `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>` + b.LayeredCSS() + `</style>` + body.String()
	if err := os.WriteFile(file, []byte(document), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/hide_on.py", file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("HideOn浏览器回归失败 %v\n%s", err, out)
	}
}

func TestHideOnCSSCacheReplayPreservesIndependentRules(t *testing.T) {
	b := NewCSSBuckets()
	a := &AdvancedProps{CustomCSS: "display: flex", TabletCSS: "display: grid", MobileCSS: "display: inline-flex", HideOn: HideOn{Desktop: true, Tablet: true}}
	CompileAdvanced("node", a, b)
	rules := b.RulesSince(CSSMark{})
	replay := NewCSSBuckets()
	for _, rule := range rules {
		replay.AddRule(rule)
	}
	if replay.LayeredCSS() != b.LayeredCSS() {
		t.Fatal("缓存回放改变样式字节")
	}
	CompileAdvanced("node", a, replay)
	if replay.LayeredCSS() != b.LayeredCSS() {
		t.Fatal("后续编译重复登记HideOn规则")
	}
	if strings.Contains(replay.LocalCSS(), "display: block") || strings.Contains(replay.LocalCSS(), "display: revert") {
		t.Fatal("不得通过固定display恢复组件布局")
	}
}
