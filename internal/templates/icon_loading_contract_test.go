package templates

import (
	"os"
	"os/exec"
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
	entry := string(layeredTemplateSource(t, "partials/ui_scripts.html"))
	loader := strings.Index(entry, "/static/js/ui/icons-loader.js")
	iconfield := strings.Index(entry, "/static/js/ui/iconfield.js")
	if loader < 0 {
		t.Fatal("公共控件入口缺少 ui/icons-loader.js")
	}
	if iconfield < 0 || loader > iconfield {
		t.Fatal("图标加载入口必须早于 iconfield.js")
	}
}

func TestIconConsumersUseSharedLoader(t *testing.T) {
	iconfield, err := StaticJS("ui/iconfield.js")
	if err != nil {
		t.Fatalf("读取 iconfield.js: %v", err)
	}
	if !strings.Contains(iconfield, "WBUI.ensureIcons") {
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
