package templates

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkbenchShellLoadsSharedUI(t *testing.T) {
	set := newAdminTitleSet(t)
	for _, tc := range []struct {
		isBlock, isTemplate bool
		previewQS           string
	}{
		{false, false, ""},
		{true, false, ""},
		{false, true, "template=t1&entityType=product&entityId=e1&editor=1"},
	} {
		html, err := render(t, set, "workbench/layout", map[string]any{
			"title": "控件检查", "csrf_token": "test", "jsVer": "test",
			"isBlock": tc.isBlock, "isTemplate": tc.isTemplate, "previewQS": tc.previewQS,
			"pageId": "test-page", "document": `{}`, "meta": `{}`, "schemas": `{}`,
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`<body class="wb-body">`, `id="wb-main"`, `id="inspector-panel"`, `id="wb-canvas"`, `id="wb-save-draft"`, `id="wb-bootstrap"`, `/static/css/ui.min.css`} {
			if !strings.Contains(html, want) {
				t.Errorf("工作台整页缺少 %s", want)
			}
		}
		entry := `/static/js/ui/admin-ui.bundle.min.js`
		if strings.Count(html, entry) != 1 || strings.Index(html, entry) > strings.Index(html, `/static/js/editor-app/bundle.min.js`) {
			t.Fatal("工作台必须在自身入口前加载一次完整控件基座")
		}
	}
}

func TestUIAssetEntry(t *testing.T) {
	for _, path := range []string{"admin/layout.html", "workbench/layout.html"} {
		shell, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(shell), `{{include "../partials/ui_scripts.html"}}`) != 1 {
			t.Fatalf("%s 必须只经公共入口加载控件", path)
		}
	}
	entry := string([]byte(layeredTemplateSource(t, "partials/ui_scripts.html")))
	for _, want := range []string{"/static/js/ui/htmx.min.js", "/static/js/ui/admin-ui.bundle.min.js"} {
		if !strings.Contains(entry, want) {
			t.Fatalf("控件入口缺少 %s", want)
		}
	}
	if _, err := os.Stat(filepath.Join("..", "..", "internal/templates/static/js/ui/admin-ui.bundle.min.js")); err != nil {
		t.Fatalf("admin-ui bundle 未生成: %v", err)
	}
	if strings.Contains(entry, "site-data.js") || strings.Contains(entry, "site-catalog.js") || strings.Contains(entry, "site-product.js") || strings.Contains(entry, "site-variant.js") {
		t.Fatal("访客专用脚本不得留在全局 ui_scripts.html")
	}
}

func TestUIScanReportsFailureAndContinues(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("GOWP_REQUIRE_NODE") == "1" {
			t.Fatal("完整控件检查要求 Node")
		}
		t.Skip("缺少 Node")
	}
	assets := materializeAssets(t)
	script := `
const fs = require('node:fs'), vm = require('node:vm'), assert = require('node:assert/strict');
const ROOT = process.argv[1];
const events = [], logs = [];
const context = {
  window: {getComputedStyle: () => ({transitionDuration:'0.1s, 200ms', transitionDelay:'50ms'})},
  document: {dispatchEvent: e => events.push(e)},
  console: {error: (...args) => logs.push(args)},
  CustomEvent: class { constructor(type, options) { this.type=type; this.detail=options.detail; } }
};
vm.runInNewContext(fs.readFileSync(ROOT + '/js/ui/_util.js','utf8'), context);
const ui=context.window.WBUI, scope={}, failure=new Error('故意损坏一个控件');
let called=0;
ui.register(() => {throw failure;});
ui.register(got => {assert.equal(got,scope); called++;});
const errors=ui.scan(scope);
assert.equal(errors.length,1); assert.equal(errors[0],failure);
assert.equal(called,1); assert.equal(logs.length,1);
assert.equal(events[0].type,'wbui:error'); assert.equal(events[0].detail.error,failure);
assert.equal(ui.transitionTime({}),250);
context.window.getComputedStyle=()=>({transitionDuration:'0s',transitionDelay:'0s'});
assert.equal(ui.transitionTime({}),0);
let disposed=0;
ui.register(()=>{},()=>{throw failure;});
ui.register(()=>{},got=>{assert.equal(got,scope); disposed++;});
const disposalErrors=ui.dispose(scope);
assert.equal(disposalErrors.length,1); assert.equal(disposalErrors[0],failure);
assert.equal(disposed,1); assert.equal(logs.length,2);
assert.equal(events[1].type,'wbui:error'); assert.equal(events[1].detail.scope,scope);
`
	if out, err := exec.Command(node, "--eval", script, assets).CombinedOutput(); err != nil {
		t.Fatalf("基座异常可观测性/动效时间契约失败: %v\n%s", err, out)
	}
}

func TestProductCategoryTreeSelectionSync(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("GOWP_REQUIRE_NODE") == "1" {
			t.Fatal("分类树勾选态检查要求 Node")
		}
		t.Skip("缺少 Node")
	}
	assets := materializeAssets(t)
	script := `
const fs = require('node:fs'), vm = require('node:vm'), assert = require('node:assert/strict');
const ROOT = process.argv[1];
// 控件用 instanceof 收窄事件目标（浏览器里这些构造函数恒存在）；桩必须挂上构造链。
class DomNode {}
class DomElement extends DomNode {}
class DomHTMLElement extends DomElement {};
const handlers = {};
const bar = {hidden: true};
const count = {dataset: {bulkTemplate: '已选 {n} 项'}, textContent: ''};
const all = {checked: false, indeterminate: false};
const marked = [];
const row = {classList: {toggle: (cls, on) => marked.push([cls, on])}};
const makeBox = checked => Object.setPrototypeOf({
  checked, disabled: false,
  matches: selector => selector.includes('data-check-item'),
  closest: selector => selector === '[data-category-tree-form]' ? form : (selector === '[data-category-row]' ? row : null)
}, DomHTMLElement.prototype);
const boxes = [makeBox(true), makeBox(false)];
const form = {
  querySelectorAll: selector => selector === '[data-check-item]' ? boxes : [],
  querySelector: selector => selector === '[data-check-all]' ? all
    : (selector === '[data-bulk-bar]' ? bar : (selector === '[data-bulk-count]' ? count : null))
};
const document = {addEventListener: (type, fn) => { handlers[type] = fn; }};
vm.runInNewContext(fs.readFileSync(ROOT + '/js/ui/product-category-tree.js', 'utf8'), {Node: DomNode, Element: DomElement, HTMLElement: DomHTMLElement, document, window: {}});
assert.ok(!handlers.keydown, '展开 / 折叠已退役，键盘监听不该还在');
handlers.change({target: boxes[0], stopPropagation: () => {}});
assert.equal(count.textContent, '已选 1 项', '批量条计数没有跟着勾选走');
assert.equal(bar.hidden, false, '勾选后批量条应显示');
assert.equal(all.indeterminate, true, '部分勾选应是半选态');
assert.deepEqual(marked[0], ['is-selected', true], '选中行没有标记');
`
	if out, err := exec.Command(node, "--eval", script, assets).CombinedOutput(); err != nil {
		t.Fatalf("分类树勾选态契约失败: %v\n%s", err, out)
	}
}

// 声明式微控件（T54-B）：四个属性各自一个脚本，必须经公共入口加载且排在扫描入口之前，
// 产物必须真实存在 —— 只登记脚本却没构建，会在运行期静默 404，属性全部失效。
func TestUIMicroControlsLoaded(t *testing.T) {
	bundlePath := filepath.Join("..", "..", "internal/templates/static/js/ui/admin-ui.bundle.min.js")
	info, err := os.Stat(bundlePath)
	if err != nil || info.Size() == 0 {
		t.Fatal("admin-ui bundle 未生成或为空")
	}
	entry := string([]byte(layeredTemplateSource(t, "partials/ui_scripts.html")))
	if !strings.Contains(entry, "/static/js/ui/admin-ui.bundle.min.js") {
		t.Fatal("入口未加载 admin-ui bundle")
	}
	bundle, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"dirty-guard", "data-toggle-target", "data-check-count", "data-copy"} {
		if !strings.Contains(string(bundle), marker) {
			t.Errorf("bundle 缺少微控件实现 %q", marker)
		}
	}
}
