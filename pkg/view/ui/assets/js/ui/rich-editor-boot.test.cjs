const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const SOURCE = fs.readFileSync(path.join(__dirname, 'rich-editor-boot.js'), 'utf8');
const ORIGIN = 'http://localhost';
const LOCATION = new URL(ORIGIN + '/admin');

function createNode(tag, attrs) {
    const node = {
        tagName: tag.toUpperCase(),
        attrs: Object.assign({}, attrs || {}),
        listeners: {},
        rel: '',
        async: true,
        getAttribute(name) {
            return Object.prototype.hasOwnProperty.call(this.attrs, name) ? this.attrs[name] : null;
        },
        setAttribute(name, value) { this.attrs[name] = String(value); },
        addEventListener(type, fn) { this.listeners[type] = fn; },
        dispatch(type) { if (this.listeners[type]) this.listeners[type](); },
    };
    for (const prop of ['href', 'src']) {
        Object.defineProperty(node, prop, {
            get() { return this.attrs[prop] || ''; },
            set(value) { this.attrs[prop] = String(value); },
        });
    }
    return node;
}

function createEnv(initialNodes, extraWindow) {
    const all = initialNodes.slice();
    const created = [];

    const document = {
        head: {
            appendChild(node) {
                created.push(node);
                all.push(node);
            },
        },
        createElement(tag) { return createNode(tag); },
        querySelectorAll(selector) {
            if (selector.includes(',')) return selector.split(',').flatMap(s => this.querySelectorAll(s));
            const m = /^([a-z]+)\[([a-z]+)\]$/.exec(selector);
            if (!m) return [];
            return all.filter(el => el.tagName.toLowerCase() === m[1] && el.getAttribute(m[2]) !== null);
        },
        querySelector(selector) {
            const m = /^([a-z]+)\[([a-z]+)="(.*)"\]$/.exec(selector);
            if (!m) return null;
            return all.find(el => el.tagName.toLowerCase() === m[1] && el.getAttribute(m[2]) === m[3]) || null;
        },
    };

    const window = { location: LOCATION, ...extraWindow, WBUI: {} };
    const context = vm.createContext({
        window,
        document,
        location: LOCATION,
        URL,
        console: { error: () => {}, log: () => {} },
    });
    vm.runInContext(fs.readFileSync(path.join(__dirname, '_util.js'), 'utf8'), context);
    Object.assign(window.WBUI, extraWindow?.WBUI);
    vm.runInContext(SOURCE, context);
    return { created, all };
}

test('已加载的带 ?v= vendor/CSS/入口不再重复注入', () => {
    const version = 'v-2024';
    const env = createEnv([
        createNode('link', { href: '/static/vendor/trix/trix.css?v=' + version }),
        createNode('link', { href: '/static/css/rich-editor.css?v=' + version }),
        createNode('script', { src: '/static/vendor/trix/trix.umd.min.js?v=' + version }),
        createNode('script', { src: '/static/js/rich-editor/index.js?v=' + version }),
    ], { Trix: {} });

    assert.equal(env.created.length, 0, '带版本的同源资源必须按 pathname 命中，不得重复 append');
});

test('未加载资源按当前资产版本动态注入（CSS、vendor、扩展入口）', () => {
    const version = 'v-2024';
    const env = createEnv([
        createNode('link', { href: '/static/css/ui.min.css?v=' + version }),
    ]);

    const links = env.created.filter(el => el.tagName === 'LINK');
    assert.deepEqual(links.map(el => el.href), [
        '/static/vendor/trix/trix.css?v=' + version,
        '/static/css/rich-editor.css?v=' + version,
    ]);

    const vendor = env.created.find(el => el.tagName === 'SCRIPT');
    assert.equal(vendor.src, '/static/vendor/trix/trix.umd.min.js?v=' + version);
    vendor.dispatch('load');

    const scripts = env.created.filter(el => el.tagName === 'SCRIPT');
    assert.deepEqual(scripts.map(el => el.src), [
        '/static/vendor/trix/trix.umd.min.js?v=' + version,
        '/static/js/rich-editor/index.js?v=' + version,
    ]);
});

test('跨源但同 pathname 的脚本不视为已加载', () => {
    const version = 'v-2024';
    const env = createEnv([
        createNode('link', { href: '/static/css/ui.min.css?v=' + version }),
        createNode('script', { src: 'https://cdn.example.com/static/vendor/trix/trix.umd.min.js' }),
    ]);

    const vendor = env.created.find(el => el.tagName === 'SCRIPT');
    assert.ok(vendor, '跨源同路径脚本不能命中本地 vendor');
    assert.equal(vendor.src, '/static/vendor/trix/trix.umd.min.js?v=' + version);
});

test('资产版本优先取 meta[name="asset-version"]', () => {
    const env = createEnv([
        createNode('meta', { name: 'asset-version', content: 'meta-v9' }),
        createNode('link', { href: '/static/css/ui.min.css?v=tag-v1' }),
    ]);

    assert.deepEqual(env.created.filter(el => el.tagName === 'LINK').map(el => el.href), [
        '/static/vendor/trix/trix.css?v=meta-v9',
        '/static/css/rich-editor.css?v=meta-v9',
    ]);
    const vendor = env.created.find(el => el.tagName === 'SCRIPT');
    assert.equal(vendor.src, '/static/vendor/trix/trix.umd.min.js?v=meta-v9');
});

test('共享的 WBUI.assetVersion 存在时直接复用', () => {
    const env = createEnv([
        createNode('link', { href: '/static/css/ui.min.css?v=tag-v1' }),
    ], { WBUI: { assetVersion: () => 'shared-v2' } });

    const vendor = env.created.find(el => el.tagName === 'SCRIPT');
    assert.equal(vendor.src, '/static/vendor/trix/trix.umd.min.js?v=shared-v2');
});
