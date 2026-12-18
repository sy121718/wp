'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function createHarness(opts = {}) {
    let now = 0;
    let nextTimerId = 1;
    let nextRafId = 1;
    const timers = new Map();
    const rafQueue = new Map();
    let reducedMotion = !!opts.reducedMotion;

    class MockStyle {
        constructor() {
            this.map = new Map();
        }
        setProperty(k, v) {
            this.map.set(k, String(v));
        }
        getPropertyValue(k) {
            return this.map.get(k) || '';
        }
        removeProperty(k) {
            this.map.delete(k);
        }
    }

    class MockElement {
        constructor(tag = 'button') {
            this.tagName = tag.toUpperCase();
            this.attrs = new Map();
            this.dataset = {};
            this.style = new MockStyle();
            this.listeners = new Map();
            this.disabled = false;
            this.isConnected = true;
            this.clickCount = 0;
        }
        setAttribute(k, v) { this.attrs.set(k, String(v)); }
        getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
        hasAttribute(k) { return this.attrs.has(k); }
        removeAttribute(k) { this.attrs.delete(k); }
        addEventListener(type, fn, options) {
            const list = this.listeners.get(type) || [];
            list.push({ fn, capture: !!(options && options.capture) });
            this.listeners.set(type, list);
            if (options && options.signal) {
                options.signal.addEventListener('abort', () => {
                    const arr = this.listeners.get(type) || [];
                    const idx = arr.findIndex((entry) => entry.fn === fn);
                    if (idx >= 0) arr.splice(idx, 1);
                });
            }
        }
        dispatchEvent(ev) {
            const list = [...(this.listeners.get(ev.type) || [])];
            // capture 先于 bubble
            list.sort((a, b) => Number(b.capture) - Number(a.capture));
            for (const item of list) {
                item.fn(ev);
                if (ev._stopImmediate) break;
            }
            return !ev.defaultPrevented;
        }
        click() {
            this.clickCount += 1;
            const ev = {
                type: 'click',
                defaultPrevented: false,
                _stopImmediate: false,
                preventDefault() { this.defaultPrevented = true; },
                stopImmediatePropagation() { this._stopImmediate = true; }
            };
            this.dispatchEvent(ev);
        }
    }

    const docEl = { clientWidth: 1024, clientHeight: 768, contains() { return true; } };
    const document = {
        readyState: 'complete',
        documentElement: docEl,
        body: { contains() { return true; } },
        listeners: new Map(),
        addEventListener(type, fn) {
            const list = this.listeners.get(type) || [];
            list.push(fn);
            this.listeners.set(type, list);
        },
        querySelectorAll(sel) {
            if (sel === '[data-hold-confirm]' && opts.holdElements) {
                return opts.holdElements;
            }
            return [];
        },
        dispatchEvent() { return true; }
    };

    const windowObj = {
        innerWidth: 1024,
        innerHeight: 768,
        document,
        performance: { now: () => now },
        matchMedia: (q) => ({ matches: q.includes('prefers-reduced-motion') ? reducedMotion : false }),
        setTimeout(fn, ms) {
            const id = nextTimerId++;
            timers.set(id, { fn, at: now + (ms || 0) });
            return id;
        },
        clearTimeout(id) {
            timers.delete(id);
        },
        requestAnimationFrame(fn) {
            const id = nextRafId++;
            rafQueue.set(id, fn);
            return id;
        },
        cancelAnimationFrame(id) {
            rafQueue.delete(id);
        }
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
        CustomEvent: class CustomEvent {
            constructor(type, init) {
                this.type = type;
                this.bubbles = !!(init && init.bubbles);
                this.detail = init && init.detail;
            }
        },
        console,
        Math,
        Object,
        Number,
        String,
        Date: { now: () => now }
    });

    const load = (file) => vm.runInContext(fs.readFileSync(path.join(__dirname, file), 'utf8'), ctx);
    load('_util.js');
    load('primitives.js');
    load('spring.js');

    function advanceFrames(count, stepMs = 16.6667) {
        for (let i = 0; i < count; i++) {
            now += stepMs;
            const entries = [...rafQueue.entries()];
            rafQueue.clear();
            for (const [, fn] of entries) {
                fn(now);
            }
        }
    }

    function advanceTime(ms) {
        now += ms;
        const due = [...timers.entries()].filter(([, t]) => t.at <= now);
        due.sort((a, b) => a[1].at - b[1].at);
        for (const [id, t] of due) {
            timers.delete(id);
            t.fn();
        }
    }

    return {
        WBUI: ctx.window.WBUI,
        MockElement,
        setReducedMotion: (v) => { reducedMotion = !!v; },
        advanceFrames,
        advanceTime,
        pendingRafCount: () => rafQueue.size
    };
}

test('Spring 阻尼收敛、帧率无关子步进、超大 dt 钳制与速度继承', () => {
    const h = createHarness();
    const s = h.WBUI.spring.create(0, { response: 0.3, damping: 0.8 });
    for (let i = 0; i < 60; i++) {
        s.step(1 / 60);
    }
    assert.equal(s.settled(), true);
    assert.equal(s.value, 0);

    // 帧率无关验证：60Hz vs 120Hz 经过同等物理时间 0.12s 应几乎一致
    const s60 = h.WBUI.spring.create(0, { response: 0.35, damping: 0.82 }).to(100);
    const s120 = h.WBUI.spring.create(0, { response: 0.35, damping: 0.82 }).to(100);
    for (let i = 0; i < 6; i++) s60.step(0.02);
    for (let i = 0; i < 12; i++) s120.step(0.01);
    assert.ok(Math.abs(s60.value - s120.value) < 0.35, `偏差过大: ${s60.value} vs ${s120.value}`);

    // 超大 dt（切后台 5 秒）不应出现 NaN/Infinity
    const sLag = h.WBUI.spring.create(0, { response: 0.25, damping: 0.7 }).to(100);
    const vLag = sLag.step(5.0);
    assert.ok(Number.isFinite(vLag) && vLag > 0 && vLag < 150);

    // 打断并改变目标时必须继承当前速度
    const sInt = h.WBUI.spring.create(0, { response: 0.32, damping: 0.82 }).to(100);
    for (let i = 0; i < 5; i++) sInt.step(1 / 60);
    const velBefore = sInt.velocity;
    assert.ok(velBefore > 100);
    sInt.to(20);
    assert.equal(sInt.velocity, velBefore, '切换目标不应清零当前速度');
});

test('Spring prefers-reduced-motion 与 AbortSignal 自动清理', () => {
    const h = createHarness({ reducedMotion: true });
    let updates = [];
    let completed = 0;
    const ctrl = new AbortController();
    const anim = h.WBUI.spring.animate({
        from: 0,
        to: 200,
        signal: ctrl.signal,
        onUpdate: (v) => updates.push(v),
        onComplete: () => { completed += 1; }
    });
    assert.deepEqual(updates, [200]);
    assert.equal(completed, 1);
    assert.equal(anim.running(), false);

    // 正常模式下面向 AbortSignal 立即停帧
    const h2 = createHarness({ reducedMotion: false });
    const ctrl2 = new AbortController();
    const seen = [];
    const anim2 = h2.WBUI.spring.animate({
        from: 0,
        to: 100,
        signal: ctrl2.signal,
        onUpdate: (v) => seen.push(v)
    });
    h2.advanceFrames(2);
    assert.equal(seen.length, 2);
    assert.equal(anim2.running(), true);
    ctrl2.abort();
    assert.equal(anim2.running(), false);
    const countAtAbort = seen.length;
    h2.advanceFrames(5);
    assert.equal(seen.length, countAtAbort);
    assert.equal(h2.pendingRafCount(), 0);
});

test('Safe-Triangle 与 Intent 控制器行为', () => {
    const h = createHarness();
    const tri = h.WBUI.motion.inTriangle;
    assert.equal(tri({ x: 30, y: 20 }, { x: 0, y: 20 }, { x: 100, y: 0 }, { x: 100, y: 100 }), true);
    // 逆序顶点仍应正确识别内部点
    assert.equal(tri({ x: 30, y: 20 }, { x: 0, y: 20 }, { x: 100, y: 100 }, { x: 100, y: 0 }), true);
    assert.equal(tri({ x: 10, y: 80 }, { x: 0, y: 20 }, { x: 100, y: 0 }, { x: 100, y: 100 }), false);
    // 退化零面积三角形返回 false
    assert.equal(tri({ x: 5, y: 5 }, { x: 0, y: 0 }, { x: 10, y: 10 }, { x: 20, y: 20 }), false);

    let entered = 0;
    let left = 0;
    const intent = h.WBUI.motion.createIntent({
        enterDelay: 80,
        leaveDelay: 120,
        onEnter: () => { entered += 1; },
        onLeave: () => { left += 1; }
    });
    intent.enter();
    h.advanceTime(40);
    intent.leave(); // 未激活前移出应取消 enter
    h.advanceTime(100);
    assert.equal(entered, 0);

    intent.enter();
    h.advanceTime(80);
    assert.equal(entered, 1);
    assert.equal(intent.active(), true);
    intent.leave();
    h.advanceTime(120);
    assert.equal(left, 1);
    assert.equal(intent.active(), false);
});

test('holdConfirm 按住达标触发确认，半途松手物理回卷至 0', () => {
    const h = createHarness();
    const btn = new h.MockElement('button');
    let confirmed = 0;
    let canceled = 0;
    let eventFired = 0;
    btn.addEventListener('wbui:hold-confirmed', () => { eventFired += 1; });

    const ctrl = h.WBUI.motion.holdConfirm(btn, {
        duration: 500,
        onConfirm: () => { confirmed += 1; },
        onCancel: () => { canceled += 1; }
    });

    // 按住 200ms 后松手 -> 进入 rewinding 并回卷归零
    btn.dispatchEvent({ type: 'pointerdown', button: 0, pointerId: 1 });
    assert.equal(btn.getAttribute('data-hold-state'), 'holding');
    h.advanceFrames(12, 16.6667);
    assert.ok(ctrl.progress() > 0.3 && ctrl.progress() < 0.6);

    btn.dispatchEvent({ type: 'pointerup' });
    assert.equal(btn.getAttribute('data-hold-state'), 'rewinding');
    h.advanceFrames(80, 16.6667);
    assert.equal(ctrl.progress(), 0);
    assert.equal(btn.getAttribute('data-hold-state'), null);
    assert.equal(confirmed, 0);
    assert.equal(canceled, 1);

    // 再次按住直到超过 500ms -> 确认成功
    btn.dispatchEvent({ type: 'pointerdown', button: 0, pointerId: 2 });
    h.advanceFrames(35, 16.6667);
    assert.equal(confirmed, 1);
    assert.equal(eventFired, 1);
    assert.equal(btn.getAttribute('data-hold-state'), 'confirmed');
    h.advanceTime(600);
    assert.equal(btn.getAttribute('data-hold-state'), null);
});
