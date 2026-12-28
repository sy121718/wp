// core.image 检查器「图片」控件回归守卫（node:test + vm，无浏览器、无依赖）。
//
// 背景：core.image 的 src 统一由 schema 的 ct:"media" 经 mediaControl 渲染三端选图控件，
// 替代旧的 misc.imageSourceField 手写双轨实现，彻底消除双份图片选择器风险。
//
// 这里直接加载 TS 源并在最小 DOM 桩里验证：
//   1. ctx.panel 就是该分组时，sectionFor 返回它本身，不新建嵌套分组；
//   2. mediaControl 在 core.image 的 props.src slot 上设置 data-wb-image-src 并挂载三端选图与回退提示；
//   3. misc.ts 不再包含重复手写的 imageSourceField。
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { stripTypeScriptTypes } = require('node:module');

const ROOT = path.join(__dirname, '..', '..', '..', '..', '..');
const MISC_TS = path.join(ROOT, 'pkg/builder/editor/src/js/editor/methods/controls/misc.ts');
const MEDIA_TS = path.join(ROOT, 'pkg/builder/editor/src/js/editor/methods/controls/media.ts');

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

function loadModule(tsFile) {
    const raw = fs.readFileSync(tsFile, 'utf8')
        .replace(/\bimport\s*(?:\{[^}]*\}|\*\s*as\s+\w+|\w+(?:\s*,\s*\{[^}]*\})?)?\s*from\s*[\"'][^\"']+[\"']\s*;?/g, '')
        .replace(/export\s*\{[\s\S]*?\}\s*;?/g, '')
        .replace(/^export\s+(?=(?:async\s+)?function\s)/gm, '');
    const js = stripTypeScriptTypes(raw);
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
        structuredClone,
        document: { createElement: (tag) => new El(tag), querySelector: () => null },
        window: {},
        wbText: (_key, fallback) => fallback,
        wbFormat: (tpl, args) => String(tpl).replace(/\{(\w+)\}/g, (m, k) => Object.prototype.hasOwnProperty.call(args, k) ? String(args[k]) : m),
    });
    vm.runInContext(js, context, { filename: tsFile });
    return context;
}

function buildSlotPanel() {
    const panel = new El('div');
    const section = new El('details');
    section.open = true;
    section.setAttribute('data-wb-section', 'content');
    const summary = new El('summary');
    summary.className = 'wb-inspector-section';
    summary.textContent = '内容';
    section.appendChild(summary);
    const slot = new El('div');
    slot.className = 'wb-field-slot';
    slot.setAttribute('data-wb-slot', 'src');
    section.appendChild(slot);
    const alt = new El('div');
    alt.className = 'wb-field';
    alt.setAttribute('data-wb-path', 'alt');
    section.appendChild(alt);
    panel.appendChild(section);
    return { panel, section, slot, alt };
}

test('sectionFor 命中的是 ctx.panel 本身时不新建分组，且不再保留重复手写的 imageSourceField', () => {
    const misc = loadModule(MISC_TS);
    assert.equal(typeof misc.imageSourceField, 'undefined', 'imageSourceField 应已移除，统一由 schema mediaControl 承担');
    const { panel, section } = buildSlotPanel();
    const got = misc.sectionFor({ panel: section, node: { type: 'core.image', props: {} }, self: { device: 'desktop' } }, 'content', '内容');
    assert.equal(got, section);
    assert.equal(panel.querySelectorAll('[data-wb-section]').length, 1, '不得出现第二个内容分组');
});

test('mediaControl 在 core.image 的 src 槽位渲染唯一三端选图容器并附带回退提示', () => {
    const media = loadModule(MEDIA_TS);
    media.get = (ctx, p) => p === 'props.src' ? ctx.node.props.src : undefined;
    media.currentDevice = (ctx) => ctx.self.device || 'desktop';
    media.readResponsive = (ctx, _p, device) => {
        const cur = ctx.node.props.src;
        return (cur && cur[device]) || '';
    };
    media.responsiveMediaField = function (ctx) {
        const wrap = new El('div');
        wrap.className = 'wb-field wb-field-media';
        wrap.setAttribute('data-wb-path', 'props.src');
        ctx.panel.appendChild(wrap);
    };

    const { section, slot } = buildSlotPanel();
    const ctx = { panel: slot, node: { type: 'core.image', props: { src: { desktop: 'a.jpg', tablet: '' } } }, self: { device: 'tablet' } };
    media.mediaControl(ctx, '图片', 'props.src', { key: 'src', kind: 'media' });

    assert.equal(section.querySelectorAll('[data-wb-image-src]').length, 1, '图片选择器容器只应有一份');
    assert.equal(section.children[1], slot, 'src 槽位位于 summary 之后、alt 之前');
    assert.ok(slot.querySelector('[data-wb-path="props.src"]'), '缺少三端媒体控件');
    const texts = [];
    const walk = (el) => { texts.push(el.textContent); for (const c of el.children) walk(c); };
    walk(slot);
    assert.ok(texts.includes('本端未设置时使用桌面图片。'), '平板端为空时应提示回退桌面图片');
});
