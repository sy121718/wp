const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const SOURCE = fs.readFileSync(path.join(__dirname, 'index.js'), 'utf8');
const BASE_UI = fs.readFileSync(path.join(__dirname, '../../../../../pkg/view/ui/assets/js/ui/_util.js'), 'utf8');
const LOCATION = new URL('http://localhost/admin');
const VERSION = 'v-2024';
const MODULES = ['util.js', 'block-level.js', 'dialog.js', 'horizontal-rule.js', 'table.js', 'accordion.js', 'image.js', 'attachment.js', 'toolbar.js'];

function createNode(tag, attrs) {
    const node = {
        tagName: tag.toUpperCase(),
        attrs: Object.assign({}, attrs || {}),
        getAttribute(name) {
            return Object.prototype.hasOwnProperty.call(this.attrs, name) ? this.attrs[name] : null;
        },
        setAttribute(name, value) { this.attrs[name] = String(value); },
    };
    for (const prop of ['href', 'src']) {
        Object.defineProperty(node, prop, {
            get() { return this.attrs[prop] || ''; },
            set(value) { this.attrs[prop] = String(value); },
        });
    }
    return node;
}

function createEnv(initialNodes) {
    const all = initialNodes.slice();
    const created = [];
    const listeners = {};
    const document = {
        addEventListener(type, fn) { listeners[type] = fn; },
        querySelectorAll(selector) {
            if (selector.includes(',')) return selector.split(',').flatMap(part => this.querySelectorAll(part));
            const m = /^([a-z]+)\[([a-z]+)\]$/.exec(selector);
            if (!m) return [];
            return all.filter(el => el.tagName.toLowerCase() === m[1] && el.getAttribute(m[2]) !== null);
        },
        createElement(tag) { return createNode(tag); },
        head: {
            appendChild(node) {
                created.push(node);
                all.push(node);
                if (node.tagName === 'SCRIPT' && typeof node.onload === 'function') {
                    Promise.resolve().then(() => node.onload());
                }
            },
        },
    };
    const window = { location: LOCATION };
    const context = vm.createContext({
        window,
        document,
        location: LOCATION,
        URL,
        setTimeout: () => 0,
        console: { error: () => {}, log: () => {} },
    });
    vm.runInContext(BASE_UI, context);
    vm.runInContext(SOURCE, context);
    return { window, created };
}

test('动态加载的富文本子模块 URL 沿用页面资源版本', async () => {
    const env = createEnv([
        createNode('script', { src: '/static/js/rich-editor/index.js?v=' + VERSION }),
    ]);
    assert.equal(env.created.length, MODULES.length, '所有依赖应在等待第一个下载前发起');
    await env.window.SkyRichEditor.ready;

    assert.deepEqual(
        env.created.map(s => s.src),
        MODULES.map(name => '/static/js/rich-editor/' + name + '?v=' + VERSION),
    );
    assert.ok(env.created.every(s => s.async === false), '动态子模块仍需保持按序执行');
});
