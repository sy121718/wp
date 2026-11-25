package builder

import (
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
