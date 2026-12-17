const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const UI_DIR = __dirname;

function createEnv(importImpl, opts) {
    opts = opts || {};
    const docListeners = new Map();
    const elements = new Map();
    class FakeElement {
        constructor(selectorMatches) {
            this._matches = new Set(selectorMatches || []);
            this.clicked = 0;
        }
        matches(sel) {
            return sel.split(',').some(s => this._matches.has(s.trim()));
        }
        closest(sel) {
            return this.matches(sel) ? this : null;
        }
        click() {
            this.clicked++;
        }
    }
    const document = {
        readyState: 'complete',
        addEventListener(type, fn, capture) {
            const key = `${type}:${!!capture}`;
            if (!docListeners.has(key)) docListeners.set(key, []);
            docListeners.get(key).push(fn);
        },
        removeEventListener(type, fn, capture) {
            const key = `${type}:${!!capture}`;
            const list = docListeners.get(key);
            if (!list) return;
            const idx = list.indexOf(fn);
            if (idx >= 0) list.splice(idx, 1);
        },
        dispatchEvent(evt) {
            const list = (docListeners.get(`${evt.type}:true`) || []).slice();
            list.forEach(fn => fn(evt));
        },
        querySelector(sel) {
            for (const part of sel.split(',')) {
                const key = part.trim();
                if (key === 'meta[name="asset-version"]') {
                    if (opts.meta != null) {
                        return { getAttribute: (name) => name === 'content' ? opts.meta : null };
                    }
                    continue;
                }
                if (elements.has(key)) return elements.get(key);
            }
            return null;
        },
        querySelectorAll(sel) {
            if (sel === 'script[src],link[href]' && opts.tags) {
                return opts.tags.map(tag => ({ getAttribute: (name) => tag[name] || null }));
            }
            return [];
        },
    };
    const window = {
        __wbuiImport: importImpl,
        sessionStorage: { getItem: () => null },
    };
    const context = vm.createContext({
        window,
        document,
        Element: FakeElement,
        HTMLElement: FakeElement,
        CustomEvent: class { constructor(type, opts) { this.type = type; this.detail = opts && opts.detail; } },
        console: { error: () => {} },
        Promise,
    });
    vm.runInContext(fs.readFileSync(path.join(UI_DIR, '_util.js'), 'utf8'), context);
    vm.runInContext(fs.readFileSync(path.join(UI_DIR, 'lazy-controls.js'), 'utf8'), context);
    return { window, document, FakeElement, elements, WBUI: window.WBUI };
}

test('WBUI.lazy：无命中元素时不加载任何模块；DOM 命中时只加载对应模块且并发去重', async () => {
    const loaded = [];
    const env = createEnv(async (url) => {
        loaded.push(url);
    });

    env.WBUI.scan(env.document);
    assert.deepEqual(loaded, [], '空白页面不得发起任何懒加载请求');

    env.elements.set('[data-media-gallery]', new env.FakeElement(['[data-media-gallery]']));
    env.WBUI.scan(env.document);
    env.WBUI.scan(env.document);
    await new Promise(setImmediate);

    assert.deepEqual(loaded, ['/static/js/ui/media-gallery.js'], '同一模块只应加载一次');
});

test('WBUI.lazy：ai-fab 交互级懒加载——点击前不加载，首次点击才加载并重放点击', async () => {
    const loaded = [];
    const env = createEnv(async (url) => {
        loaded.push(url);
    });

    const toggle = new env.FakeElement(['[data-ai-fab-toggle]']);
    env.elements.set('[data-ai-fab-toggle]', toggle);
    env.WBUI.scan(env.document);
    assert.deepEqual(loaded, [], '首屏存在悬浮球按钮时不得提前加载 ai-fab.js');

    env.document.dispatchEvent({ type: 'click', target: toggle });
    await new Promise(setImmediate);

    assert.deepEqual(loaded, ['/static/js/ui/ai-fab.js']);
    assert.equal(toggle.clicked, 1, '加载完成后应重放首次点击以展开面板');
});

test('WBUI.lazy：加载失败清空缓存并恢复监听，下次点击可重试', async () => {
    let attempts = 0;
    const env = createEnv(async () => {
        attempts++;
        if (attempts === 1) throw new Error('network error');
    });

    const toggle = new env.FakeElement(['[data-ai-fab-toggle]']);
    env.document.dispatchEvent({ type: 'click', target: toggle });
    await new Promise(setImmediate);
    assert.equal(attempts, 1);
    assert.equal(toggle.clicked, 0);

    env.document.dispatchEvent({ type: 'click', target: toggle });
    await new Promise(setImmediate);
    assert.equal(attempts, 2);
    assert.equal(toggle.clicked, 1);
});

test('WBUI.openMediaPicker 懒代理桩：首次调用按需加载 mediafield.js 并转发参数', async () => {
    const loaded = [];
    let forwarded = null;
    const env = createEnv(async (url) => {
        loaded.push(url);
        env.WBUI.openMediaPicker = (cb, opts) => { forwarded = { cb, opts }; };
    });

    const cb = () => {};
    env.WBUI.openMediaPicker(cb, { fileType: 'image' });
    await new Promise(setImmediate);

    assert.deepEqual(loaded, ['/static/js/ui/mediafield.js']);
    assert.deepEqual(forwarded, { cb, opts: { fileType: 'image' } });
});

test('WBUI.loadModule：优先按 meta[name="asset-version"] 给动态模块 URL 加版本', async () => {
    const loaded = [];
    const env = createEnv(async (url) => {
        loaded.push(url);
    }, {
        meta: 'ver-meta-7',
        tags: [{ href: '/static/css/ui.min.css?v=ver-tag-1' }],
    });

    env.elements.set('[data-media-gallery]', new env.FakeElement(['[data-media-gallery]']));
    env.WBUI.scan(env.document);
    await new Promise(setImmediate);

    assert.deepEqual(loaded, ['/static/js/ui/media-gallery.js?v=ver-meta-7'], 'meta 版本优先于资源标签');
});

test('WBUI.loadModule：无 meta 时回退到已有 /static 资源标签的 ?v=', async () => {
    const loaded = [];
    const env = createEnv(async (url) => {
        loaded.push(url);
    }, {
        tags: [{ href: '/static/css/ui.min.css?v=ver-tag-3' }],
    });

    env.WBUI.loadModule('/static/js/ui/ai-fab.js');
    await new Promise(setImmediate);

    assert.deepEqual(loaded, ['/static/js/ui/ai-fab.js?v=ver-tag-3']);
});

test('WBUI.loadModule：无版本来源时退回原 URL', async () => {
    const loaded = [];
    const env = createEnv(async (url) => {
        loaded.push(url);
    });

    env.WBUI.loadModule('/static/js/ui/ai-fab.js');
    await new Promise(setImmediate);

    assert.deepEqual(loaded, ['/static/js/ui/ai-fab.js']);
});

test('WBUI.loadModule：已加载与并发去重兼容带版本 URL', async () => {
    const loaded = [];
    let release;
    const gate = new Promise(resolve => { release = resolve; });
    const env = createEnv(async (url) => {
        loaded.push(url);
        await gate;
    }, { meta: 'ver-9' });

    const a = env.WBUI.loadModule('/static/js/ui/mediafield.js');
    const b = env.WBUI.loadModule('/static/js/ui/mediafield.js?v=ver-9');
    const c = env.WBUI.loadModule('/static/js/ui/mediafield.js');
    assert.equal(b, a, '带版本与不带版本应共享同一个加载 Promise');
    assert.equal(c, a);
    release();
    await a;

    assert.deepEqual(loaded, ['/static/js/ui/mediafield.js?v=ver-9'], '并发只加载一次');

    await env.WBUI.loadModule('/static/js/ui/mediafield.js?v=other');
    await env.WBUI.loadModule('/static/js/ui/mediafield.js');
    assert.equal(loaded.length, 1, '已加载判断应忽略 URL 上的版本差异');
});
