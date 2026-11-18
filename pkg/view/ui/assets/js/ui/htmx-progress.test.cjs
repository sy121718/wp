// Run with: node --test pkg/view/ui/assets/js/ui/htmx-progress.test.cjs
//
// 公共进度控件的生命周期契约：只经 document 级 htmx 事件工作（不调 htmx API），
// 并发只显示一条、finally 覆盖取消/超时/网络失败、被 write-base 认领的请求只计数
// 不碰 aria-busy、错误 toast 同一 ctx 只发一次。
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const SRC = path.join(__dirname, 'htmx-progress.js');

function makeBar() {
    const attrs = {};
    return {
        hidden: true,
        getAttribute(name) { return Object.prototype.hasOwnProperty.call(attrs, name) ? attrs[name] : null; },
        // hidden 是反射属性：真实 DOM 里 setAttribute('hidden','') 即 hidden=true，
        // removeAttribute 即 hidden=false。桩必须同形，否则进度收尾断言全部失真。
        setAttribute(name, value) { attrs[name] = String(value); if (name === 'hidden') this.hidden = true; },
        removeAttribute(name) { delete attrs[name]; if (name === 'hidden') this.hidden = false; },
        attrs,
    };
}

function makeElement(id) {
    const classes = new Set();
    return {
        nodeType: 1,
        id: id || '',
        tagName: 'BUTTON',
        type: 'submit',
        disabled: false,
        attrs: {},
        classList: {
            add(c) { classes.add(c); },
            remove(c) { classes.delete(c); },
            contains(c) { return classes.has(c); },
        },
        hasAttribute(name) { return Object.prototype.hasOwnProperty.call(this.attrs, name); },
        setAttribute(name, value) { this.attrs[name] = String(value); },
        removeAttribute(name) { delete this.attrs[name]; },
        getAttribute(name) { return Object.prototype.hasOwnProperty.call(this.attrs, name) ? this.attrs[name] : null; },
        querySelector() { return null; },
        classes,
    };
}

function newSandbox({ withBar = true, withBusy = true, withToast = true } = {}) {
    const listeners = {};
    const bar = makeBar();
    const toasts = [];
    const busy = [];
    const sb = {
        listeners, bar, toasts, busy,
        document: {
            querySelector(sel) { return withBar && sel === '[data-hx-progress]' ? bar : null; },
            addEventListener(type, fn) { (listeners[type] = listeners[type] || []).push(fn); },
        },
        DOMParser: class {
            parseFromString(text) {
                return { body: { textContent: String(text).replace(/<[^>]*>/g, '') } };
            }
        },
    };
    sb.window = sb;
    sb.WBUI = {};
    if (withBusy) {
        sb.WBUI.busy = btn => {
            busy.push(btn);
            btn.classList.add('is-busy');
            btn.setAttribute('aria-busy', 'true');
            return () => {
                btn.classList.remove('is-busy');
                btn.removeAttribute('aria-busy');
            };
        };
    }
    if (withToast) {
        sb.WBUI.toast = (text, opts) => toasts.push({ text, type: opts && opts.type });
    }
    // 写基座认领表：测试里用 ctx.claimed 表示是否被认领。
    sb.WBUI.writeBase = { owns: ctx => !!(ctx && ctx.claimed) };

    vm.runInNewContext(fs.readFileSync(SRC, 'utf8'), sb);
    return sb;
}

function fire(sb, type, ctx) {
    for (const fn of sb.listeners[type] || []) fn({ detail: { ctx } });
}

test('导入一次即挂载，重复执行不叠第二套监听', () => {
    const sb = newSandbox();
    const before = sb.listeners['htmx:before:request'].length;
    vm.runInNewContext(fs.readFileSync(SRC, 'utf8'), sb);
    assert.equal(sb.listeners['htmx:before:request'].length, before);
});

test('并发请求只显示一条进度，最后一个 finally 才隐藏', () => {
    const sb = newSandbox();
    const a = makeElement('a');
    const b = makeElement('b');
    const ca = { sourceElement: a };
    const cb = { sourceElement: b };

    fire(sb, 'htmx:before:request', ca);
    fire(sb, 'htmx:before:request', cb);
    assert.equal(sb.bar.hidden, false, '并发期间进度条应可见');
    assert.equal(a.attrs['aria-busy'], 'true');
    assert.equal(b.attrs['aria-busy'], 'true');

    fire(sb, 'htmx:finally:request', ca);
    assert.equal(sb.bar.hidden, false, '仍有一个请求在飞，进度条不能隐藏');
    assert.equal(a.attrs['aria-busy'], undefined, '先结束的请求要恢复自身忙碌态');
    assert.equal(b.attrs['aria-busy'], 'true');

    fire(sb, 'htmx:finally:request', cb);
    assert.equal(sb.bar.hidden, true);
    assert.equal(b.attrs['aria-busy'], undefined);
});

test('同一 ctx 的重复 before 事件不重复计数', () => {
    const sb = newSandbox();
    const el = makeElement('x');
    const ctx = { sourceElement: el };
    fire(sb, 'htmx:before:request', ctx);
    fire(sb, 'htmx:before:request', ctx);
    fire(sb, 'htmx:finally:request', ctx);
    assert.equal(sb.bar.hidden, true, '重复 before 不能让计数多出来一条悬挂');
});

test('未开始的请求在 finally 上不扣减别的请求计数', () => {
    const sb = newSandbox();
    const a = makeElement('a');
    const b = makeElement('b');
    const ca = { sourceElement: a };
    fire(sb, 'htmx:before:request', ca);
    // b 从未 before，却被 finally 收尾（异常路径）：不能把 a 的计数清掉。
    fire(sb, 'htmx:finally:request', { sourceElement: b });
    assert.equal(sb.bar.hidden, false);
    fire(sb, 'htmx:finally:request', ca);
    assert.equal(sb.bar.hidden, true);
});

test('被 write-base 认领的请求只计数，不碰 aria-busy，也不发 toast', () => {
    const sb = newSandbox();
    const el = makeElement('owned');
    const ctx = { claimed: true, sourceElement: el, response: { status: 422 }, text: '<p>rejected</p>' };

    fire(sb, 'htmx:before:request', ctx);
    assert.equal(sb.bar.hidden, false, '认领请求也要计入页面进度');
    assert.equal(el.attrs['aria-busy'], undefined, '认领请求的 aria-busy 归 write-base');
    assert.equal(el.classes.has('is-busy'), false);

    fire(sb, 'htmx:response:error', ctx);
    assert.equal(sb.toasts.length, 0, '认领请求的失败区与提示归 write-base');

    fire(sb, 'htmx:finally:request', ctx);
    assert.equal(sb.bar.hidden, true);
    assert.equal(el.attrs['aria-busy'], undefined);
});

test('未认领请求失败：response:error 只提示一次，文案取 data-msg-error', () => {
    const sb = newSandbox();
    sb.bar.setAttribute('data-msg-error', '服务端失败了');
    const el = makeElement('f');
    const ctx = { sourceElement: el, response: { status: 500 }, text: '<div role="alert">锅在这儿</div>' };
    fire(sb, 'htmx:before:request', ctx);
    fire(sb, 'htmx:response:error', ctx);
    fire(sb, 'htmx:error', ctx); // 同一 ctx 的第二个错误事件不能再提示
    assert.equal(sb.toasts.length, 1, '错误 toast 不得重复');
    assert.equal(sb.toasts[0].type, 'error');
    assert.match(sb.toasts[0].text, /锅在这儿/);
    assert.match(sb.toasts[0].text, /服务端失败了/);
    fire(sb, 'htmx:finally:request', ctx);
    assert.equal(el.attrs['aria-busy'], undefined);
});

test('无 ctx.response 的网络失败回退网络文案；JSON 正文取 message', () => {
    const sb = newSandbox();
    const ctx = { sourceElement: makeElement('n'), text: '{"message":"额度不足"}' };
    fire(sb, 'htmx:error', ctx);
    assert.equal(sb.toasts.length, 1);
    assert.match(sb.toasts[0].text, /额度不足/);
    assert.match(sb.toasts[0].text, /网络异常，请求未送达/);
});

test('htmx:error 统一走网络失败文案（v4 的 timeout 也在这里，无 htmx:timeout 事件）', () => {
    const sb = newSandbox();
    const ctx = { sourceElement: makeElement('t') };
    fire(sb, 'htmx:error', ctx);
    assert.equal(sb.toasts.length, 1);
    assert.match(sb.toasts[0].text, /网络异常，请求未送达/);
});

test('没有进度节点：全部路径 no-op 且不抛错', () => {
    const sb = newSandbox({ withBar: false });
    const el = makeElement('z');
    const ctx = { sourceElement: el, text: '<p>boom</p>', response: { status: 500 } };
    assert.doesNotThrow(() => {
        fire(sb, 'htmx:before:request', ctx);
        fire(sb, 'htmx:response:error', ctx);
        fire(sb, 'htmx:finally:request', ctx);
    });
    assert.equal(el.attrs['aria-busy'], undefined);
    assert.equal(sb.toasts.length, 1, '没有进度节点也应给失败提示');
});

test('没有 WBUI.busy / WBUI.toast 的环境退回自带忙碌态，不抛错', () => {
    const sb = newSandbox({ withBusy: false, withToast: false });
    const el = makeElement('b');
    const ctx = { sourceElement: el, text: '<p>err</p>', response: { status: 500 } };
    assert.doesNotThrow(() => {
        fire(sb, 'htmx:before:request', ctx);
        fire(sb, 'htmx:response:error', ctx);
        fire(sb, 'htmx:finally:request', ctx);
    });
    assert.equal(el.attrs['aria-busy'], undefined);
    assert.equal(el.classes.has('is-busy'), false);
});

test('触发元素在表单内时忙碌态落在提交按钮上', () => {
    const sb = newSandbox();
    const btn = makeElement('submit');
    const form = {
        nodeType: 1,
        tagName: 'FORM',
        querySelector() { return btn; },
        classList: { add() {}, remove() {} },
    };
    const ctx = { sourceElement: form };
    fire(sb, 'htmx:before:request', ctx);
    assert.equal(btn.attrs['aria-busy'], 'true');
    fire(sb, 'htmx:finally:request', ctx);
    assert.equal(btn.attrs['aria-busy'], undefined);
});
