package builder

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWaveglassPublication(t *testing.T) {
	compile := func(root string, mode CompileMode) string {
		t.Helper()
		cp, err := Compile(frontendPage(t, root), WithCompileMode(mode), WithComponentSet(frontendComponentSet(t)), WithEnhanceSource(crosscheckEnhanceSource(t)), WithContext(t.Context()))
		if err != nil {
			t.Fatal(err)
		}
		assertFeatureCrosscheck(t, cp)
		return renderOrFatal(t, cp)
	}
	const first = `{"id":"first","type":"core.interactivepad","props":{"variant":"waveglass"}}`
	const second = `{"id":"second","type":"core.interactivepad","props":{"variant":"waveglass"}}`
	const old = `{"id":"old","type":"core.interactivepad","props":{"variant":"magnet"}}`
	const simple = `{"id":"title","type":"core.heading","props":{"text":"静态标题"}}`
	var published string
	for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
		for _, tc := range []struct {
			root         string
			wave, legacy int
		}{
			{simple, 0, 0},
			{old, 0, 1},
			{first, 1, 0},
			{first + "," + second, 1, 0},
			{first + "," + old, 1, 1},
		} {
			body := compile("["+tc.root+"]", mode)
			if strings.Count(body, "function initWaveglass(") != tc.wave || strings.Count(body, "function initInteractivePad(") != tc.legacy {
				t.Fatalf("%v %s 增强脚本未按实际变体去重", mode, tc.root)
			}
			if strings.Contains(body, ".sky-ip-waveglass") != (tc.wave > 0) || strings.Contains(body, ".sky-ip-magnet") != (tc.legacy > 0) {
				t.Fatalf("%v %s 变体样式不对应", mode, tc.root)
			}
			if mode == CompileModePublish && tc.root == first {
				published = body
			}
		}
	}
	if published != compile("["+first+"]", CompileModePublish) {
		t.Fatal("重复编译产物不同")
	}
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		return
	}
	path := filepath.Join(t.TempDir(), "waveglass.html")
	if err := os.WriteFile(path, []byte(published), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "components/interactivepad/waveglass_browser.cjs", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	} else {
		t.Log(string(out))
	}
}
