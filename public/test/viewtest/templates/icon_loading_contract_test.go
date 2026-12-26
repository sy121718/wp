package templates

import (
	"os"
	"os/exec"
	"testing"
)

func TestIconsLoaderConcurrentAndRetry(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("GOWP_REQUIRE_NODE") == "1" {
			t.Fatal("图标加载场景验收要求 Node")
		}
		t.Skip("缺少 Node")
	}
	base, err := StaticJS("ui/_util.js")
	if err != nil {
		t.Fatal(err)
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
  vm.runInNewContext(process.argv[2], sb);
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
	cmd := exec.Command(node, "-e", script, src, base)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("图标加载场景验收失败: %v\n%s", err, out)
	}
}
