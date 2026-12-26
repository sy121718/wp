/* diagnostics-panel.test.cjs — 检查面板的触发与节点跳转（node:test + vm，无浏览器）。
 *
 * 覆盖三件真实行为：
 *   1. 打开面板时提交一次检查表单，由写基座带当前文档请求；
 *   2. 点带 data-wb-node 的问题项复用 wb.select(nodeId)，不重造选择器；
 *   3. 面板外壳只绑定一次监听：片段整块替换后仍能点击，且不累积监听器。
 *
 * 运行：node --test internal/templates/static/js/editor-app/diagnostics-panel.test.cjs
 */
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function stripModuleSyntax(src) {
    const exported = [];
    const body = src
        .replace(/\bimport\s*\{([\s\S]*?)\}\s*from\s*["'][^"']+["']\s*;?/g, function (_, bindings) {
            return bindings.split(',').map(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                return m ? 'var ' + m[2] + ' = typeof ' + m[1] + ' !== "undefined" ? ' + m[1] + ' : undefined;' : '';
            }).join('');
        })
        .replace(/\bexport\s*\{([\s\S]*?)\}\s*;?/g, function (_, list) {
            list.split(',').forEach(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                if (m) exported.push([m[2], m[1]]);
                else if (part.trim()) exported.push([part.trim(), part.trim()]);
            });
            return '';
        })
        .replace(/\bexport\s+(?=(?:async\s+)?(?:function|const|var|let|class)\b)/g, '');
    const assign = exported.map(function (pair) {
        return 'globalThis[' + JSON.stringify(pair[0]) + ']=' + pair[1] + ';';
    }).join('');
    return '(function(){\n' + body + '\n' + assign + '\n})();';
}


// 极简 DOM：只实现 app-panels 用到的 part。
class Element {
    constructor(tag) {
        this.tagName = tag.toUpperCase();
        this.children = [];
        this.parent = null;
        this.id = '';
        this.events = {};
        this.attributes = {};
        this.firstChild = null;
        this.innerHTML = '';
        this.hidden = false;
    }
    append(...nodes) { nodes.forEach(n => { n.parent = this; this.children.push(n); this.firstChild = this.firstChild || n; }); }
    appendChild(n) { this.append(n); }
    addEventListener(k, fn) { (this.events[k] ||= []).push(fn); }
    getAttribute(k) { return this.attributes[k] ?? null; }
    setAttribute(k, v) { this.attributes[k] = v; }
    querySelector() { return null; }
    querySelectorAll() { return []; }
    closest(selector) {
        for (let node = this; node; node = node.parent) {
            if (selector === '[data-wb-node]' && node.attributes['data-wb-node'] !== undefined) return node;
        }
        return null;
    }
    fire(k, event = {}) { (this.events[k] || []).forEach(fn => fn(event)); }
}

function setup() {
    const body = new Element('body');
    const panelBody = new Element('div');
    panelBody.id = 'wb-diagnostics-body';
    const run = new Element('button');
    run.id = 'wb-diagnostics-run';
    body.append(panelBody, run);
    class HTMLFormElement extends Element {
        requestSubmit() { triggered.push(this.id); }
    }
    const form = new HTMLFormElement('form');
    form.id = 'wb-diagnostics-form';
    const document = {
        body,
        getElementById(id) {
            if (id === form.id) return form;
            if (id === 'wb-diagnostics-body') return panelBody;
            if (id === 'wb-diagnostics-run') return run;
            return null;
        },
        querySelector() { return null; },
        querySelectorAll() { return []; },
        createElement: tag => new Element(tag),
    };
    const triggered = [];
    class CustomEvent { constructor(type, opts) { this.type = type; this.bubbles = !!opts?.bubbles; } }
    const selected = [];
    const self = { doc: { settings: {}, root: [] }, select: id => selected.push(id) };
    // Element 也要注入：来源用 `instanceof Element` 收窄事件目标，vm 里没有 DOM 全局。
    const sandbox = vm.createContext({ document, window: {}, CustomEvent, Element, HTMLFormElement, console });
    const source = stripModuleSyntax(fs.readFileSync(__dirname + '/methods/app-panels.js', 'utf8'));
    Object.assign(sandbox, require('../../../../../pkg/builder/editor/assets/js/editor/i18n.js'));
    sandbox.showPanelMessage = (host, text) => { host.textContent = text; };
    sandbox.meta = {};
    sandbox.clone = v => v;
    sandbox.wbColorPicker = () => new Element('div');
    vm.runInContext(source + '\nthis.appPanelMethods = appPanelMethods;', sandbox);
    self.renderDiagnosticsPanel = sandbox.appPanelMethods.renderDiagnosticsPanel;
    return { self, panelBody, run, triggered, selected };
}

test('打开检查面板只提交一次表单', () => {
    const e = setup();
    e.self.renderDiagnosticsPanel();
    assert.deepEqual(e.triggered, ['wb-diagnostics-form']);
    // 绑定标记已改为模块内 WeakSet（不再挂在元素属性上）：以「监听只挂一次」的可观察结果为判据。
    assert.equal((e.panelBody.events.click || []).length, 1);
    assert.equal((e.run.events.click || []).length, 1);
});

test('点问题项复用既有节点选中，不重造选择器', () => {
    const e = setup();
    e.self.renderDiagnosticsPanel();

    const item = new Element('li');
    item.setAttribute('data-wb-node', 'node-1');
    item.parent = e.panelBody;
    const target = new Element('span');
    target.parent = item;
    e.panelBody.fire('click', { target });
    assert.deepEqual(e.selected, ['node-1']);
});

test('外壳监听只绑定一次，重复打开不累积', () => {
    const e = setup();
    e.self.renderDiagnosticsPanel();
    e.self.renderDiagnosticsPanel();
    assert.equal((e.panelBody.events.click || []).length, 1);
    assert.equal((e.run.events.click || []).length, 1);
    assert.deepEqual(e.triggered, ['wb-diagnostics-form', 'wb-diagnostics-form']);
});
