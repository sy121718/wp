package builder

import (
	"strings"
	"testing"
)

// 真实编译：设置「圆角 16px / 边框 3px」后，产物里共享表面边框与圆角令牌都应变化。
func TestCompiledPageUsesSurfaceSettings(t *testing.T) {
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[
		{"id":"box","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column"}},"advanced":{"border":{"color":"#e5e7eb"}}},"children":[]}]}`)

	theme := DefaultThemeSettings()
	theme.Surface.Radius = "16px"
	theme.Surface.BorderWidth = "3px"

	page, err := ParsePage(doc)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := Compile(page, WithThemeSettings(theme), WithComponentSet(i18nTestComponentSet(t)))
	if err != nil {
		t.Fatal(err)
	}
	all := compiled.ThemeVarsCSS + compiled.CSS

	for _, want := range []string{
		"--sky-radius-lg: 16px",   // 组件引用它
		"--sky-border-width: 3px", // 共享边框引用它
	} {
		if !strings.Contains(all, want) {
			t.Errorf("编译产物缺少 %q", want)
		}
	}
	// 组件确实用了变量而不是写死 1px
	if !strings.Contains(compiled.CSS, "var(--sky-border-width, 1px)") {
		t.Error("组件的共享边框没有改用 --sky-border-width")
	}
}
