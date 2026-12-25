package templates

import (
	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestAdminNavDrawerScriptParses(t *testing.T) {
	// 源码断言读 TS 源：产物是 esbuild 重新排版的，引号与换行不可依赖。
	srcText := sourceTextOf(t, "js/admin.js")
	for _, want := range []string{
		"initNavDrawer",
		"matchMedia('(max-width: 1023px)')",
		"nav-open",
	} {
		if !strings.Contains(srcText, want) {
			t.Errorf("admin.js 缺少 %q", want)
		}
	}
	// 发布行为仍测产物：/static 实际交给浏览器的是这份经典脚本，node --check 必须能解析。
	src, err := AssetFile("js/admin.js")
	if err != nil {
		t.Fatalf("读取 admin.js 失败: %v", err)
	}
	js := string(src)
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("GOWP_REQUIRE_NODE") == "1" {
			t.Fatal("完整控件检查要求 Node")
		}
		t.Skip("缺少 Node")
	}
	cmd := exec.Command(node, "--input-type=commonjs", "--check")
	cmd.Stdin = strings.NewReader(js)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("admin.js 普通脚本解析失败: %v / %s", err, out)
	}
}

func TestAdminLayoutRendersNavToggle(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	data := map[string]any{
		"lang": "zh-CN", "title": "页面管理", "t": TranslateFunc("zh-CN"),
	}
	html, err := render(t, set, "admin/layout", data)
	if err != nil {
		t.Fatalf("后台布局渲染失败: %v", err)
	}
	for _, want := range []string{
		`id="navToggle"`,
		`class="nav-toggle"`,
		`aria-controls="adminRail subnav"`,
		`aria-expanded="false"`,
		`data-label-close="关闭导航"`,
		`class="nav-scrim" data-nav-scrim`,
		`id="adminRail"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("后台外壳缺少 %q", want)
		}
	}

	if strings.Contains(html, `data-nav-scrim hidden`) {
		t.Error("遮罩不应带 hidden 属性（与断点里的 display 冲突）")
	}
}
