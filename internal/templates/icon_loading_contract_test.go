package templates

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/view/ui/icons"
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

func TestIconsLoaderConcurrentAndRetry(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("GOWP_REQUIRE_NODE") == "1" {
			t.Fatal("图标加载场景验收要求 Node")
		}
		t.Skip("缺少 Node")
	}
	src, err := StaticJS("ui/icons-loader.js")
	if err != nil {
		t.Fatalf("读取 icons-loader.js: %v", err)
	}
	script := `
const vm = require('node:vm');
const assert = require('node:assert/strict');
const src = process.argv[1];

function newSandbox() {
  const sb = {};
  sb.window = sb;
  sb.scripts = [];
  sb.events = 0;
  sb.document = {
    head: {appendChild: function (s) { sb.scripts.push(s); }},
    createElement: function () { return {}; },
    dispatchEvent: function () { sb.events++; }
  };
  sb.CustomEvent = function CustomEvent(type) { this.type = type; };
  sb.Promise = Promise;
  vm.runInNewContext(src, sb);
  return sb;
}

(async function () {
  // 成功路径：并发共享同一 Promise，就绪后不再请求。
  const ok = newSandbox();
  const WBUI = ok.WBUI;
  assert.equal(typeof WBUI.ensureIcons, 'function');
  const first = WBUI.ensureIcons();
  const second = WBUI.ensureIcons();
  assert.equal(ok.scripts.length, 1, '并发需求必须只请求一次');
  assert.equal(first, second, '并发需求必须共享同一个 Promise');

  ok.WPIcons = {picker: function () {}, svg: function () { return '<svg>'; }, names: ['star']};
  ok.scripts[0].onload();
  await first;
  assert.equal(WBUI.iconsReady(), true);
  assert.equal(ok.events, 1, '就绪后应广播一次事件');
  await WBUI.ensureIcons();
  assert.equal(ok.scripts.length, 1, '就绪后不得重复请求');

  // 失败路径：失败后清空 pending，下一次需求重新请求。
  const fail = newSandbox();
  const failedFirst = fail.WBUI.ensureIcons();
  assert.equal(fail.scripts.length, 1);
  fail.scripts[0].onerror();
  await failedFirst.catch(function () {});
  const failedSecond = fail.WBUI.ensureIcons();
  assert.equal(fail.scripts.length, 2, '失败后下一次需求应重试');
  fail.scripts[1].onerror();
  await failedSecond.catch(function () {});
  const recovered = fail.WBUI.ensureIcons();
  assert.equal(fail.scripts.length, 3, '再次失败后仍允许下一次重试');
  fail.WPIcons = {picker: function () {}, svg: function () { return '<svg>'; }, names: []};
  fail.scripts[2].onload();
  await recovered;
  assert.equal(fail.WBUI.iconsReady(), true, '重试成功后应就绪');

  // 版本参数：优先 meta[name="asset-version"]。
  const metaSandbox = newSandbox();
  metaSandbox.document.querySelector = function (sel) {
    return sel === 'meta[name="asset-version"]' ? {getAttribute: function () { return 'ver-meta-7'; }} : null;
  };
  metaSandbox.document.querySelectorAll = function () { return []; };
  metaSandbox.WBUI.ensureIcons();
  assert.equal(metaSandbox.scripts.length, 1);
  assert.equal(metaSandbox.scripts[0].src, '/static/js/icons.js?v=ver-meta-7');

  // 版本参数：无 meta 时退回页面已有静态资源标签的 ?v=。
  const tagSandbox = newSandbox();
  tagSandbox.document.querySelector = function () { return null; };
  tagSandbox.document.querySelectorAll = function () {
    return [{getAttribute: function (name) { return name === 'src' ? '/static/js/ui/admin-ui.bundle.min.js?v=asset-tag-3' : ''; }}];
  };
  tagSandbox.WBUI.ensureIcons();
  assert.equal(tagSandbox.scripts.length, 1);
  assert.equal(tagSandbox.scripts[0].src, '/static/js/icons.js?v=asset-tag-3');
})().catch(function (err) {
  console.error(err && err.stack || err);
  process.exit(1);
});
`
	cmd := exec.Command(node, "-e", script, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("图标加载场景验收失败: %v\n%s", err, out)
	}
}
