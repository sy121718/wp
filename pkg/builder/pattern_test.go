package builder

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
)

func TestBackgroundPattern(t *testing.T) {
	compileDoc := func(t *testing.T, props string) (string, error) {
		doc := `{"settings":{"layout":{"mode":"full"},"base":{}},"root":[{"id":"sec","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column"}},"visual":` + props + `}}]}`
		page, err := ParsePage([]byte(doc))
		if err != nil {
			t.Fatalf("ParsePage: %v", err)
		}
		set, err := templates.NewEmbeddedComponentSet()
		if err != nil {
			t.Fatalf("组件模板 Set: %v", err)
		}
		compiled, err := Compile(page, WithComponentSet(set))
		if err != nil {
			return "", err
		}
		return compiled.CSS + compiled.ThemeVarsCSS, nil
	}

	for _, kind := range []string{"dots", "checkerboard", "honeycomb", "zigzag", "ripple"} {
		css, err := compileDoc(t, `{"pattern":"`+kind+`"}`)
		if err != nil {
			t.Fatalf("%s 编译失败: %v", kind, err)
		}
		if !strings.Contains(css, "background-image") {
			t.Errorf("%s 未输出图案背景", kind)
		}
	}

	css, err := compileDoc(t, `{"pattern":"dots","patternColor":"#ff0000"}`)
	if err != nil {
		t.Fatalf("图案色编译失败: %v", err)
	}
	if !strings.Contains(css, "#ff0000") {
		t.Errorf("图案色未生效")
	}

	// 新旧共存由「背景类型」决定输出：没有显式类型时按旧优先级（渐变 > 图片 > 图案）。
	css, err = compileDoc(t, `{"pattern":"dots","bgGradient":"linear-gradient(#000,#fff)"}`)
	if err != nil {
		t.Fatalf("图案与渐变并存不应报错（类型决定输出）: %v", err)
	}
	if !strings.Contains(css, "linear-gradient(#000,#fff)") {
		t.Errorf("无显式类型时应按旧优先级输出渐变:\n%s", css)
	}
}
