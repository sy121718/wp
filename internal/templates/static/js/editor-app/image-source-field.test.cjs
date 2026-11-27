// core.image 检查器「图片地址」回归守卫（node:test + vm，无浏览器、无依赖）。
//
// 背景：imageSourceField 在 renderInspectorExtras 的 content 分支里执行时，ctx.panel
// 已经被 into() 切到「内容」分组本身；sectionFor 当年只用 querySelector 查后代，
// 于是又建了一个同名 <details> 塞进分组内部 —— 用户看到「内容 1」与「内容」并存、
// 图片地址落进默认折叠的空壳里，入口等于消失。
//
// 这里用最小 DOM 桩跑真实产物（pkg/builder/editor/assets/js/.../misc.js），断言：
//   1. ctx.panel 就是该分组时，sectionFor 返回它本身，不新建分组；
//   2. 图片地址控件落在「内容」分组的第一个字段位置（summary 之后），分组强制展开；
//   3. 重复执行（morph 后再渲染一轮）不会多出第二份 holder。
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const MISC = path.join(__dirname, '..', '..', '..', '..', '..',
    'pkg/builder/editor/assets/js/editor/methods/controls/misc.js');

// ---- 最小 DOM 桩：只实现 misc.js 这几条路径用到的 API ----
function kebab(name) {
    return name.replace(/[A-Z]/g, (m) => '-' + m.toLowerCase());
}

class El {
    constructor(tag) {
        this.tagName = String(tag).toUpperCase();
        this.childNodes = [];
        this.attributes = new Map();
        this.className = '';
        this.textContent = '';
        this.open = false;
        this.parent = null;
        this.parentElement = null;
    }
    get children() { return this.childNodes.filter((n) => n instanceof El); }
    get firstChild() { return this.childNodes[0] || null; }
    get nextSibling() {
        if (!this.parent) return null;
        const i = this.parent.childNodes.indexOf(this);
        return this.parent.childNodes[i + 1] || null;
    }
    get dataset() {
        const self = this;
        return new Proxy({}, {
            get(_t, key) { return self.attributes.get('data-' + kebab(String(key))); },
            set(_t, key, value) {
                self.attributes.set('data-' + kebab(String(key)), String(value));
                return true;
            },
        });
    }
    setAttribute(k, v) { this.attributes.set(k, String(v)); }
    getAttribute(k) { return this.attributes.has(k) ? this.attributes.get(k) : null; }
    hasAttribute(k) { return this.attributes.has(k); }
    removeAttribute(k) { this.attributes.delete(k); }
    appendChild(child) {
        if (child.parent) child.remove();
        child.parent = this;
        child.parentElement = this;
        this.childNodes.push(child);
        return child;
    }
    insertBefore(node, ref) {
        if (node.parent) node.remove();
        node.parent = this;
        node.parentElement = this;
        const at = ref == null ? -1 : this.childNodes.indexOf(ref);
        this.childNodes.splice(at < 0 ? this.childNodes.length : at, 0, node);
        return node;
    }
    remove() {
        if (this.parent) {
            const i = this.parent.childNodes.indexOf(this);
            if (i >= 0) this.parent.childNodes.splice(i, 1);
        }
        this.parent = null;
        this.parentElement = null;
    }
    matches(selector) {
        const withValue = /^\[([a-z-]+)="(.+)"\]$/.exec(selector);
        if (withValue) return this.getAttribute(withValue[1]) === withValue[2];
        const presence = /^\[([a-z-]+)\]$/.exec(selector);
        if (presence) return this.hasAttribute(presence[1]);
        return false;
    }
    closest(selector) {
        let cur = this;
        while (cur) {
            if (cur.matches && cur.matches(selector)) return cur;
            cur = cur.parentElement;
        }
        return null;
    }
    querySelectorAll(selector) {
        if (selector === ':scope > summary') {
            return this.children.filter((c) => c.tagName === 'SUMMARY');
        }
        const out = [];
        const walk = (node) => {
            for (const child of node.children) {
                if (child.matches(selector)) out.push(child);
                walk(child);
            }
        };
        walk(this);
        return out;
    }
    querySelector(selector) {
        const all = this.querySelectorAll(selector);
        return all.length ? all[0] : null;
    }
}

function buildPanel() {
    const panel = new El('div');
    const section = new El('details');
    section.setAttribute('data-wb-section', 'content');
    const summary = new El('summary');
    summary.className = 'wb-inspector-section';
    summary.textContent = '内容';
    section.appendChild(summary);
    panel.appendChild(section);
    // 服务端既有字段：替代文字（图片地址必须排在它前面）
    const alt = new El('div');
    alt.className = 'wb-field';
    alt.setAttribute('data-wb-path', 'alt');
    section.appendChild(alt);
    return { panel, section, alt };
}

function loadMisc() {
    const source = fs.readFileSync(MISC, 'utf8')
        .replace(/^import[\s\S]*?;\n/gm, '')
        .replace(/export\s*\{[\s\S]*?\}\s*;?/g, '')
        .replace(/^export\s+function\s/gm, 'function ');
    const context = vm.createContext({
        console,
        Proxy,
        WeakSet,
        Number,
        String,
        Array,
        Object,
        JSON,
        Math,
        document: { createElement: (tag) => new El(tag), querySelector: () => null },
        window: {},
    });
    vm.runInContext(source, context, { filename: MISC });
    return context;
}

function ctxFor(panel, node) {
    return { panel, node, self: { device: 'desktop' } };
}

// 图片组件的选图控件只做「往 ctx.panel 里放一个字段」这一件事，这里用桩替换。
function stubMediaField(misc) {
    misc.responsiveMediaField = function (ctx) {
        const wrap = new El('div');
        wrap.className = 'wb-field wb-field-media';
        wrap.setAttribute('data-wb-path', 'props.src');
        ctx.panel.appendChild(wrap);
    };
}

test('sectionFor 命中的是 ctx.panel 本身时不新建分组', () => {
    const misc = loadMisc();
    const { panel, section } = buildPanel();
    const got = misc.sectionFor(ctxFor(section, { type: 'core.image', props: {} }), 'content', '内容');
    assert.equal(got, section);
    assert.equal(panel.querySelectorAll('[data-wb-section]').length, 1, '不得出现第二个内容分组');
});

test('图片地址位于内容分组第一个字段位置，且分组展开', () => {
    const misc = loadMisc();
    stubMediaField(misc);
    misc.currentDevice = () => 'desktop';
    misc.readResponsive = (ctx, _p, device) => {
        const cur = ctx.node.props.src;
        return (cur && cur[device]) || '';
    };

    const { panel, section } = buildPanel();
    const ctx = ctxFor(section, { type: 'core.image', props: { src: { desktop: '' } } });
    misc.imageSourceField(ctx);

    assert.equal(panel.querySelectorAll('[data-wb-section]').length, 1, '内容分组必须只有一个');
    const holder = section.querySelector('[data-wb-image-src]');
    assert.ok(holder, '缺少图片地址容器');
    assert.equal(section.children[0].tagName, 'SUMMARY');
    assert.equal(section.children[1], holder, '图片地址必须是分组内第一个字段');
    assert.equal(holder.nextSibling.getAttribute('data-wb-path'), 'alt', '图片地址必须排在替代文字之前');
    assert.equal(section.open, true, '内容分组必须默认展开');
    assert.ok(holder.querySelector('[data-wb-path="props.src"]'), '缺少图片地址控件本身');
});

test('平板端为空时提示回退桌面', () => {
    const misc = loadMisc();
    stubMediaField(misc);
    misc.currentDevice = () => 'tablet';
    misc.readResponsive = (ctx, _p, device) => {
        const cur = ctx.node.props.src;
        return (cur && cur[device]) || '';
    };
    const { section } = buildPanel();
    misc.imageSourceField(ctxFor(section, { type: 'core.image', props: { src: { desktop: 'a.jpg' } } }));
    const holder = section.querySelector('[data-wb-image-src]');
    assert.ok(holder.textContent === '' && holder.querySelector('[data-wb-hint]') === null);
    const texts = [];
    const walk = (el) => { texts.push(el.textContent); for (const c of el.children) walk(c); };
    walk(holder);
    assert.ok(texts.includes('本端未设置时使用桌面图片。'), '平板端为空时缺少回退提示');
});

test('重复渲染不产生第二份图片地址', () => {
    const misc = loadMisc();
    stubMediaField(misc);
    misc.currentDevice = () => 'tablet';
    misc.readResponsive = () => '';
    const { panel, section } = buildPanel();
    const ctx = ctxFor(section, { type: 'core.image', props: { src: { desktop: 'a.jpg' } } });
    misc.imageSourceField(ctx);
    misc.imageSourceField(ctx);
    assert.equal(panel.querySelectorAll('[data-wb-section]').length, 1);
    assert.equal(section.querySelectorAll('[data-wb-image-src]').length, 1, 'holder 只应有一份');
});

// 片段证据：DOM_DUMP=1 时打印「内容」分组的字段顺序（报告与人工核对用，默认静默）。
test('内容分组字段顺序片段', () => {
    const misc = loadMisc();
    stubMediaField(misc);
    misc.currentDevice = () => 'desktop';
    misc.readResponsive = (ctx, _p, device) => {
        const cur = ctx.node.props.src;
        return (cur && cur[device]) || '';
    };
    const { section } = buildPanel();
    misc.imageSourceField(ctxFor(section, { type: 'core.image', props: { src: { desktop: '' } } }));
    const lines = [];
    const walk = (el, depth) => {
        const attrs = [...el.attributes.entries()].map(([k, v]) => k + '="' + v + '"').join(' ');
        const label = el.textContent ? ' ' + el.textContent : '';
        lines.push('  '.repeat(depth) + '<' + el.tagName.toLowerCase() + (attrs ? ' ' + attrs : '') + '>' + label);
        for (const child of el.children) walk(child, depth + 1);
    };
    walk(section, 0);
    const dump = lines.join('\n');
    if (process.env.DOM_DUMP) console.log(dump);
    assert.ok(dump.includes('data-wb-image-src'), '片段里必须有图片地址容器');
});
