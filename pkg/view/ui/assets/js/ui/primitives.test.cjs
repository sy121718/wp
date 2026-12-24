'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function createHarness() {
    const docListeners = {};
    const docEl = {
        clientWidth: 1024,
        clientHeight: 768,
        contains() { return true; }
    };
    const body = {
        contains() { return true; }
    };

    class MockElement {
        constructor(tagName) {
            this.tagName = tagName;
            this.attrs = {};
            this.style = {};
            this.listeners = {};
            this.children = [];
            this.parentNode = null;
            this.hidden = false;
            this.disabled = false;
            this.isConnected = true;
            this.focused = false;
            this.rect = { left: 100, top: 100, right: 220, bottom: 132, width: 120, height: 32 };
        }
        setAttribute(k, v) { this.attrs[k] = String(v); }
        getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; }
        hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); }
        removeAttribute(k) { delete this.attrs[k]; }
        addEventListener(type, fn, opts) {
            const list = this.listeners[type] || (this.listeners[type] = []);
            list.push(fn);
            if (opts && opts.signal) {
                opts.signal.addEventListener('abort', () => {
                    const idx = list.indexOf(fn);
                    if (idx >= 0) list.splice(idx, 1);
                });
            }
        }
        querySelectorAll() { return this.children.flatMap(c => [c, ...c.querySelectorAll()]); }
        contains(node) {
            if (node === this) return true;
            return this.children.some((c) => c.contains(node));
        }
        appendChild(child) {
            child.parentNode = this;
            this.children.push(child);
            return child;
        }
        getBoundingClientRect() { return this.rect; }
        focus() { this.focused = true; }
    }

    const document = {
        documentElement: docEl,
        body,
        addEventListener(type, fn) {
            (docListeners[type] || (docListeners[type] = [])).push(fn);
        },
        dispatchEvent(ev) {
            for (const fn of (docListeners[ev.type] || [])) {
                fn(ev);
            }
        }
    };

    const windowObj = {
        innerWidth: 1024,
        innerHeight: 768,
        document,
    };
    windowObj.window = windowObj;

    const ctx = vm.createContext({
        window: windowObj,
        document,
        Element: MockElement,
        HTMLElement: MockElement,
        Node: MockElement,
        AbortController,
        WeakMap,
        Map,
        Set,
        CustomEvent: class CustomEvent { constructor(type, init) { this.type = type; this.detail = init?.detail; } },
        console,
        Math,
        Object
    });

    for (const file of ['_util.js', 'primitives.js']) vm.runInContext(fs.readFileSync(path.join(__dirname, file), 'utf8'), ctx);
    return { WBUI: ctx.window.WBUI, document, MockElement };
}

// 1. WBUI.layer 叠层栈：Esc 与点外只关栈顶，逐层退栈。
{
    const { WBUI, document, MockElement } = createHarness();
    const calls = [];
    const trigger1 = new MockElement('button');
    const panel1 = new MockElement('div');
    const trigger2 = new MockElement('button');
    const panel2 = new MockElement('div');

    WBUI.layer.push('drawer', {
        element: panel1,
        trigger: trigger1,
        onDismiss: (r) => calls.push('drawer:' + r)
    });
    WBUI.layer.push('dropdown', {
        element: panel2,
        trigger: trigger2,
        onDismiss: (r) => calls.push('dropdown:' + r)
    });

    assert.equal(WBUI.layer.size(), 2);
    assert.equal(WBUI.layer.isTop('dropdown'), true);

    let prevented = false;
    let stopped = false;
    document.dispatchEvent({
        type: 'keydown',
        key: 'Escape',
        preventDefault() { prevented = true; },
        stopPropagation() { stopped = true; }
    });
    assert.equal(prevented, true);
    assert.equal(stopped, true);
    assert.deepEqual(calls, ['dropdown:escape']);
    assert.equal(trigger2.focused, true);
    assert.equal(WBUI.layer.size(), 1);
    assert.equal(WBUI.layer.isTop('drawer'), true);

    const outside = new MockElement('div');
    document.dispatchEvent({ type: 'pointerdown', target: outside });
    assert.deepEqual(calls, ['dropdown:escape', 'drawer:outside']);
    assert.equal(WBUI.layer.size(), 0);
}

// 2. WBUI.mount + WBUI.dispose 自动触发 AbortSignal。
{
    const { WBUI, MockElement } = createHarness();
    const host = new MockElement('div');
    const child = new MockElement('button');
    host.appendChild(child);

    let aborted = false;
    let clicks = 0;
    const ok1 = WBUI.mount(child, 'Demo', (signal) => {
        signal.addEventListener('abort', () => { aborted = true; });
        child.addEventListener('click', () => { clicks++; }, { signal });
    });
    const ok2 = WBUI.mount(child, 'Demo', () => { clicks = 999; });
    assert.equal(ok1, true);
    assert.equal(ok2, false);
    child.listeners.click.forEach((fn) => fn({}));
    assert.equal(clicks, 1);

    WBUI.dispose(host);
    assert.equal(aborted, true);
    assert.equal(child.listeners.click.length, 0);
}

// 3. WBUI.roving：跳过 disabled/hidden，Home/End 精确跳转。
{
    const { WBUI, MockElement } = createHarness();
    const a = new MockElement('button');
    const b = new MockElement('button'); b.disabled = true;
    const c = new MockElement('button'); c.hidden = true;
    const d = new MockElement('button');
    const items = [a, b, c, d];

    assert.equal(WBUI.roving(items, a, 'ArrowDown', { orientation: 'vertical' }), d);
    assert.equal(WBUI.roving(items, d, 'ArrowDown', { orientation: 'vertical', loop: true }), a);
    assert.equal(WBUI.roving(items, d, 'Home'), a);
    assert.equal(WBUI.roving(items, a, 'End'), d);
}

// 4. WBUI.popover：底部空间不足时自动翻转至上方并标记 data-side="top"。
{
    const { WBUI, MockElement } = createHarness();
    const trigger = new MockElement('button');
    trigger.rect = { left: 950, top: 700, right: 1010, bottom: 732, width: 60, height: 32 };
    const panel = new MockElement('div');
    panel.rect = { left: 0, top: 0, right: 200, bottom: 180, width: 200, height: 180 };
    let popped = false;
    panel.showPopover = () => { popped = true; };
    panel.hidePopover = () => { popped = false; };

    WBUI.popover.open(trigger, panel, { align: 'end', gap: 4, edge: 8 });
    assert.equal(popped, true);
    assert.equal(panel.getAttribute('popover'), 'manual');
    assert.equal(panel.getAttribute('data-state'), 'open');
    assert.equal(panel.getAttribute('data-side'), 'top');
    assert.equal(panel.getAttribute('data-align'), 'end');
    assert.ok(parseInt(panel.style.left, 10) <= 1024 - 8 - 200);

    WBUI.popover.close(panel);
    assert.equal(popped, false);
    assert.equal(panel.hidden, true);
    assert.equal(panel.getAttribute('data-state'), 'closed');
    assert.equal(panel.getAttribute('data-side'), null);
    assert.equal(panel.getAttribute('data-align'), null);
}

// 5. WBUI.motion：无动画同步收尾、活跃动画等 finished 收尾，以及 cancel 打断不触发旧回调。
(async () => {
    const { WBUI, MockElement } = createHarness();
    const elSync = new MockElement('div');
    let syncDone = 0;
    WBUI.motion.close(elSync, () => { syncDone++; });
    assert.equal(syncDone, 1, '无 getComputedStyle 环境应同步完成关闭');

    // 构造支持 getComputedStyle 与 getAnimations 的异步退场场景。
    const winWithAnim = {
        innerWidth: 1024,
        innerHeight: 768,
        getComputedStyle: () => ({ transitionDuration: '200ms', transitionDelay: '0ms' }),
        setTimeout,
        clearTimeout,
        document: {
            documentElement: { clientWidth: 1024, clientHeight: 768, contains: () => true },
            body: { contains: () => true },
            addEventListener() {},
            dispatchEvent() {}
        },
        WBUI: {
            controls: [],
            register(init, dispose) { this.controls.push(init); if (dispose) this.disposers = [...(this.disposers || []), dispose]; },
            transitionTime: () => 200
        }
    };
    winWithAnim.window = winWithAnim;
    const ctx2 = vm.createContext({
        window: winWithAnim,
        document: winWithAnim.document,
        Element: MockElement,
        HTMLElement: MockElement,
        Node: MockElement,
        AbortController,
        WeakMap,
        Map,
        Set,
        Promise,
        CustomEvent: class CustomEvent { constructor(type, init) { this.type = type; this.detail = init?.detail; } },
        console,
        Math,
        Object
    });
    vm.runInContext(fs.readFileSync(path.join(__dirname, 'primitives.js'), 'utf8'), ctx2);
    const motion = ctx2.window.WBUI.motion;

    let resolveAnim;
    const panel = new MockElement('div');
    panel.getAnimations = () => [{ finished: new Promise((res) => { resolveAnim = res; }) }];
    let asyncDone = 0;
    motion.close(panel, () => { asyncDone++; });
    assert.equal(panel.hasAttribute('data-closing'), true);
    assert.equal(asyncDone, 0);
    resolveAnim();
    await new Promise((r) => setTimeout(r, 20));
    assert.equal(asyncDone, 1);
    assert.equal(panel.hasAttribute('data-closing'), false);

    // cancel 打断退场：旧动画结束后不得执行旧回调。
    let resolveStale;
    panel.getAnimations = () => [{ finished: new Promise((res) => { resolveStale = res; }) }];
    let staleCalls = 0;
    motion.close(panel, () => { staleCalls++; });
    assert.equal(panel.hasAttribute('data-closing'), true);
    motion.cancel(panel);
    assert.equal(panel.hasAttribute('data-closing'), false);
    resolveStale();
    await new Promise((r) => setTimeout(r, 20));
    assert.equal(staleCalls, 0);

    console.log('✓ primitives.test.cjs 全部通过');
})();

// 批量释放先摘除整棵子树，旧释放句柄及回调都不能破坏新实例。
{
    const { WBUI, MockElement } = createHarness();
    const host = new MockElement('div'), child = new MockElement('input'), other = new MockElement('input');
    other.isConnected = false;
    host.appendChild(child);
    let stale, current, outside, original;
    WBUI.mount(other, 'a', signal => { outside = signal; });
    WBUI.mount(host, 'a', signal => signal.addEventListener('abort', () => {
        WBUI.mount(child, 'a', next => { current = next; });
    }));
    WBUI.mount(child, 'a', (signal, release) => { stale = release; original = signal; });
    WBUI.dispose(host);
    stale();
    assert.equal(original.aborted, true);
    assert.equal(current.aborted, false);
    assert.equal(outside.aborted, false);
    WBUI.dispose(child);
    assert.equal(current.aborted, true);
    assert.throws(() => WBUI.mount(child, 'a', () => { throw Error('setup'); }), /setup/);
    const owner = new AbortController();
    assert.equal(WBUI.mount(child, 'a', signal => { current = signal; }, owner.signal), true);
    owner.abort();
    assert.equal(current.aborted, true);
    assert.equal(WBUI.mount(child, 'a', () => {}, owner.signal), false);
}
