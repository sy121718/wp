package builder

import (
	"strings"
	"testing"
)

const pointerRoot = `[
    {"id":"one","type":"core.heading","props":{"text":"磁吸","advanced":{"interaction":{"pointerEffect":"magnet"}}}},
    {"id":"two","type":"core.heading","props":{"text":"倾斜","advanced":{"interaction":{"pointerEffect":"tilt"}}}},
    {"id":"three","type":"core.heading","props":{"text":"光影","advanced":{"interaction":{"pointerEffect":"light"}}}},
    {"id":"four","type":"core.heading","props":{"text":"组合","advanced":{"interaction":{"pointerEffect":"tilt-light"}}}}
]`

func compileMotionPage(t *testing.T, root string, mode CompileMode) *CompiledPage {
	t.Helper()
	cp, err := Compile(frontendPage(t, root), WithComponentSet(frontendComponentSet(t)), WithCompileMode(mode), WithUISources(realUISources(t)), WithContext(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	return cp
}

func TestPointerMotion(t *testing.T) {
	for _, mode := range []CompileMode{CompileModePublish, CompileModePreview} {
		simple := compileMotionPage(t, `[{"id":"one","type":"core.heading","props":{"text":"静态"}}]`, mode)
		if strings.Contains(renderOrFatal(t, simple), "skyPointerBound") {
			t.Fatal("普通文档不应加载指针脚本")
		}
		cp := compileMotionPage(t, pointerRoot, mode)
		assertFeatureCrosscheck(t, cp)
		files, style := usedUIFiles(cp.featureScan(), cp.PreviewReadOnly)
		if style || strings.Join(files, ",") != "site-pointer.js" {
			t.Fatalf("指针效果应独立按需加载，得到 %v, 样式 %t", files, style)
		}
		for _, effect := range []string{"magnet", "tilt", "light", "tilt-light"} {
			if _, ok := collectHTMLScan(cp.HTML).classes["sky-pointer-"+effect]; !ok {
				t.Errorf("未输出 %s", effect)
			}
		}
		doc := renderOrFatal(t, cp)
		if !strings.Contains(doc, "skyPointerBound") || doc != renderOrFatal(t, compileMotionPage(t, pointerRoot, mode)) {
			t.Fatal("指针效果未随文档输出或产物不稳定")
		}
	}
	invalid := frontendPage(t, strings.Replace(pointerRoot, "magnet", "magnet other", 1))
	if _, err := ValidatePageTolerant(invalid); err == nil {
		t.Fatal("非法指针效果未被拒绝")
	}
}
