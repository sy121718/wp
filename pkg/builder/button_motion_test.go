package builder

import (
	"strings"
	"testing"
)

const legacyButtonRoot = `[{"id":"cta","type":"core.button","props":{"text":"体验","action":"anchor","value":"demo","magnetic":true,"pressEffect":"jelly","translateY":"2px"}}]`

func TestButtonMotionPublication(t *testing.T) {
	for _, mode := range []CompileMode{CompileModePublish, CompileModePreview} {
		legacy := compileMotionPage(t, legacyButtonRoot, mode)
		assertFeatureCrosscheck(t, legacy)
		standard := compileMotionPage(t, strings.Replace(legacyButtonRoot, `"magnetic":true`, `"advanced":{"interaction":{"pointerEffect":"magnet"}}`, 1), mode)
		doc := renderOrFatal(t, legacy)
		if doc != renderOrFatal(t, standard) || strings.Count(legacy.HTML, "sky-pointer-magnet") != 1 || !strings.Contains(doc, "skyPointerBound") {
			t.Fatalf("%s: 旧按钮与公共指针效果产物不一致: %s", mode, legacy.HTML)
		}
		for _, old := range []string{"data-magnetic", "--sky-mag-", "initMagneticButtons"} {
			if strings.Contains(doc, old) {
				t.Errorf("发布物仍含旧磁吸路径 %q", old)
			}
		}
		disabled := compileMotionPage(t, strings.Replace(legacyButtonRoot, `"magnetic":true`, `"magnetic":true,"advanced":{"interaction":{"pointerEffect":""}}`, 1), mode)
		if strings.Contains(renderOrFatal(t, disabled), "skyPointerBound") {
			t.Fatal("已关闭的指针效果仍在加载脚本")
		}
	}
}
