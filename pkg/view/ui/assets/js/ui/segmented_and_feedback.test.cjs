'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function createFeedbackHarness() {
    let now = 1000;
    let nextTimerId = 1;
    const timers = new Map();
    const docListeners = new Map();

    class MockStyle {
        constructor() { this.map = new Map(); }
        setProperty(k, v) { this.map.set(k, String(v)); }
        getPropertyValue(k) { return this.map.get(k) || ''; }
        removeProperty(k) { this.map.delete(k); }
    }

    class MockClassList {
        constructor() { this.set = new Set(); }
        add(c) { this.set.add(c); }
        remove(c) { this.set.delete(c); }
        contains(c) { return this.set.has(c); }
    }

    class MockElement {
        constructor(tagName = 'div') {
            this.tagName = tagName.toUpperCase();
            this.className = '';
            this.classList = new MockClassList();
            this.attrs = new Map();
            this.dataset = {};
            this.style = new MockStyle();
            this.children = [];
            this.parentNode = null;
            this.listeners = new Map();
            this.textContent = '';
            this.checked = false;
            this.type = '';
            this.offsetLeft = 0;
            this.offsetTop = 2;
            this.offsetWidth = 64;
            this.offsetHeight = 30;
        }
        setAttribute(k, v) {
            this.attrs.set(k, String(v));
            if (k === 'class') {
                this.className = String(v);
            }
        }
        getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
        hasAttribute(k) { return this.attrs.has(k); }
        removeAttribute(k) { this.attrs.delete(k); }
        appendChild(child) {
            child.parentNode = this;
            this.children.push(child);
            return child;
        }
        removeChild(child) {
            const idx = this.children.indexOf(child);
            if (idx >= 0) {
                this.children.splice(idx, 1);
                child.parentNode = null;
            }
            return child;
        }
        contains(node) {
            if (node === this) return true;
            return this.children.some((c) => c.contains(node));
        }
        closest(sel) {
            let cur = this;
            while (cur) {
                if (sel === '.wb-seg-item' && cur.className.split(/\s+/).includes('wb-seg-item')) {
                    return cur;
                }
                cur = cur.parentNode;
            }
            return null;
        }
        querySelectorAll(sel) {
            const hasClass = (node, cls) => String(node.className || '').split(/\s+/).includes(cls);
            const out = [];
            const walk = (node) => {
                for (const c of node.children) {
                    if (sel === 'input[type="radio"]' && c.tagName === 'INPUT' && c.type === 'radio') out.push(c);
                    else if (sel === '.wb-toast' && hasClass(c, 'wb-toast')) out.push(c);
                    else if (sel === '.wb-toast:not(.is-leaving)' && hasClass(c, 'wb-toast') && !c.classList.contains('is-leaving')) out.push(c);
                    walk(c);
                }
            };
            walk(this);
            return out;
        }
        querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
        addEventListener(type, fn, opts) {
            const arr = this.listeners.get(type) || [];
            arr.push(fn);
            this.listeners.set(type, arr);
            if (opts && opts.signal) {
                opts.signal.addEventListener('abort', () => {
                    const idx = arr.indexOf(fn);
                    if (idx >= 0) arr.splice(idx, 1);
                });
            }
        }
        dispatchEvent(ev) {
            for (const fn of [...(this.listeners.get(ev.type) || [])]) {
                fn(ev);
            }
        }
    }

    const body = new MockElement('body');
    const segGroups = [];
    const copyButtons = [];

    const document = {
        readyState: 'complete',
        documentElement: { clientWidth: 1024, clientHeight: 768, contains() { return true; } },
        body,
        createElement: (tag) => new MockElement(tag),
        addEventListener(type, fn) {
            const arr = docListeners.get(type) || [];
            arr.push(fn);
            docListeners.set(type, arr);
        },
        dispatchEvent() { return true; },
        querySelector(sel) {
            if (sel === '.wb-toasts') {
                return body.children.find((c) => c.className === 'wb-toasts') || null;
            }
            return null;
        },
        querySelectorAll(sel) {
            if (sel === '.wb-seg[role="radiogroup"]' || sel === '.wb-seg, [data-wb-seg="1"]') return segGroups;
            if (sel === '[data-copy]') return copyButtons;
            return [];
        }
    };

    const windowObj = {
        innerWidth: 1024,
        innerHeight: 768,
        document,
        navigator: {
            clipboard: {
                writeText: () => Promise.resolve()
            }
        },
        matchMedia: () => ({ matches: false }),
        getComputedStyle: () => ({ transitionDuration: '150ms', transitionDelay: '0ms' }),
        setTimeout(fn, ms) {
            const id = nextTimerId++;
            timers.set(id, { fn, at: now + (ms || 0) });
            return id;
        },
        clearTimeout(id) { timers.delete(id); },
        sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} }
    };
    windowObj.window = windowObj;

    const ctx = vm.createContext({
        window: windowObj,
        document,
        navigator: windowObj.navigator,
        Element: MockElement,
        HTMLElement: MockElement,
        Node: MockElement,
        AbortController,
        WeakMap,
        Map,
        Set,
        CustomEvent: class CustomEvent { constructor(type, init) { this.type = type; this.detail = init && init.detail; } },
        console,
        Math,
        Object,
        Number,
        String,
        Promise,
        Date: { now: () => now }
    });

    const load = (file) => vm.runInContext(fs.readFileSync(path.join(__dirname, file), 'utf8'), ctx);
    load('_util.js');
    load('primitives.js');
    load('spring.js');
    load('toast.js');
    load('copy.js');
    load('segmented.js');

    function advanceTime(ms) {
        const target = now + ms;
        while (true) {
            const due = [...timers.entries()].filter(([, t]) => t.at <= target).sort((a, b) => a[1].at - b[1].at);
            if (due.length === 0) break;
            const [id, item] = due[0];
            timers.delete(id);
            now = item.at;
            item.fn();
        }
        now = target;
    }

    return {
        WBUI: ctx.window.WBUI,
        MockElement,
        segGroups,
        copyButtons,
        body,
        advanceTime
    };
}

test('segmented 滑块：初始化就绪、切换开启动画并标识方向、宽度 0 时退回静态兜底', () => {
    const h = createFeedbackHarness();

    const makeSeg = (widths) => {
        const group = new h.MockElement('div');
        group.className = 'wb-seg';
        group.setAttribute('role', 'radiogroup');
        let x = 2;
        const radios = widths.map((w, idx) => {
            const label = new h.MockElement('label');
            label.className = 'wb-seg-item';
            label.offsetLeft = x;
            label.offsetWidth = w;
            label.offsetHeight = 30;
            x += w + 2;
            const input = new h.MockElement('input');
            input.type = 'radio';
            input.checked = idx === 0;
            label.appendChild(input);
            group.appendChild(label);
            return input;
        });
        return { group, radios };
    };

    const g1 = makeSeg([50, 80, 60]);
    const gHidden = makeSeg([0, 0]);
    h.segGroups.push(g1.group, gHidden.group);
    h.WBUI.scan();

    // 初始化不带 data-seg-animated，只同步坐标和 ready
    assert.equal(g1.group.getAttribute('data-seg-ready'), '1');
    assert.equal(g1.group.getAttribute('data-seg-animated'), null);
    assert.equal(g1.group.style.getPropertyValue('--seg-x'), '2px');
    assert.equal(g1.group.style.getPropertyValue('--seg-w'), '50px');

    // 隐藏状态不误置 ready
    assert.equal(gHidden.group.getAttribute('data-seg-ready'), null);

    // 切换到第二项，应开启动画且 dir=right
    g1.radios[0].checked = false;
    g1.radios[1].checked = true;
    g1.group.dispatchEvent({ type: 'change', target: g1.radios[1] });
    assert.equal(g1.group.getAttribute('data-seg-animated'), '1');
    assert.equal(g1.group.getAttribute('data-seg-dir'), 'right');
    assert.equal(g1.group.style.getPropertyValue('--seg-x'), '54px');
    assert.equal(g1.group.style.getPropertyValue('--seg-w'), '80px');
});

test('copy 成功复制后设置 is-copied 微反馈并在 1400ms 后复位', async () => {
    const h = createFeedbackHarness();
    const btn = new h.MockElement('button');
    btn.setAttribute('data-copy', 'SKU-9527');
    h.copyButtons.push(btn);
    h.WBUI.scan();

    btn.dispatchEvent({ type: 'click', preventDefault() {} });
    await new Promise((r) => setTimeout(r, 10));

    assert.equal(btn.classList.contains('is-copied'), true);
    assert.equal(btn.getAttribute('data-wb-copy-state'), 'copied');

    h.advanceTime(1400);
    assert.equal(btn.classList.contains('is-copied'), false);
    assert.equal(btn.getAttribute('data-wb-copy-state'), null);
});

test('toast 支持悬停暂停计时、移出按剩余时间关闭并维护堆叠索引', () => {
    const h = createFeedbackHarness();
    const t1 = h.WBUI.toast('第一条', { duration: 2000 });
    const t2 = h.WBUI.toast('第二条', { duration: 2000 });
    assert.equal(t2.style.getPropertyValue('--toast-idx'), '0');
    assert.equal(t1.style.getPropertyValue('--toast-idx'), '1');

    // 推进 1000ms 后悬停 t2，再推进 3000ms 时 t1 已关闭、t2 仍因悬停保留
    h.advanceTime(1000);
    t2.dispatchEvent({ type: 'pointerenter' });
    assert.equal(t2.getAttribute('data-toast-paused'), '1');
    h.advanceTime(3000);
    assert.equal(t1.parentNode, null);
    assert.ok(t2.parentNode !== null, '悬停中的 toast 不应被自动关闭');

    // 移出后再过 1000ms + 退场 150ms，t2 关闭
    t2.dispatchEvent({ type: 'pointerleave' });
    assert.equal(t2.getAttribute('data-toast-paused'), null);
    h.advanceTime(1200);
    assert.equal(t2.parentNode, null);
});
