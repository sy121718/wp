package builder

import (
	"os/exec"
	"strings"
	"testing"

	"go_wp/internal/templates"
	_ "go_wp/pkg/builder/components/cookiebanner"
	_ "go_wp/pkg/builder/components/timeline"
)

func TestEnhanceDeferViewportOutputAndRuntime(t *testing.T) {
	src, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatalf("读取 enhance.js 失败: %v", err)
	}

	out := mustEnhanceScript(t, htmlFeatures{
		"data-timeline":      {},
		"data-cookie-banner": {},
	}, src)

	if !strings.Contains(out, `[initTimelines,"[data-timeline]"]`) {
		t.Fatalf("视口延迟组件应输出 [fn, selector] 形态，实际输出缺少预期条目:\n%s", out[max(0, len(out)-300):])
	}
	if strings.Contains(out, `[initCookieBanners,"`) || !strings.Contains(out, "initCookieBanners") {
		t.Fatalf("首屏即用组件（cookiebanner）应保持立即执行形态:\n%s", out[max(0, len(out)-300):])
	}

	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("缺少 node，跳过 enhance.js 运行时验证")
	}

	script := `
const vm = require('node:vm'), assert = require('node:assert/strict');
const enhanceSrc = process.argv[1];

let observed = [], ioCallback = null, disconnected = 0;
class FakeIO {
  constructor(cb, opts) { ioCallback = cb; this.opts = opts; }
  observe(el) { observed.push(el); }
  disconnect() { disconnected++; }
}

const belowFold = { getBoundingClientRect: () => ({ top: 2400, bottom: 2800 }) };
const aboveFold = { getBoundingClientRect: () => ({ top: 100, bottom: 400 }) };
const nodesBySel = { '[data-below]': [belowFold], '[data-above]': [aboveFold] };

const called = [], events = {};
const context = vm.createContext({
  window: { innerHeight: 900, IntersectionObserver: FakeIO, addEventListener() {} },
  document: {
    readyState: 'complete',
    querySelectorAll: sel => nodesBySel[sel] || [],
    documentElement: { dataset: {}, style: { removeProperty() {} } },
    addEventListener: (name, fn) => { events[name] = fn; },
  },
  called,
});

vm.runInContext(enhanceSrc + ` + "`" + `
runSiteEnhancements([
  function () { called.push('immediate'); },
  [function () { called.push('above'); }, '[data-above]'],
  [function () { called.push('below'); }, '[data-below]'],
]);
` + "`" + `, context);

assert.deepEqual(called, ['immediate', 'above'], '首屏只应立即执行普通项与首屏附近项');
assert.equal(observed.length, 1, '首屏外组件应挂入 IntersectionObserver');
assert.equal(observed[0], belowFold);

ioCallback([{ isIntersecting: false }]);
assert.deepEqual(called, ['immediate', 'above'], '未进入视口前不得触发');

ioCallback([{ isIntersecting: true }]);
assert.deepEqual(called, ['immediate', 'above', 'below'], '滚近视口后应触发初始化');
assert.equal(disconnected, 1, '触发后应断开观察器');

const ready = events['wb:content-ready'];
const count = () => called.filter(x => x === 'below').length;
ready({});
ready({});
assert.equal(count(), 1, '普通局部更新应合并到微任务');
queueMicrotask(() => {
  assert.equal(count(), 2, '多次局部交换只重扫一次');
  ready({});
  ready({detail: {immediate:true}});
  assert.equal(count(), 3, '同步替换须在返回前增强全部项');
  queueMicrotask(() => assert.equal(count(), 3, '先前排队的重扫不得重复执行'));
});
`
	if res, err := exec.Command(node, "--eval", script, src).CombinedOutput(); err != nil {
		t.Fatalf("enhance.js 视口延迟运行时验证失败: %v\n%s", err, res)
	}
}

// 同时命中三个组件，核对真实压缩产物。访客 URL 与第三方 DOM 不应改变业务交互。
func TestPublishedEnhancementsExcludeCanvas(t *testing.T) {
	js, err := enhanceScriptFor(htmlFeatures{"data-cookie-banner": {}, "data-sky-header": {}, "data-imgcarousel": {}}, enhanceSrcForTest(t), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"initCookieBanners", "initHeaderShells", "initImageCarousels", "wb:content-ready"} {
		if !strings.Contains(js, name) {
			t.Errorf("发布增强缺少 %q", name)
		}
	}
	for _, marker := range []string{"__WB_CANVAS__", "__WB_REINIT_ENHANCE__", "data-sky-id", `get("editor")`, "editor=1"} {
		if strings.Contains(js, marker) {
			t.Errorf("发布增强仍含编辑标记 %q", marker)
		}
	}
}
