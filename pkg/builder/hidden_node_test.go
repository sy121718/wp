package builder

import (
	"fmt"
	"strings"
	"testing"
)

// 编辑期隐藏（node.hidden）必须真正作用于发布产物：
// HTML 照常输出（编辑器要靠 data-sky-id 与节点类定位它），可见性由 CSS 决定。
func TestHiddenNodeCompilesToDisplayNone(t *testing.T) {
	page := frontendPage(t, `[
		{"id":"visible","type":"core.heading","props":{"text":"可见标题"}},
		{"id":"hidden","type":"core.heading","hidden":true,"props":{"text":"隐藏标题"}}
	]`)
	for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
		compiled, err := Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(mode))
		if err != nil {
			t.Fatalf("%s 编译失败: %v", mode, err)
		}
		if !strings.Contains(compiled.CSS, ".sky-c-hidden {") || !strings.Contains(compiled.CSS, "display: none") {
			t.Errorf("%s 产物缺少隐藏节点的 display:none 规则:\n%s", mode, compiled.CSS)
		}
		// 隐藏只影响可见性：对应的节点类与 HTML 仍在，编辑器能把它画出来。
		if !strings.Contains(compiled.HTML, "sky-c-hidden") {
			t.Errorf("%s 隐藏节点的 HTML 不该被丢掉（编辑器要能定位它）", mode)
		}
		if strings.Contains(compiled.CSS, ".sky-c-visible {\n  display: none") {
			t.Errorf("%s 可见节点被误隐藏", mode)
		}
	}
}

// 未隐藏的页面不该多出这条规则：display:none 只在节点声明 hidden 时才产出。
func TestVisibleNodesHaveNoDisplayNone(t *testing.T) {
	page := frontendPage(t, `[{"id":"plain","type":"core.heading","props":{"text":"普通标题"}}]`)
	compiled, err := Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(CompileModePublish))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if strings.Contains(compiled.CSS, ".sky-c-plain {") && strings.Contains(compiled.CSS, "display: none") {
		t.Errorf("未隐藏的节点不该产出 display:none:\n%s", compiled.CSS)
	}
}

func TestHiddenButtonOverridesResponsiveDisplay(t *testing.T) {
	for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
		for mask := 0; mask < 8; mask++ {
			for _, advanced := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/block%d/advanced%t", mode, mask, advanced), func(t *testing.T) {
					extra := ""
					if advanced {
						extra = `,"advanced":{"customCSS":"display: flex","tabletCSS":"display: flex","mobileCSS":"display: flex"}`
					}
					props := fmt.Sprintf(`{"text":"按钮","action":"internal","value":"/landing","block":{"desktop":%t,"tablet":%t,"mobile":%t}%s}`, mask&1 != 0, mask&2 != 0, mask&4 != 0, extra)
					page := frontendPage(t, `[{"id":"hidden","type":"core.button","hidden":true,"props":`+props+`},{"id":"visible","type":"core.button","props":`+props+`}]`)
					compiled, err := Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(mode))
					if err != nil {
						t.Fatal(err)
					}
					if !strings.Contains(compiled.CSS, "display: none !important;") {
						t.Fatalf("隐藏声明须优先于响应式display:\n%s", compiled.CSS)
					}
					if !strings.Contains(compiled.HTML, "sky-c-hidden") || !strings.Contains(compiled.HTML, "sky-c-visible") {
						t.Fatal("保留隐藏及可见节点HTML")
					}
					if strings.Contains(compiled.CSS, ".sky-c-visible {\n  display: none") {
						t.Fatal("可见对照被误隐藏")
					}
				})
			}
		}
	}
}
