package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	engine "go_wp/pkg/view/engine"

	"go_wp/internal/templates"
)

// themeOverlaySet 造一个带主题覆盖目录的组件 Set。
//
// 包装模板（_nodewrap 等）从磁盘源复制，主题版本落到 themes/<themeID>/<name>.html：
// 这就是主题覆盖链在真实装载器里唯一需要的形状，不需要额外注册。
func themeOverlaySet(t *testing.T, themeID, name, src string) *engine.Set {
	t.Helper()
	dir := t.TempDir()
	wrappers, err := filepath.Glob("../../internal/templates/components/*.html")
	if err != nil || len(wrappers) == 0 {
		t.Fatalf("读取包装模板清单: %v", err)
	}
	for _, path := range wrappers {
		body, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Fatalf("读取 %s: %v", path, rerr)
		}
		if werr := os.WriteFile(filepath.Join(dir, filepath.Base(path)), body, 0o644); werr != nil {
			t.Fatalf("写入包装模板 %s: %v", path, werr)
		}
	}
	if themeID != "" {
		themeDir := filepath.Join(dir, themeOverlayPrefix, themeID)
		if merr := os.MkdirAll(themeDir, 0o755); merr != nil {
			t.Fatalf("建主题目录: %v", merr)
		}
		if werr := os.WriteFile(filepath.Join(themeDir, name+".html"), []byte(src), 0o644); werr != nil {
			t.Fatalf("写入主题模板: %v", werr)
		}
	}
	set, err := templates.NewComponentSet(dir)
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	return set
}

const themeOverlayCardDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"c1","type":"core.card","props":{"title":"主题卡片标题"}}]}`

// themeOverlayCardSrc 是主题版的 card 模板：命中时完全没有默认卡片的内部结构。
const themeOverlayCardSrc = `<article class="{{ .Classes }}" data-theme-card="1">主题卡片</article>`

func compileThemeOverlay(t *testing.T, set *engine.Set, theme *ThemeSettings) string {
	t.Helper()
	page, err := ParsePage([]byte(themeOverlayCardDoc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	compiled, err := Compile(page, WithComponentSet(set), WithThemeSettings(theme))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	return compiled.HTML
}

// TestThemeOverlayHitsThemeTemplate 证明 themes/<ThemeID>/<组件> 存在时命中覆盖。
func TestThemeOverlayHitsThemeTemplate(t *testing.T) {
	set := themeOverlaySet(t, "dark", "card", themeOverlayCardSrc)
	html := compileThemeOverlay(t, set, &ThemeSettings{ThemeID: "dark"})
	if !strings.Contains(html, `data-theme-card="1"`) {
		t.Fatalf("主题模板未命中:\n%s", html)
	}
	if strings.Contains(html, "sky-card-content") {
		t.Fatalf("命中覆盖后不应再渲染默认卡片模板:\n%s", html)
	}
}

// TestThemeOverlayFallsBack 证明缺失主题目录或主题 id 非法时自动回退默认模板。
func TestThemeOverlayFallsBack(t *testing.T) {
	set := themeOverlaySet(t, "dark", "card", themeOverlayCardSrc)
	for _, tc := range []struct {
		name  string
		theme *ThemeSettings
	}{
		{"未声明主题设置", nil},
		{"主题 id 为空", &ThemeSettings{}},
		{"主题缺少该组件模板", &ThemeSettings{ThemeID: "missing"}},
		{"主题 id 不是安全目录名", &ThemeSettings{ThemeID: "../dark"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			html := compileThemeOverlay(t, set, tc.theme)
			if strings.Contains(html, `data-theme-card="1"`) {
				t.Fatalf("不该命中主题模板:\n%s", html)
			}
			if !strings.Contains(html, "sky-card-content") {
				t.Fatalf("应回退默认卡片模板:\n%s", html)
			}
		})
	}
}

// TestComponentTemplateResolverDisabledWithoutTheme 固定「默认关闭」：
// 未声明主题时解析器为 nil，渲染路径连一次模板存在性探测都不做。
func TestComponentTemplateResolverDisabledWithoutTheme(t *testing.T) {
	set := themeOverlaySet(t, "dark", "card", themeOverlayCardSrc)
	for _, theme := range []*ThemeSettings{nil, {}, {ThemeID: "   "}, {ThemeID: "深色"}} {
		if fn := componentTemplateResolver(set, theme); fn != nil {
			t.Fatalf("主题 %+v 不该构造解析器", theme)
		}
	}
	if fn := componentTemplateResolver(nil, &ThemeSettings{ThemeID: "dark"}); fn != nil {
		t.Fatal("无组件 Set 时不该构造解析器")
	}

	fn := componentTemplateResolver(set, &ThemeSettings{ThemeID: "dark"})
	if fn == nil {
		t.Fatal("声明主题时必须构造解析器")
	}
	if got := fn("card"); got != "themes/dark/card" {
		t.Errorf("命中主题模板名 = %q, want themes/dark/card", got)
	}
	if got := fn("stepper"); got != "stepper" {
		t.Errorf("缺失组件应回退原模板名，实际 %q", got)
	}
	if got := fn(""); got != "" {
		t.Errorf("空模板名应原样返回，实际 %q", got)
	}
}
