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


let geometryInspector, geometryJournal, geometryEpoch;
const originalDocument = global.document;
const originalDOMParser = global.DOMParser;
const editors = [];
test.before(async () => {
    geometryInspector = await import('./geometry-inspector.js');
    geometryJournal = await import('./geometry-journal.js');
    geometryEpoch = await import('./geometry-epoch.js');
    // 数字语义不依赖布局；空测量文档仍让真实验收与日志完整结束。
    const measuredDocument = {
        fonts: { ready: Promise.resolve() }, images: [],
        documentElement: { clientHeight: 700 },
        body: { querySelectorAll() { return []; } },
        querySelectorAll() { return []; }
    };
    global.document = {
        getElementById() { return null; }, body: { append() {} },
        createElement() {
            return { style: {}, setAttribute() {}, remove() {}, contentDocument: measuredDocument,
                set srcdoc(value) { queueMicrotask(() => this.onload()); } };
        }
    };
    global.DOMParser = class {
        parseFromString() { return { querySelectorAll() { return []; }, documentElement: { outerHTML: '<html></html>' } }; }
    };
});
test.afterEach(async () => {
    for (const wb of editors.splice(0)) assert.equal(await geometryInspector.flushGeometryEdits(wb), true);
});
test.after(() => {
    if (originalDocument === undefined) delete global.document;
    else global.document = originalDocument;
    if (originalDOMParser === undefined) delete global.DOMParser;
    else global.DOMParser = originalDOMParser;
});

function numberEditor(props = {}) {
    const node = { id: 'list-1', type: 'core.productList', props };
    const panel = { contains: el => el.connected !== false, addEventListener() {}, querySelector() { return null; }, querySelectorAll() { return []; } };
    // 产物由 esbuild 生成：import 整句剥掉（引号已是双引号），导出是文末
    // `export { … };` 块；剥掉块后剩 `const inspectorMethods` —— vm 顶层 const
    // 不挂 context，改成 var。只换加载方式，断言不动。
    class HTMLInputElement {}
    const context = vm.createContext({
        console, WeakSet, Number, HTMLInputElement,
        canEditInspectorFields: geometryInspector.canEditInspectorFields,
        geometryField: geometryInspector.geometryField,
        commitGeometryEdit: geometryInspector.commitGeometryEdit,
        document: { getElementById: () => panel }
    });
    vm.runInContext(stripModuleSyntax(fs.readFileSync(__dirname + '/methods/controls/base.js', 'utf8')), context);
    vm.runInContext(stripModuleSyntax(fs.readFileSync(__dirname + '/methods/controls/catalog-controls.js', 'utf8')), context);
    vm.runInContext(stripModuleSyntax(fs.readFileSync(__dirname + '/methods/inspector.js', 'utf8')), context);
    const wb = {
        selectedId: node.id, doc: { root: [node] }, history: [], undoStack: [], redoStack: [],
        saveState: 'saved', device: 'desktop',
        findNode(id) { return this.doc.root.find(item => item.id === id) || null; },
        findParent() { return null; },
        snapshot() {
            geometryJournal.observeGeometrySnapshot(this);
            geometryEpoch.invalidateGeometry(this);
            this.history.push(JSON.stringify(this.findNode(node.id)));
            this.undoStack.push(JSON.stringify(this.doc));
            this.saveState = 'dirty';
        },
        applyLinkedFields() { return false; },
        fetchCanvasHTML() { return Promise.resolve('<html></html>'); },
        backupDoc() {}, syncInspector() {}, patchCanvas() {}, flushCanvas() {},
        renderTree() {}, refreshCanvas() {}, renderUI() {}, refreshFieldHints() {}
    };
    editors.push(wb);
    context.inspectorMethods.bindInspector.call(wb);
    function field(path, value) {
        return Object.assign(new HTMLInputElement(), {
            type: 'number', value, validity: { badInput: false },
            getAttribute(key) { return key === 'data-wb-path' ? path : key === 'data-wb-kind' ? 'number' : null; },
            hasAttribute(key) { return this.getAttribute(key) !== null; },
            closest() { return this; },
            querySelector() { return null; },
        });
    }
    return { wb, panel, node, field };
}

test('数值input及时进入草稿，后续change和失焦不重复历史', () => {
    const { wb, panel, node, field } = numberEditor();
    const input = field('pageSize', '2');
    panel.oninput({ target: input });
    assert.equal(wb.findNode(node.id).props.pageSize, 2);
    assert.equal(wb.saveState, 'dirty');
    assert.equal(wb.history.length, 1);
    assert.equal(JSON.parse(wb.history[0]).props.pageSize, undefined);
    panel.onchange({ target: input });
    panel.onfocusout({ target: input });
    assert.equal(wb.history.length, 1);
    assert.equal(JSON.parse(JSON.stringify(wb.findNode(node.id))).props.pageSize, 2);
});

test('嵌套数值支持负数和小数，不改写输入框原文本', () => {
    const { wb, panel, node, field } = numberEditor();
    const input = field('advanced.offset', '-1.250');
    panel.oninput({ target: input });
    assert.equal(wb.findNode(node.id).props.advanced.offset, -1.25);
    assert.equal(input.value, '-1.250');
});

test('半输入和IME中间态不提交，组合结束后提交有效数值', () => {
    const { wb, panel, node, field } = numberEditor({ pageSize: 8 });
    const input = field('pageSize', '');
    input.validity.badInput = true;
    panel.oninput({ target: input });
    panel.onchange({ target: input });
    panel.onfocusout({ target: input });
    assert.equal(wb.findNode(node.id).props.pageSize, 8);
    assert.equal(wb.history.length, 0);
    assert.equal(input.value, '');
    input.validity.badInput = false;
    input.value = '2';
    panel.oninput({ target: input, isComposing: true });
    panel.oncompositionstart({ target: input });
    panel.oninput({ target: input });
    panel.onchange({ target: input });
    assert.equal(wb.findNode(node.id).props.pageSize, 8);
    panel.oncompositionend({ target: input });
    panel.oninput({ target: input });
    assert.equal(wb.findNode(node.id).props.pageSize, 2);
    assert.equal(wb.history.length, 1);
});

test('清空在结束编辑时保留既有空字符串语义，不推断默认或必填', () => {
    const { wb, panel, node, field } = numberEditor({ pageSize: 8 });
    const input = field('pageSize', '');
    panel.oninput({ target: input });
    assert.equal(wb.findNode(node.id).props.pageSize, 8);
    panel.onfocusout({ target: input });
    panel.onchange({ target: input });
    assert.equal(wb.findNode(node.id).props.pageSize, '');
    assert.equal(wb.history.length, 1);
});

test('旧节点或已移除控件的迟到输入不得提交', () => {
    for (const invalidation of ['detached', 'selection', 'removed']) {
        const { wb, panel, node, field } = numberEditor({ pageSize: 8 });
        const input = field('pageSize', '2');
        if (invalidation === 'detached') input.connected = false;
        else if (invalidation === 'selection') wb.selectedId = 'other';
        else wb.doc.root = [];
        panel.oninput({ target: input });
        panel.onfocusout({ target: input });
        panel.onchange({ target: input });
        assert.equal(wb.history.length, 0);
        assert.equal(node.props.pageSize, 8);
    }
});

test('同一面板连续数值输入使用当前文档，返回初值同样提交', () => {
    const { wb, panel, node, field } = numberEditor({ pageSize: 8 });
    const input = field('pageSize', '2');
    for (const [index, value] of [2, 3, 8].entries()) {
        input.value = String(value);
        panel.oninput({ target: input });
        assert.equal(wb.findNode(node.id).props.pageSize, value);
        assert.equal(wb.history.length, index + 1);
        panel.onchange({ target: input });
        panel.onfocusout({ target: input });
        assert.equal(wb.history.length, index + 1);
    }
});

test('同ID当前节点外部更新后继续输入保留其它字段', () => {
    const { wb, panel, node, field } = numberEditor({ pageSize: 8, title: '原题' });
    const input = field('pageSize', '2');
    panel.oninput({ target: input });
    wb.doc = structuredClone(wb.doc);
    wb.findNode(node.id).props.title = '外部更新';
    input.value = '3';
    panel.oninput({ target: input });
    assert.equal(wb.findNode(node.id).props.pageSize, 3);
    assert.equal(wb.findNode(node.id).props.title, '外部更新');
    assert.equal(wb.history.length, 2);
});

test('属性面板延迟写入仅提交末值，销毁和脱离面板后不再回写', async t => {
    const { deferredFieldWrite } = await import('./methods/controls/base.js');
    const originalWindow = global.window;
    t.after(() => {
        if (originalWindow === undefined) delete global.window;
        else global.window = originalWindow;
    });
    const owner = new AbortController();
    const field = { isConnected: true };
    global.window = { WBUI: { mount(el, flag, setup) {
        assert.equal(el, field);
        setup(owner.signal);
    } } };
    const pending = deferredFieldWrite(field);
    const calls = [];
    const tick = () => new Promise(resolve => setTimeout(resolve, 5));
    pending.schedule(() => calls.push('old'), 0);
    pending.schedule(() => calls.push('new'), 0);
    await tick();
    pending.schedule(() => calls.push('cancelled'), 0);
    pending.cancel();
    await tick();
    pending.schedule(() => calls.push('disposed'), 0);
    owner.abort();
    pending.schedule(() => calls.push("late"), 0);
    await tick();
    global.window = {};
    field.isConnected = false;
    deferredFieldWrite(field).schedule(() => calls.push('detached'), 0);
    await tick();
    assert.deepEqual(calls, ['new']);
});

test('切换选中节点、面板卸载或节点重新锁定时拒绝旧控件回写', async () => {
    const {commit} = await import('./methods/controls/base.js');
    const node = {id:'a',props:{width:5}};
    const self = {selectedId:'b',findNode:()=>node, snapshot:()=>assert.fail('旧回调创建了历史')};
    const panel = {isConnected:true};
    const edit = () => commit({self,node,panel},'props.width',8);
    edit();
    self.selectedId = 'a';
    panel.isConnected = false;
    edit();
    panel.isConnected = true;
    self.findNode = () => ({...node,locked:true});
    edit();
    assert.equal(node.props.width,5);
});

test('锁定祖先保护普通数值字段，解锁后只记录新的修改', () => {
    const { wb, panel, node, field } = numberEditor({ pageSize: 8 });
    const parent = { id: 'container', type: 'core.container', locked: true };
    wb.findParent = id => id === node.id ? parent : null;
    const input = field('pageSize', '12');
    panel.oninput({ target: input });
    panel.onchange({ target: input });
    assert.equal(node.props.pageSize, 8);
    assert.equal(wb.history.length, 0);
    assert.equal(wb.saveState, 'saved');
    parent.locked = false;
    panel.oninput({ target: input });
    assert.equal(node.props.pageSize, 12);
    assert.equal(wb.history.length, 1);
});
