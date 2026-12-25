package templates

import (
	"go_wp/pkg/view/ui/icons"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestIconLibraryLoadsOnDemand(t *testing.T) {
	layout, err := os.ReadFile("workbench/layout.html")
	if err != nil {
		t.Fatalf("读取工作台壳失败: %v", err)
	}
	if strings.Contains(string(layout), `<script src="/static/js/icons.js"`) {
		t.Fatal("工作台壳不得无条件加载图标重文件")
	}
	if !strings.Contains(string(layout), `<meta name="asset-version"`) {
		t.Fatal("工作台壳必须把资产版本暴露给按需脚本")
	}
	if !strings.Contains(string(layout), `id="wb-icon-sprite"`) {
		t.Fatal("工作台组件库固定图标应由服务端内联 sprite 提供")
	}
	if strings.Contains(string(layout), `data-wb-icon="chevron-down" aria-hidden="true"></span>`) {
		t.Fatal("工作台首屏图标必须在服务端内联，不得留空等图标库填充")
	}
	for _, m := range regexp.MustCompile(`data-wb-icon="[^"]+" aria-hidden="true">([^<]*)</span>`).FindAllStringSubmatch(string(layout), -1) {
		if !strings.Contains(m[1], "icon(") {
			t.Fatalf("工作台首屏 data-wb-icon 占位没有服务端内联 SVG：%s", m[0])
		}
	}
	adminLayout, err := os.ReadFile("admin/layout.html")
	if err != nil {
		t.Fatalf("读取后台布局失败: %v", err)
	}
	if !strings.Contains(string(adminLayout), `<meta name="asset-version"`) {
		t.Fatal("后台布局必须把资产版本暴露给按需脚本")
	}
	menus, err := os.ReadFile("admin/system/menus.html")
	if err != nil {
		t.Fatalf("读取菜单模板失败: %v", err)
	}
	if !strings.Contains(string(menus), `icon(m.Icon)`) || !strings.Contains(string(menus), `data-icon-static="1"`) {
		t.Fatal("菜单列表图标应由服务端内联并标记 data-icon-static，避免首屏拉取整包图标")
	}
	entry := string(layeredTemplateSource(t, "partials/ui_scripts.html"))
	if !strings.Contains(entry, "/static/js/ui/admin-ui.bundle.min.js") {
		t.Fatal("公共控件入口缺少 admin-ui.bundle.min.js")
	}
	if _, err := StaticJS("ui/icons-loader.js"); err != nil {
		t.Fatalf("图标加载器产物缺失: %v", err)
	}
}

func TestIconConsumersUseSharedLoader(t *testing.T) {
	iconfield, err := StaticJS("ui/iconfield.js")
	if err != nil {
		t.Fatalf("读取 iconfield.js: %v", err)
	}
	if !strings.Contains(iconfield, "ensureIcons") {
		t.Fatal("iconfield 必须复用 WBUI.ensureIcons")
	}
	if strings.Contains(iconfield, "s.src = '/static/js/icons.js'") {
		t.Fatal("iconfield 不得维护第二份图标加载状态机")
	}
	for _, name := range []string{
		"editor/methods/canvas.js",
		"editor/methods/workspace.js",
		"editor/methods/controls/text.js",
	} {
		src, err := StaticJS(name)
		if err != nil {
			t.Fatalf("读取 %s: %v", name, err)
		}
		if !strings.Contains(src, "ensureIcons") {
			t.Fatalf("%s 的图标渲染必须经 WBUI.ensureIcons", name)
		}
	}
}

func TestWorkbenchFirstScreenIconsExistInCatalog(t *testing.T) {
	layout, err := os.ReadFile("workbench/layout.html")
	if err != nil {
		t.Fatalf("读取工作台壳失败: %v", err)
	}
	re := regexp.MustCompile(`(?:data-wb-icon|data-wb-icon-sprite)="([a-z0-9-]+)"`)
	matches := re.FindAllStringSubmatch(string(layout), -1)
	if len(matches) == 0 {
		t.Fatal("工作台壳未找到首屏图标声明")
	}
	for _, m := range matches {
		if _, ok := icons.IconSVG(m[1]); !ok {
			t.Fatalf("工作台首屏图标 %q 不在图标目录中，服务端内联会渲染为空", m[1])
		}
	}
}
