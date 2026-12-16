package builder

import (
	"regexp"
	"testing"

	"go_wp/internal/templates"
)

func TestCompileDeterminism(t *testing.T) {
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}

	page, err := ParsePage([]byte(jetDocJSON))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}

	first, err := Compile(page, WithComponentSet(set))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	for i := 0; i < 20; i++ {
		got, err := Compile(page, WithComponentSet(set))
		if err != nil {
			t.Fatalf("第 %d 次 Compile: %v", i, err)
		}
		if got.HTML != first.HTML {
			t.Fatalf("第 %d 次编译 HTML 字节不一致\n--- first ---\n%s\n--- 第 %d 次 ---\n%s", i, first.HTML, i, got.HTML)
		}
		if got.CSS != first.CSS {
			t.Fatalf("第 %d 次编译 CSS 字节不一致\n--- first ---\n%s\n--- 第 %d 次 ---\n%s", i, first.CSS, i, got.CSS)
		}
	}
}

func TestCompileDeterminismAcrossSets(t *testing.T) {
	setA, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet A: %v", err)
	}
	setB, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet B: %v", err)
	}

	page, err := ParsePage([]byte(jetDocJSON))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}

	gotA, err := Compile(page, WithComponentSet(setA))
	if err != nil {
		t.Fatalf("Compile A: %v", err)
	}
	gotB, err := Compile(page, WithComponentSet(setB))
	if err != nil {
		t.Fatalf("Compile B: %v", err)
	}
	if gotA.HTML != gotB.HTML || gotA.CSS != gotB.CSS {
		t.Fatalf("不同 Set 实例编译产物不一致")
	}
}

// previewFailedReset 是预览模式独占的失败占位样式块（发布模式不会渲染失败占位）。
var previewFailedReset = regexp.MustCompile(`(?s)\.sky-render-failed \{.*?\}\n*`)

// stripPreviewOnlyCSS 只剔除预览模式独有的失败占位样式，其余字节必须与发布一致。
func stripPreviewOnlyCSS(css string) string {
	return previewFailedReset.ReplaceAllString(css, "")
}

// TestPreviewPublishContentParity 守住预览与发布同源：同一文档在预览模式与发布模式下
// 编译出的内容 HTML/CSS 字节必须一致（仅允许预览独占的失败占位样式），且多次编译结果稳定。
func TestPreviewPublishContentParity(t *testing.T) {
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	page, err := ParsePage([]byte(jetDocJSON))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	published, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
	if err != nil {
		t.Fatalf("Compile(publish): %v", err)
	}
	for i := 0; i < 5; i++ {
		preview, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePreview))
		if err != nil {
			t.Fatalf("第 %d 次 Compile(preview): %v", i, err)
		}
		if preview.HTML != published.HTML {
			t.Fatalf("第 %d 次预览与发布 HTML 字节不一致\n--- publish ---\n%s\n--- preview ---\n%s", i, published.HTML, preview.HTML)
		}
		if stripPreviewOnlyCSS(preview.CSS) != published.CSS {
			t.Fatalf("第 %d 次预览与发布 CSS 字节不一致\n--- publish ---\n%s\n--- preview ---\n%s", i, published.CSS, preview.CSS)
		}
		if preview.ThemeVarsCSS != published.ThemeVarsCSS {
			t.Fatalf("第 %d 次预览与发布主题变量 CSS 不一致", i)
		}
	}
}
