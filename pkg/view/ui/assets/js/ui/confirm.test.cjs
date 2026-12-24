// ui/confirm.js 的行为回归：确认框的「确定」回调必须由**点击**结算。
//
// 背景：原实现只靠 <dialog> 的 close 事件触发 onOk。实测 Edge 154（连空白页的
// dialog.close() 都不派发 close）会把回调静默吞掉，表现为「点保存并发布没反应」。
// 这里用故意不派发 close 的 dialog 桩复现该环境，断言：
//   1. 点击确定后回调执行，且对话框随之关闭；
//   2. 迟到的 close 事件不得再次执行回调；
//   3. 取消不执行回调，且下一次确认不残留上一次的动作。
//
// 桩只覆盖本控件用到的 DOM 表面：dialog 的 showModal/close/returnValue/querySelector，
// 以及四个子节点的 textContent/focus/addEventListener。innerHTML 不解析 —— 子节点
// 由 querySelector 按选择器直接返回。
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const SRC = fs.readFileSync(path.join(__dirname, 'confirm.js'), 'utf8');

function stubEl() {
    const listeners = {};
    return {
        textContent: '',
        addEventListener(type, fn) { (listeners[type] ||= []).push(fn); },
        fire(type, ev) { for (const fn of listeners[type] || []) fn(ev || {}); },
        focus() {},
        classList: { toggle() {}, add() {}, remove() {} },
    };
}

// makeDialog 造一个「永不派发 close」的 dialog 桩。
function makeDialog() {
    const listeners = {};
    const nodes = {
        '.wb-confirm-title': stubEl(),
        '.wb-confirm-msg': stubEl(),
        '.wb-confirm-ok': stubEl(),
        '.wb-confirm-cancel': stubEl(),
    };
    return {
        open: false,
        returnValue: '',
        nodes,
        set innerHTML(_v) {},
        setAttribute() {},
        classList: { toggle() {} },
        querySelector(sel) { return nodes[sel] || null; },
        addEventListener(type, fn) { (listeners[type] ||= []).push(fn); },
        showModal() { this.open = true; },
        close(v) { this.open = false; if (v !== undefined) this.returnValue = String(v); },
        fire(type, ev) { for (const fn of listeners[type] || []) fn(ev || {}); },
    };
}

function load() {
    const dlg = makeDialog();
    const document = {
        createElement() { return dlg; },
        body: { appendChild() {} },
        addEventListener() {},
    };
    const window = { WBUI: { controls: [], register() {} }, location: { href: '' }, document };
    vm.runInNewContext(SRC, {
        window, document,
        // 控件用 instanceof 收窄声明式路径；这里只测代码调用路径，构造器给空壳即可。
        Element: class {}, HTMLFormElement: class {}, HTMLButtonElement: class {},
        HTMLAnchorElement: class {}, HTMLInputElement: class {},
    });
    return { dlg, window };
}

test('点击确定即执行回调，不依赖 dialog 的 close 事件', () => {
    const { dlg, window } = load();
    let calls = 0;
    window.WBUI.confirm('确定发布？', () => { calls++; }, { title: '发布', ok: '保存并发布' });
    assert.equal(dlg.open, true, '确认框应已打开');
    assert.equal(dlg.nodes['.wb-confirm-ok'].textContent, '保存并发布');

    dlg.nodes['.wb-confirm-ok'].fire('click');
    assert.equal(calls, 1, '确定回调必须执行（该环境不派发 close）');

    // 正常浏览器里原生关闭会补一个 close 事件：不得重复执行。
    dlg.close('ok');
    dlg.fire('close');
    assert.equal(calls, 1, '迟到的 close 事件不得二次触发');
});

test('取消不执行回调，下一次确认不残留上一次动作', () => {
    const { dlg, window } = load();
    let first = 0, second = 0;
    window.WBUI.confirm('第一次', () => { first++; }, { title: 't' });
    dlg.nodes['.wb-confirm-cancel'].fire('click');
    assert.equal(first, 0, '取消不得执行回调');
    assert.equal(dlg.open, false, '取消应关闭确认框');

    window.WBUI.confirm('第二次', () => { second++; }, { title: 't' });
    dlg.nodes['.wb-confirm-ok'].fire('click');
    assert.equal(first, 0, '上一次的动作不得残留');
    assert.equal(second, 1);
});

test('取消按钮、Esc 和原生取消均只结算一次，迟到的关闭事件不影响下一次确认', () => {
    const { dlg, window } = load();
    let confirmed = 0, cancelled = 0;
    const ask = () => window.WBUI.confirm('覆盖冲突？', () => { confirmed++; }, {
        onCancel() { cancelled++; },
    });
    ask();
    dlg.nodes['.wb-confirm-cancel'].fire('click');
    assert.equal(cancelled, 1);
    dlg.fire('close');
    assert.equal(cancelled, 1);

    ask();
    dlg.fire('keydown', { key: 'Escape', preventDefault() {}, stopPropagation() {} });
    assert.equal(cancelled, 2);
    dlg.fire('cancel', { preventDefault() {} });
    assert.equal(cancelled, 2);
    assert.equal(confirmed, 0);

    ask();
    dlg.fire('cancel', { preventDefault() {} });
    assert.equal(cancelled, 3);
    ask();
    dlg.fire('close');
    dlg.nodes['.wb-confirm-ok'].fire('click');
    dlg.close('ok');
    dlg.fire('close');
    assert.equal(confirmed, 1);
    assert.equal(cancelled, 3);
});
