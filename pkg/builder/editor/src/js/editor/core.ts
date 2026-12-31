// editor/core.js — 可视化编辑器共享内核：状态来源、CSRF、通用控件与宿主接线。
// 由 editor/index.js 组装；ES module，无副作用（仅解析注入的 JSON）。
// 宿主（应用）通过 configureHost 注入保存/发布/端点适配；内核不含应用路径与权限码。
// 无 DOM 环境（node 契约测试直接 import 本模块求值纯函数）下不抛错：
// 缺 document 时 meta/initialDoc 退化为空对象，浏览器行为不变。
import { wbText, wbFormat } from './i18n.js';
import { defaultPropsOf } from './catalog.js';
import type {
    BusinessPreset,
    ComponentSchemas,
    EditorDocument,
    EditorMeta,
    BlockSummary,
    ComponentNode,
} from './contracts.ts';
import type { CanvasMeta } from './contracts.generated.d.ts';
import type { EditorInstance } from './instance.ts';

function islandText(id: string): string | null | undefined {
    return typeof document === 'undefined' ? null : document.getElementById(id)?.textContent;
}

/** parseJSON 把数据岛解析成指定形状；解析失败给兜底值，不抛错（页面必须能打开）。 */
function parseJSON<T>(text: string | null | undefined, fallback: T): T {
    if (!text) return fallback;
    try {
        return JSON.parse(text) as T;
    } catch {
        return fallback;
    }
}

/**
 * 由服务端注入的元数据。字段形状见 contracts.ts 的 EditorMeta（真源在 Go）。
 * 解析失败时退化为空对象：编辑器按「没有 target」处理，保存时由宿主明确报错，
 * 而不是在加载阶段白屏。
 */
export const meta: EditorMeta = parseJSON<CanvasMeta | null>(islandText('wb-meta'), null) ?? { pageId: '', version: 0 };

/** 备份跟随实际写入对象。同一商品投放到不同站点时，各自的页面布局独立恢复。 */
export function draftBackupKey(source: EditorMeta): string {
    const target = source.target?.type || source.saveBase || 'page';
    const id = source.pageId || source.entityId;
    return ['wb:draft', target, id || 'new', source.lang || 'default'].join(':');
}

type BootstrapDocument = { [K in keyof EditorDocument]?: EditorDocument[K] | null };

/** 初始文档：服务端注入的 bootstrap 数据岛。缺键时补成可编辑的空文档。 */
export let initialDoc: EditorDocument = normalizeDoc(parseJSON<BootstrapDocument>(islandText('wb-bootstrap'), {}));

/** 只补齐顶层，不重写原始节点或草稿的额外字段。 */
function normalizeDoc(raw: BootstrapDocument | null | undefined): EditorDocument {
    return {
        ...raw,
        editor: raw?.editor || undefined,
        root: Array.isArray(raw?.root) ? raw.root : [],
        settings: raw?.settings || {},
    };
}

    /**
     * CSRF token 统一获取：优先共享运行时 WBUI.pageToken()，兜底服务端注入的
     * <meta name="csrf-token">（由 editor/layout.html 输出）。
     */
export function getCSRFToken(): string {
        if (typeof window !== 'undefined' && window.WBUI && typeof window.WBUI.pageToken === 'function') {
            return window.WBUI.pageToken();
        }
        if (typeof document === 'undefined') return '';
        var m = document.querySelector('meta[name="csrf-token"]');
        return (m && m.getAttribute('content')) || '';
    }

    /** 给写请求附上 X-CSRF-Token 头；extra 中的既有头保留（调用方负责 Content-Type）。 */
export function csrfHeaders(extra?: Record<string, string>): Record<string, string> {
        var h: Record<string, string> = extra || {};
        var t = getCSRFToken();
        if (t) h['X-CSRF-Token'] = t;
        return h;
    }

    /**
     * morphHTML 用 idiomorph 做 DOM morphing 替换元素内部内容（docs/06-C §四）。
     *
     * 与 el.innerHTML = html 的区别：idiomorph 按 id 集合 + 软匹配（同 nodeType/tagName）
     * 复用未变节点，只更新差异部分，因此面板重渲染后滚动位置、输入焦点、展开的分组
     * 都不会复位。morphStyle:'innerHTML' 表示只 morph 子节点，元素自身（含 data-wb-bound
     * 之类的一次性绑定标记）不动。
     *
     * 降级：idiomorph 未加载（vendor 缺失 / 脚本被拦 / 未来换构建）或 morph 抛错时，
     * 退回整块 innerHTML，行为与改造前完全一致——本函数只做替换方式升级，不改调用方语义。
     */
// wbBusy 工作台侧的忙碌态包装：实现统一在基座（ui/busy.js 的 WBUI.busy），
// 这里只兜住「基座脚本没加载」的情况 —— 模块里直接引用全局 WBUI 会 ReferenceError。
// 手写忙碌态的老写法（禁用 + 改文案 + 两条分支各恢复一次）漏 catch 那条就会永久禁用，
// 所以三处手写统一到这里。
export function wbBusy(btn: HTMLButtonElement, opts?: { label?: string }): () => void {
    if (window.WBUI && window.WBUI.busy) { return window.WBUI.busy(btn, opts); }
    var prev = !!btn.disabled;
    btn.disabled = true;
    return function () { btn.disabled = prev; };
}

/** 面板状态只写纯文本，译文中的标签和特殊符号不参与 HTML 解析。 */
export function showPanelMessage(host: Element, text: string, retry?: () => void): void {
    const line = document.createElement(host.matches('ul,ol') ? 'li' : 'p');
    if (retry) {
        line.className = 'ui-inline-error';
        const message = document.createElement('span');
        message.setAttribute('role', 'alert');
        message.textContent = text;
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'wb-btn wb-btn-sm wb-btn-secondary';
        button.textContent = wbText('wbEditorRetry', '重试');
        button.addEventListener('click', () => {
            button.disabled = true;
            retry();
        }, {once: true});
        line.append(message, button);
    } else {
        line.className = 'wb-empty';
        line.setAttribute('role', 'status');
        line.textContent = text;
    }
    host.replaceChildren(line);
}

export function morphHTML(el: Element | null | undefined, html: string): void {
        if (!el) return;
        var lib = window.Idiomorph;
        if (lib && typeof lib.morph === 'function') {
            // <details> 开合态与聚焦控件保护：检查器分组是原生 <details>，服务端 open 由
            // s.Open 决定。同一组件重渲染（分组键 data-wb-section 相同）时，不论用户是
            // 手动折叠还是手动展开（如点开了「背景」「边框」），都拦下 open 属性覆盖；
            // 同时拦下当前聚焦输入控件的 value 属性重写，避免打字期间光标复位。
            var keepSectionOpen = new WeakSet<Node>();
            var keepFocusedValue = new WeakSet<Node>();
            var activeEl = typeof document !== 'undefined' ? document.activeElement : null;
            var options = {
                morphStyle: 'innerHTML',
                ignoreActiveValue: true,
                callbacks: {
                    beforeNodeMorphed: function (oldNode: Element, newNode: Element) {
                        var oldSection = oldNode.getAttribute && oldNode.getAttribute('data-wb-section');
                        var newSection = newNode.getAttribute && newNode.getAttribute('data-wb-section');
                        if (oldNode && newNode && oldNode.nodeName === 'DETAILS' && newNode.nodeName === 'DETAILS'
                            && oldSection && oldSection === newSection) {
                            keepSectionOpen.add(oldNode);
                        }
                        var oldPath = oldNode.getAttribute && oldNode.getAttribute('data-wb-path');
                        var newPath = newNode.getAttribute && newNode.getAttribute('data-wb-path');
                        if (activeEl && oldNode === activeEl && oldPath && oldPath === newPath && oldNode.nodeName === newNode.nodeName) {
                            keepFocusedValue.add(oldNode);
                        }
                        return true;
                    },
                    beforeAttributeUpdated: function (name: string, node: Node) {
                        if (name === 'open' && keepSectionOpen.has(node)) return false;
                        if (name === 'value' && keepFocusedValue.has(node)) return false;
                        return true;
                    }
                }
            };
            try {
                lib.morph(el, html, options);
                return;
            } catch (e) {
                // morph 失败不让面板空掉：记录原因后走 innerHTML 兜底。
                console.error('[workbench] idiomorph morph 失败，回退 innerHTML', e);
            }
        }
        el.innerHTML = html;
    }

    /**
     * wbActionValue — core.button「点击动作 → 动作值」联动（纯函数，无 DOM）。
     *
     * 根因：action 与 value 是两个独立字段，切换 action 时 value 不联动，于是
     * 「internal + /shop」切成 native 后 value 仍是 /shop，构建期校验直接失败
     * （button.go validateExtra 的 native 分支只收 tel:/mailto:）。
     *
     * 这里把 value 自动调整为新动作的合法形态；规则逐条镜像 Go 侧校验（校验本身
     * 是唯一真源，不改）：
     *   internal  ^/[A-Za-z0-9/-]{0,200}$                      （站内路径）
     *   external  前缀 http://|https:// 且字符集 [A-Za-z0-9./:?=&%~#+_@-]
     *   anchor    ^[A-Za-z][A-Za-z0-9_-]{0,63}$                （裸 ID，渲染时 jet.go 补 #）
     *   modal     同 anchor
     *   native    ^(tel:|mailto:)[^\s]{3,200}$
     *
     * 返回 { value, hint }：hint 非空表示「无法从旧值推出合法值」，已退化为该动作的
     * 合法前缀骨架 + 面板提示（不伪造号码/邮箱），用户在值里补全即可。
     */
export function wbActionValue(action: unknown, raw: unknown): { value: string; hint: string } {
        var value = String(raw == null ? '' : raw).trim();
        switch (String(action || '')) {
            case 'internal': {
                if (/^\/[A-Za-z0-9/-]{0,200}$/.test(value)) return { value: value, hint: '' };
                return { value: wbInternalPathOf(value), hint: '' };
            }
            case 'external': {
                if (/^https?:\/\/[A-Za-z0-9.\/:?=&%~#+_@-]*$/.test(value)) return { value: value, hint: '' };
                var bare = value.replace(/^\/+/, '');
                if (bare && /^[A-Za-z0-9.\/:?=&%~#+_@-]+$/.test(bare)) return { value: 'https://' + bare, hint: '' };
                return { value: 'https://', hint: wbText('wbSys001', '外链需为 http(s):// 开头的完整地址，请补全域名') };
            }
            case 'anchor':
            case 'modal': {
                var id = wbAnchorIDOf(value);
                if (id) return { value: id, hint: '' };
                return { value: '', hint: wbFormat(wbText('wbSys002', '{type}需填写页内元素 ID（字母开头，不含 #），如 contact'), { type: action === 'modal' ? wbText('wbSys112', '弹窗') : wbText('wbSys110', '锚点') }) };
            }
            case 'native': {
                if (/^(tel:|mailto:)\S{3,200}$/.test(value)) return { value: value, hint: '' };
                var mail = value.match(/[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}/);
                if (mail) return { value: 'mailto:' + mail[0], hint: '' };
                var phone = value.replace(/[^0-9+]/g, '');
                if (phone.replace(/[^0-9]/g, '').length >= 3) return { value: 'tel:' + phone, hint: '' };
                return { value: 'tel:', hint: wbText('wbSys003', '电话/邮件需补全 tel:号码 或 mailto:邮箱（补全前预览会编译失败）') };
            }
            case 'link':
                // 动态绑定动作不需要 value，保持原值不误删用户输入。
                return { value: value, hint: '' };
            default:
                return { value: value, hint: '' };
        }
    }
    /** wbInternalPathOf 从任意旧值里抽出合法站内路径（URL → 取 pathname；无则回退 /）。 */
export function wbInternalPathOf(raw: unknown): string {
        var s = String(raw == null ? '' : raw).trim();
        if (!s || /^[A-Za-z][A-Za-z0-9+.-]*:/.test(s)) {
            var m = s.match(/^https?:\/\/[^/]*(\/[^\s?#]*)?/);
            if (!m) return '/';
            s = m[1] || '/';
        }
        s = s.replace(/^#/, '');
        if (s.charAt(0) !== '/') s = '/' + s;
        s = s.replace(/[^A-Za-z0-9/-]/g, '-').replace(/-{2,}/g, '-').slice(0, 200);
        return s || '/';
    }
    /** wbAnchorIDOf 锚点/弹窗目标 ID：合法直接用；带 # 或路径/URL 时取末段派生。 */
export function wbAnchorIDOf(raw: unknown): string {
        var s = String(raw == null ? '' : raw).trim().replace(/^#/, '');
        if (/^[A-Za-z][A-Za-z0-9_-]{0,63}$/.test(s)) return s;
        var seg = s.replace(/[?#].*$/, '').split('/').filter(function (t) { return !!t; }).pop() || '';
        seg = seg.replace(/[^A-Za-z0-9_-]/g, '');
        if (/^[A-Za-z][A-Za-z0-9_-]{0,63}$/.test(seg)) return seg;
        return '';
    }
    /**
     * WB_FIELD_LINKS 字段联动表（声明式）：源字段变化 → 目标字段按 resolver 归一。
     * 新增联动只加一行，不用改提交路径；resolve(源值, 目标旧值) → { value, hint }。
     */
export interface FieldLink {
    path: string;
    resolve: (source: unknown, previous: unknown) => { value: string; hint: string };
}

// 与模式一起提交固定集合源，避免预览读取到半套配置。手动数据与后台筛选互不覆盖。
function listSource(type: string): FieldLink {
    return {
        path: 'collectionSource',
        resolve: mode => ({value: mode === 'collection' ? String(defaultPropsOf(type).collectionSource || '') : '', hint: ''}),
    };
}

export const WB_FIELD_LINKS: Record<string, Record<string, FieldLink[]>> = {
        'core.productList': {dataMode: [listSource('core.productList')]},
        'core.articleList': {dataMode: [listSource('core.articleList')]},
        'core.button': {
            action: [{ path: 'value', resolve: wbActionValue }]
        }
    };
    /**
     * wbLinkedPatch 计算联动结果（纯函数）：changedPath 形如 'props.action'。
     * 返回 null 表示该字段没有声明联动；否则返回 [{ path, value, changed }]。
     */
export function wbLinkedPatch(node: ComponentNode | null | undefined, changedPath: unknown): Array<{ path: string; value: string; changed: boolean }> | null {
        if (!node || !node.type) return null;
        var spec = WB_FIELD_LINKS[node.type];
        if (!spec) return null;
        var m = /^props\.([A-Za-z0-9_.]+)$/.exec(String(changedPath || ''));
        if (!m) return null;
        var links = spec[m[1]] as FieldLink[] | undefined;
        if (!links) return null;
        var props = node.props || {};
        var src = props[m[1]];
        return links.map(function (link) {
            var old = props[link.path];
            var res = link.resolve(src, old);
            var oldStr = old == null ? '' : String(old);
            return { path: 'props.' + link.path, value: res.value, changed: oldStr !== res.value };
        });
    }
    /**
     * wbFieldHints 当前节点上「已声明联动但值仍非法」的提示（面板就地展示）。
     * 用同一份 wbActionValue 判定，避免提示与联动规则漂移。
     */
export function wbFieldHints(node: ComponentNode | null | undefined): Array<{ path: string; text: string }> {
        var out: Array<{ path: string; text: string }> = [];
        if (!node || !node.type) return out;
        var spec = WB_FIELD_LINKS[node.type];
        if (!spec) return out;
        var props = node.props || {};
        Object.keys(spec).forEach(function (srcKey) {
            spec[srcKey].forEach(function (link) {
                var res = link.resolve(props[srcKey], props[link.path]);
                if (res.hint) out.push({ path: 'props.' + link.path, text: res.hint });
            });
        });
        return out;
    }

    /** 解析颜色值：支持 #rgb/#rgba/#rrggbb/#rrggbbaa、rgb()/rgba()、transparent；不可解析返回 null。 */
export function wbParseColor(raw: unknown): { h: number; s: number; v: number; a: number } | null {
        var str = String(raw == null ? '' : raw).trim().toLowerCase();
        if (!str) return null;
        if (str === 'transparent' || str === 'none') return { h: 0, s: 0, v: 0, a: 0 };
        var hsv, m = str.match(/^#([0-9a-f]{3,8})$/);
        if (m) {
            var x = m[1];
            if (x.length === 3 || x.length === 4) x = x.split('').map(function (c: string) { return c + c; }).join('');
            if (x.length !== 6 && x.length !== 8) return null;
            hsv = wbRgbToHsv(parseInt(x.slice(0, 2), 16), parseInt(x.slice(2, 4), 16), parseInt(x.slice(4, 6), 16));
            return { h: hsv[0], s: hsv[1], v: hsv[2], a: x.length === 8 ? parseInt(x.slice(6, 8), 16) / 255 : 1 };
        }
        var m2 = str.match(/^rgba?\(([^)]+)\)$/);
        if (m2) {
            var p = m2[1].split(/[,\s\/]+/).filter(function (t: string) { return t !== ''; });
            if (p.length < 3) return null;
            var ch = function (t: string) { return t.indexOf('%') >= 0 ? parseFloat(t) / 100 * 255 : parseFloat(t); };
            hsv = wbRgbToHsv(ch(p[0]), ch(p[1]), ch(p[2]));
            var al = p.length > 3 ? (p[3].indexOf('%') >= 0 ? parseFloat(p[3]) / 100 : parseFloat(p[3])) : 1;
            if (isNaN(al)) al = 1;
            return { h: hsv[0], s: hsv[1], v: hsv[2], a: Math.max(0, Math.min(1, al)) };
        }
        var m3 = str.match(/^hsla?\(([^)]+)\)$/);
        if (m3) {
            var q = m3[1].split(/[,\s\/]+/).filter(function (t: string) { return t !== ''; });
            if (q.length < 3) return null;
            var hh = parseFloat(q[0]), ss = parseFloat(q[1]), ll = parseFloat(q[2]);
            if (isNaN(hh) || isNaN(ss) || isNaN(ll)) return null;
            var hsv3 = wbHslToHsv(((hh % 360) + 360) % 360, Math.max(0, Math.min(100, ss)), Math.max(0, Math.min(100, ll)));
            var al3 = q.length > 3 ? (q[3].indexOf('%') >= 0 ? parseFloat(q[3]) / 100 : parseFloat(q[3])) : 1;
            if (isNaN(al3)) al3 = 1;
            return { h: hsv3[0], s: hsv3[1], v: hsv3[2], a: Math.max(0, Math.min(1, al3)) };
        }
        return null;
    }
    /** HSL(0-360, 0-100, 0-100) → HSV(0-360, 0-1, 0-1)。 */
export function wbHslToHsv(hDeg: number, sPct: number, lPct: number): [number, number, number] {
        var s = sPct / 100, l = lPct / 100;
        var v = l + s * Math.min(l, 1 - l);
        var sv = v === 0 ? 0 : 2 * (1 - l / v);
        return [hDeg, sv, v];
    }
export function wbHsvToRgb(h: number, s: number, v: number): [number, number, number] {
        h = ((h % 360) + 360) % 360;
        var c = v * s, x = c * (1 - Math.abs(((h / 60) % 2) - 1)), m = v - c, r = 0, g = 0, b = 0;
        if (h < 60) { r = c; g = x; } else if (h < 120) { r = x; g = c; }
        else if (h < 180) { g = c; b = x; } else if (h < 240) { g = x; b = c; }
        else if (h < 300) { r = x; b = c; } else { r = c; b = x; }
        return [Math.round((r + m) * 255), Math.round((g + m) * 255), Math.round((b + m) * 255)];
    }
export function wbRgbToHsv(r: number, g: number, b: number): [number, number, number] {
        r /= 255; g /= 255; b /= 255;
        var max = Math.max(r, g, b), min = Math.min(r, g, b), d = max - min, h = 0;
        if (d) {
            if (max === r) h = 60 * (((g - b) / d) % 6);
            else if (max === g) h = 60 * ((b - r) / d + 2);
            else h = 60 * ((r - g) / d + 4);
        }
        if (h < 0) h += 360;
        return [h, max ? d / max : 0, max];
    }
export const WB_CP_CHECKER = 'repeating-conic-gradient(#d0d5dd 0% 25%, #fff 0% 50%)';

    /**
     * wbColorPicker 颜色控件（WP 风格内联取色器）。
     *
     * 结构：[文本输入框][色块按钮] + 浮层（饱和度/明度方块 + 色相条 + 透明度条 + 预览 + 预设色 + 透明按钮）。
     * 透明与 WP 一致：直接把不透明度拉到 0（或点「透明」），输出 transparent；
     * 半透明输出 rgba(r, g, b, a)；不透明输出 #rrggbb。文本框接受任意 CSS 值（含 var(--token)）。
     *
     * opts: { value, placeholder, onInput(value, final) }
     * 返回带 value getter/setter 的 root（可放进主题面板 allInputs 收集，与公共下拉一致）。
     */
export interface ColorPickerOptions {
    value?: unknown;
    placeholder?: string;
    /** 空值时用来展示「继承来的颜色」：色块显示它，但输入框仍为空。 */
    preview?: string;
    onInput?: (value: string, final: boolean) => void;
}

export function wbColorPicker(options?: ColorPickerOptions) {
        var opts: ColorPickerOptions = options || {};
        var root = document.createElement('div'); root.className = 'wb-color-row';
        var input = document.createElement('input'); input.type = 'text'; input.className = 'wb-color-text form-input form-input--sm';
        // 空值提示「选择颜色」而不是一长串格式，避免看起来像必须手填的表单。
        input.placeholder = opts.placeholder || wbText('wbSys004', '选择颜色');
        input.title = wbText('wbSys005', '支持 #rrggbb、rgb()、transparent、var(--token)');
        input.value = opts.value == null ? '' : String(opts.value);
        var swatch = document.createElement('button'); swatch.type = 'button'; swatch.className = 'wb-color-swatch';
        swatch.title = wbText('wbSys006', '选择颜色 / 调整透明度');

        var panel = document.createElement('div'); panel.className = 'wb-cp'; panel.hidden = true;
        var sv = document.createElement('div'); sv.className = 'wb-cp-sv';
        var svDot = document.createElement('span'); svDot.className = 'wb-cp-dot'; sv.appendChild(svDot);
        var hue = document.createElement('div'); hue.className = 'wb-cp-strip wb-cp-hue';
        var hueDot = document.createElement('span'); hueDot.className = 'wb-cp-dot'; hue.appendChild(hueDot);
        var alpha = document.createElement('div'); alpha.className = 'wb-cp-strip wb-cp-alpha';
        var alphaDot = document.createElement('span'); alphaDot.className = 'wb-cp-dot'; alpha.appendChild(alphaDot);
        var row = document.createElement('div'); row.className = 'wb-cp-row';
        var preview = document.createElement('span'); preview.className = 'wb-cp-preview';
        var hex = document.createElement('input'); hex.type = 'text'; hex.className = 'wb-cp-hex form-input form-input--sm';
        var clearBtn = document.createElement('button'); clearBtn.type = 'button'; clearBtn.className = 'wb-btn wb-btn-sm wb-btn-secondary';
        clearBtn.textContent = wbText('wbSys007', '透明');
        row.appendChild(preview); row.appendChild(hex); row.appendChild(clearBtn);
        // 格式切换 + 吸管 + 收藏（WP 式）
        var toolsRow = document.createElement('div'); toolsRow.className = 'wb-cp-tools';
        ['hexa', 'rgba', 'hsla'].forEach(function (f) {
            var b = document.createElement('button'); b.type = 'button';
            b.className = 'wb-cp-fmt' + (fmt === f ? ' is-active' : '');
            b.textContent = f.toUpperCase();
            b.addEventListener('click', function (e: MouseEvent) {
                e.stopPropagation();
                fmt = f;
                Array.from(toolsRow.querySelectorAll('.wb-cp-fmt')).forEach(function (x: Element) { x.classList.toggle('is-active', x === b); });
                sync();
            });
            toolsRow.appendChild(b);
        });
        if (window.EyeDropper) {
            var eyeBtn = document.createElement('button'); eyeBtn.type = 'button'; eyeBtn.className = 'wb-btn wb-btn-sm wb-btn-secondary';
            eyeBtn.textContent = wbText('wbSys008', '吸管');
            eyeBtn.title = wbText('wbSys009', '从屏幕取色');
            eyeBtn.addEventListener('click', function (e: MouseEvent) {
                e.stopPropagation();
                new window.EyeDropper!().open().then(function (res: { sRGBHex: string }) {
                    applyRaw(res.sRGBHex); sync(); emit(true);
                }).catch(function () { /* 用户取消 */ });
            });
            toolsRow.appendChild(eyeBtn);
        }
        var favBtn = document.createElement('button'); favBtn.type = 'button'; favBtn.className = 'wb-btn wb-btn-sm wb-btn-secondary';
        favBtn.textContent = wbText('wbSys010', '收藏');
        favBtn.title = wbText('wbSys011', '把当前颜色加入收藏');
        favBtn.addEventListener('click', function (e: MouseEvent) { e.stopPropagation(); addFav(value()); });
        toolsRow.appendChild(favBtn);
        var favRow = document.createElement('div'); favRow.className = 'wb-cp-presets';
        var presets = document.createElement('div'); presets.className = 'wb-cp-presets';
        panel.appendChild(sv); panel.appendChild(hue); panel.appendChild(alpha); panel.appendChild(row);
        panel.appendChild(toolsRow); panel.appendChild(favRow); panel.appendChild(presets);
        // 色块在前：第一眼就是一个取色控件，而不是「需要手填的输入框」。
        root.appendChild(swatch); root.appendChild(input); root.appendChild(panel);

        var h = 214, s = 0.83, v = 0.93, a = 1;
        // 空值时从继承色开始调色，打开取色器就能接着改，而不是从默认蓝开始。
        var init = wbParseColor(opts.value) || (opts.preview ? wbParseColor(opts.preview) : null);
        if (init) { h = init.h; s = init.s; v = init.v; a = init.a; }

        var fmt = 'hexa';   // 输出格式：hex / hexa / rgba / hsla
        function rgb() { return wbHsvToRgb(h, s, v); }
        function pad(n: number) { return ('0' + Math.round(n).toString(16)).slice(-2); }
        function alphaStr() { return String(Math.round(a * 100) / 100); }
        function value() {
            var c = rgb();
            if (a <= 0.002) return 'transparent';
            if (fmt === 'rgba') {
                return 'rgba(' + c[0] + ', ' + c[1] + ', ' + c[2] + ', ' + alphaStr() + ')';
            }
            if (fmt === 'hsla') {
                // HSV → HSL：亮度 L = V(1 - S/2)，饱和度 S_hsl = (V - L) / min(L, 1-L)
                var l = v * (1 - s / 2);
                var sh = (l <= 0 || l >= 1) ? 0 : (v - l) / Math.min(l, 1 - l);
                return 'hsla(' + Math.round(h) + ', ' + Math.round(sh * 100) + '%, ' + Math.round(l * 100) + '%, ' + alphaStr() + ')';
            }
            if (fmt === 'hex' || a >= 0.998) return '#' + pad(c[0]) + pad(c[1]) + pad(c[2]);
            // hexa：#rrggbbaa
            return '#' + pad(c[0]) + pad(c[1]) + pad(c[2]) + pad(a * 255);
        }
        function sync() {
            var c = rgb(), solid = 'rgb(' + c.join(',') + ')', soft = 'rgba(' + c.join(',') + ',' + a + ')';
            sv.style.background = 'hsl(' + Math.round(h) + ', 100%, 50%)';
            svDot.style.left = (s * 100) + '%';
            svDot.style.top = ((1 - v) * 100) + '%';
            svDot.style.background = solid;
            hueDot.style.left = (h / 360 * 100) + '%';
            alphaDot.style.left = (a * 100) + '%';
            alpha.style.backgroundImage = 'linear-gradient(to right, rgba(' + c.join(',') + ',0), ' + solid + '), ' +
                WB_CP_CHECKER;
            // 色块必须反映输入值：空值/非颜色 token 不能显示内部默认色，
            // 否则空字段也挂着一块实色，看起来像已经设置了。
            var rawVal = input.value.trim();
            var parsedVal = rawVal ? wbParseColor(rawVal) : null;
            var inheritedVal = !rawVal && opts.preview ? wbParseColor(opts.preview) : null;
            root.classList.toggle('is-empty', !rawVal);
            root.classList.toggle('is-token', !!rawVal && !parsedVal);
            root.classList.toggle('is-inherited', !rawVal && !!opts.preview);
            // 预览/色块用 background-image 叠加棋盘格：只设 backgroundColor 会被
            // CSS 里的棋盘格底衬盖住，表现为「有颜色值但预览全透明」。
            if (!rawVal || !parsedVal) {
                var show = inheritedVal
                    ? 'linear-gradient(' + String(opts.preview) + ',' + String(opts.preview) + '), ' + WB_CP_CHECKER
                    : WB_CP_CHECKER;
                swatch.style.backgroundImage = show;
                preview.style.backgroundImage = show;
            } else {
                preview.style.backgroundImage = 'linear-gradient(' + soft + ',' + soft + '), ' + WB_CP_CHECKER;
                swatch.style.backgroundImage = 'linear-gradient(' + soft + ',' + soft + '), ' + WB_CP_CHECKER;
            }
            hex.value = value();
        }
        function emit(final?: boolean) {
            var v2 = value();
            // 输入框先落到新值再同步色块；否则从空值开始拖动时色块仍显示空态。
            if (input.value !== v2) { input.value = v2; sync(); }
            if (opts.onInput) opts.onInput(v2, !!final);
        }
        function applyRaw(raw: string) {
            var p = wbParseColor(raw);
            if (p) { h = p.h; s = p.s; v = p.v; a = p.a; }
            sync();
        }
        function drag(el: HTMLElement, handler: (ev: PointerEvent, final: boolean) => void) {
            el.addEventListener('pointerdown', function (e: PointerEvent) {
                e.preventDefault(); e.stopPropagation();
                try { el.setPointerCapture(e.pointerId); } catch (err) { /* 忽略 */ }
                var move = function (ev: PointerEvent) { handler(ev, false); };
                var up = function (ev: PointerEvent) {
                    el.removeEventListener('pointermove', move);
                    el.removeEventListener('pointerup', up);
                    el.removeEventListener('pointercancel', up);
                    handler(ev, true);
                };
                el.addEventListener('pointermove', move);
                el.addEventListener('pointerup', up);
                el.addEventListener('pointercancel', up);
                handler(e, false);
            });
        }
        drag(sv, function (ev, final) {
            var r = sv.getBoundingClientRect();
            s = Math.max(0, Math.min(1, (ev.clientX - r.left) / Math.max(1, r.width)));
            v = Math.max(0, Math.min(1, 1 - (ev.clientY - r.top) / Math.max(1, r.height)));
            sync(); emit(final);
        });
        drag(hue, function (ev, final) {
            var r = hue.getBoundingClientRect();
            h = Math.max(0, Math.min(359.9, (ev.clientX - r.left) / Math.max(1, r.width) * 360));
            sync(); emit(final);
        });
        drag(alpha, function (ev, final) {
            var r = alpha.getBoundingClientRect();
            a = Math.max(0, Math.min(1, (ev.clientX - r.left) / Math.max(1, r.width)));
            sync(); emit(final);
        });
        hex.addEventListener('change', function () {
            var p = wbParseColor(hex.value);
            if (!p) { hex.value = value(); return; }
            h = p.h; s = p.s; v = p.v; a = p.a; sync(); emit(true);
        });
        clearBtn.addEventListener('click', function (e: MouseEvent) { e.stopPropagation(); a = 0; sync(); emit(true); });
        ['#2563eb', '#0ea5e9', '#10b981', '#f59e0b', '#ef4444', '#8b5cf6', '#111827', '#6b7280', '#ffffff', 'transparent'].forEach(function (c: string) {
            var chip = document.createElement('button'); chip.type = 'button'; chip.className = 'wb-cp-chip';
            chip.title = c === 'transparent' ? wbText('wbSys007', '透明') : c;
            chip.style.backgroundColor = c;
            chip.addEventListener('click', function (e: MouseEvent) { e.stopPropagation(); applyRaw(c); emit(true); });
            presets.appendChild(chip);
        });
        input.addEventListener('change', function () {
            applyRaw(input.value);
            if (opts.onInput) opts.onInput(input.value, true);
        });
        function place() {
            panel.hidden = false;
            var r = swatch.getBoundingClientRect(), w = 236, hh = panel.offsetHeight || 250;
            panel.style.left = Math.max(8, Math.min(r.right - w, window.innerWidth - w - 8)) + 'px';
            var top = r.bottom + 6;
            if (top + hh > window.innerHeight - 8) top = Math.max(8, r.top - hh - 6);
            panel.style.top = top + 'px';
        }
        swatch.addEventListener('click', function (e: MouseEvent) {
            e.stopPropagation();
            if (panel.hidden) { sync(); place(); } else { panel.hidden = true; }
        });
        panel.addEventListener('pointerdown', function (e: PointerEvent) { e.stopPropagation(); });
        // 自清理监听：控件 DOM 被移除（检查器重渲染）后，本监听器自行注销。
        // 原来每次渲染一个颜色控件都会向 document 挂一个永不释放的监听器，
        // 闭包同时持有 panel/root，编辑会话越久泄漏越多。
        document.addEventListener('pointerdown', function onDocDown(e: PointerEvent) {
            if (!document.documentElement.contains(root)) {
                document.removeEventListener('pointerdown', onDocDown);
                return;
            }
            if (!panel.hidden && !root.contains(e.target as Node)) panel.hidden = true;
        });

        // 收藏色（localStorage 持久化，跨组件共用）
        var FAV_KEY = 'wb.colorFavs';
        function readFavs(): string[] {
            try {
                var l = JSON.parse(localStorage.getItem(FAV_KEY) || '[]') as string[];
                return Array.isArray(l) ? l : [];
            } catch (e) { return []; }
        }
        function renderFavs() {
            favRow.innerHTML = '';
            readFavs().forEach(function (c: string) {
                var chip = document.createElement('button'); chip.type = 'button'; chip.className = 'wb-cp-chip';
                chip.title = c; chip.style.backgroundColor = c;
                chip.addEventListener('click', function (e: MouseEvent) { e.stopPropagation(); applyRaw(c); sync(); emit(true); });
                favRow.appendChild(chip);
            });
        }
        function addFav(c: string) {
            if (!c) return;
            var list = readFavs().filter(function (x: string) { return x !== c; });
            list.unshift(c);
            try { localStorage.setItem(FAV_KEY, JSON.stringify(list.slice(0, 14))); } catch (e) { /* 忽略配额错误 */ }
            renderFavs();
        }
        renderFavs();

        sync();
        Object.defineProperty(root, 'value', {
            configurable: true,
            get: function () { return input.value; },
            set: function (v2) { input.value = v2 == null ? '' : String(v2); applyRaw(input.value); }
        });
        return root;
    }

    /**
     * 主题主色（工作台色板默认值）。
     * 组件未设置颜色时，色板回退到当前主题的主色，而不是硬编码的蓝色——
     * 与「主题设置」保持一致，避免「改了主题色，组件面板还是默认蓝」。
     */
export function themePrimary() {
        var settings = recordOf(meta.themeSettings);
        var colors = recordOf(settings?.colors);
        const pageColor = window.__wb?.doc?.settings?.themeOverride?.colors?.primary?.trim();
        var primary = pageColor || colors?.primary;
        if (typeof primary === 'string' && /^#[0-9a-fA-F]{3,8}$/.test(primary.trim())) return primary.trim();
        return '#3d444f';   // 项目默认主色（theme.css --c-primary）
    }

function recordOf(value: unknown): Record<string, unknown> | undefined {
    return value !== null && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : undefined;
}

/** 数据岛按组件类型提供扁平控件数组。 */
export let componentSchemas = parseJSON<ComponentSchemas>(islandText('wb-schemas'), {});

    /** schema key → 面板中文标签（缺省回退 key 本身）。 */
export const CONTROL_LABELS = {
        container: wbText('wbSys012', '容器'), heading: wbText('wbSys013', '标题'), text2: wbText('wbSys014', '文本'), image: wbText('wbSys015', '图片'), gallery: wbText('wbSys016', '图集'),
        button: wbText('wbSys017', '按钮'), divider: wbText('wbSys018', '分隔线'), spacer: wbText('wbSys019', '间隔'), globalref: wbText('wbSys020', '全局块'),
        text: wbText('wbSys021', '文本内容'), tag: wbText('wbSys022', '语义标签'), color: wbText('wbSys023', '颜色'), weight: wbText('wbSys024', '字重'),
        letterSpacing: wbText('wbSys025', '字间距'), transform: wbText('wbSys026', '大小写转换'), lineClamp: wbText('wbSys027', '多行截断'),
        textShadow: wbText('wbSys028', '文字阴影'), fontSize: wbText('wbSys029', '字号'), fontWeight: wbText('wbSys024', '字重'),
        background: wbText('wbSys030', '背景色'), border: wbText('wbSys031', '边框颜色'), shadow: wbText('wbSys032', '阴影级别'),
        variant: wbText('wbSys033', '外观风格'), radius: wbText('wbSys034', '圆角'), hoverLift: wbText('wbSys035', '悬停上浮'), spacing: wbText('wbSys036', '间距'),
        hoverShift: wbText('wbSys037', '悬停位移'), action: wbText('wbSys038', '点击动作'), value: wbText('wbSys039', '跳转地址'), target: wbText('wbSys040', '打开方式'),
        rel: wbText('wbSys041', '链接关系'), source: wbText('wbSys042', '图标来源'), name: wbText('wbSys043', '名称'),
        position: wbText('wbSys044', '位置'), kind: wbText('wbSys045', '类型'), iconName: wbText('wbSys046', '图标样式'), align: wbText('wbSys047', '对齐'),
        style: wbText('wbSys048', '样式'), mode: wbText('wbSys049', '展示模式'), aspectRatio: wbText('wbSys050', '宽高比'), aspectRatioValue: wbText('wbSys051', '自定义宽高比'),
        objectFit: wbText('wbSys052', '填充方式'), borderWidth: wbText('wbSys053', '边框宽度'), borderColor: wbText('wbSys031', '边框颜色'),
        clickAction: wbText('wbSys054', '点击行为'), defaultLink: wbText('wbSys055', '默认链接'), captionMode: wbText('wbSys056', '说明方式'),
        caption: wbText('wbSys057', '说明文字'), fallback: wbText('wbSys058', '兜底文本'), title: wbText('wbSys013', '标题'), sizes: wbText('wbSys059', '响应式尺寸'),
        src: wbText('wbSys060', '图片地址'), alt: wbText('wbSys061', '替代文字'), width: wbText('wbSys062', '宽度'), height: wbText('wbSys063', '高度'),
        inlineSvg: wbText('wbSys064', '内联 SVG'), sticky: wbText('wbSys065', '滚动吸顶'), stickyTop: wbText('wbSys066', '吸顶偏移'),
        entrance: wbText('wbSys067', '入场动画'), bgGradient: wbText('wbSys068', '背景渐变'), bgImage: wbText('wbSys069', '背景图'),
        borderStyle: wbText('wbSys070', '边框样式'), overlay: wbText('wbSys071', '遮罩强度'), columns: wbText('wbSys072', '栅格列数'),
        headers: wbText('wbSys073', '表头列'), rows: wbText('wbSys074', '数据行'), striped: wbText('wbSys075', '斑马纹'), bordered: wbText('wbSys076', '边框'),
        question: wbText('wbSys077', '问题'), answer: wbText('wbSys078', '回答'), open: wbText('wbSys079', '默认展开'), author: wbText('wbSys080', '作者'),
        targetDate: wbText('wbSys081', '目标时间'), showDays: wbText('wbSys082', '显示天'), submitLabel: wbText('wbSys083', '提交文字'),
        method: wbText('wbSys084', '提交方式'), action2: wbText('wbSys085', '提交地址'), fields: wbText('wbSys086', '表单字段'),
        placeholder: wbText('wbSys087', '占位提示'), required: wbText('wbSys088', '必填'), options: wbText('wbSys089', '选项'), label2: wbText('wbSys090', '字段标签')
    };
export function controlLabel(key: string): string { return (CONTROL_LABELS as Record<string, string>)[key] || key; }

    /** 枚举值 → 面板显示名(分段按钮用);缺省回退原值。 */
export const OPTION_LABELS = {
        h1: 'H1', h2: 'H2', h3: 'H3', h4: 'H4', h5: 'H5', h6: 'H6',
        div: wbText('wbSys012', '容器'), section: wbText('wbSys091', '区块'), article: wbText('wbSys092', '文章'), header: wbText('wbSys093', '页头'), footer: wbText('wbSys094', '页脚'), main: wbText('wbSys095', '主体'),
        solid: wbText('wbSys096', '实线'), dashed: wbText('wbSys097', '虚线'), dotted: wbText('wbSys098', '点线'), double: wbText('wbSys099', '双线'),
        column: wbText('wbSys100', '纵向'), row: wbText('wbSys101', '横向'),
        'flex-start': wbText('wbSys102', '起始'), center: wbText('wbSys103', '居中'), 'flex-end': wbText('wbSys104', '末端'),
        'space-between': wbText('wbSys105', '两端'), 'space-around': wbText('wbSys106', '环绕'), stretch: wbText('wbSys107', '拉伸'),
        internal: wbText('wbSys108', '站内'), external: wbText('wbSys109', '外链'), anchor: wbText('wbSys110', '锚点'), native: wbText('wbSys111', '电话邮件'), modal: wbText('wbSys112', '弹窗'), link: wbText('wbSys113', '链接'),
        self: wbText('wbSys114', '当前页'), blank: wbText('wbSys115', '新窗口'), none: wbText('wbSys116', '无'), nofollow: 'nofollow',
        grid: wbText('wbSys117', '网格'), carousel: wbText('wbSys118', '轮播'), original: wbText('wbSys119', '原始'), cover: wbText('wbSys120', '填充'), contain: wbText('wbSys121', '包含'), fill: wbText('wbSys122', '拉伸满'),
        lightbox: wbText('wbSys123', '灯箱'), sm: wbText('wbSys124', '小'), md: wbText('wbSys125', '中'), lg: wbText('wbSys126', '大'), xl: wbText('wbSys127', '特大'), xs: wbText('wbSys128', '特小'),
        solid2: '', underline: wbText('wbSys129', '下划线'), 'line-through': wbText('wbSys130', '删除线'),
        uppercase: wbText('wbSys131', '大写'), lowercase: wbText('wbSys132', '小写'), capitalize: wbText('wbSys133', '首字母'),
        richtext: wbText('wbSys134', '富文本'), plaintext: wbText('wbSys135', '纯文本'),
        'fade-in': wbText('wbSys136', '淡入'), 'slide-up': wbText('wbSys137', '上滑')
    };
export function optionLabel(v: string): string { return (OPTION_LABELS as Record<string, string>)[v] || v; }

    /** 深拷贝（结构化克隆不可用时的兜底）。 */
export function clone<T>(v: T): T { return v === undefined ? (undefined as unknown as T) : JSON.parse(JSON.stringify(v)) as T; }

    /** 组件库清单、插入默认内容与插入节点构造：全部在 catalog.js（目录由应用注入）。
     *  抽成无 DOM 依赖的纯数据/纯函数模块后，node 可以直接 import 求值，
     *  让「组件库条目插入后必须可编译」这条不变量可被自动测试（见
     *  internal/builder/defaults_contract_test.go）；此处 re-export 保持既有
     *  `import { paletteItems, paletteGroups } from '../core.js'` 写法不变。 */
export { paletteItems, paletteGroups, DEFAULT_CONTENT, buildInsertNode,
         alignKeyOf, alignIsPlain, buildDefaultChild, buildDefaultAlignEntry, alignMutation,
         alignFromChildren, configureCatalog, extendDefaultContent,
         paletteSpecItems, paletteTypeOrder, paletteGroupOrder } from './catalog.js';

/**
 * 文章条目：文章选择器控件要用的事实（标题 / slug / 更新时间）。
 * 端点归应用宿主，编辑器只认这几个字段。
 */
export interface ArticleOption {
    id: string;
    title: string;
    slug: string;
    /** 更新时间（unix 毫秒）。显示格式由控件决定。 */
    updatedAt: number;
}

/** 文章搜索入参：q 为空取最近更新；ids 非空时按 id 回填标题。 */
export interface ArticleSearchQuery {
    q: string;
    limit?: number;
    ids?: string[];
}

/** 商品条目：动态字段指定商品选择器要用的事实。 */
export interface ProductOption {
    id: string;
    name: string;
    sku: string;
    slug: string;
    defaultImage?: string;
}

/** 商品搜索入参。 */
export interface ProductSearchQuery {
    projectId?: string;
    q: string;
    limit?: number;
    ids?: string[];
}

/**
 * 宿主适配器：应用实现、编辑器消费的唯一窄端口。
 *
 * 每条方法都是编辑器真正会调用的；多声明一个方法就多一处「工具知道业务」的泄漏。
 * 扩展点（媒体库、业务面板）走 extras，不进这个接口。
 */
export interface EditorHost {
    fetchPreview(wb: EditorInstance): Promise<string>;
    fetchInspector(wb: EditorInstance, node: ComponentNode, reason?: 'tab'): Promise<string>;
    createNavigation(wb: EditorInstance, item: {title: string; path: string; kind: string}): Promise<{id: string; label: string; title: string}>;
    /** 传入画布或候选预览的 iframe；null 为独立的只读交互预览。 */
    submitPreview: (wb: EditorInstance, frame: HTMLIFrameElement | null) => void;
    csrfHeaders(extra?: Record<string, string>): Record<string, string>;
    save(wb: EditorInstance, savedDocument: string): Promise<Record<string, unknown>>;
    afterSave(wb: EditorInstance, savedDocument: string): void;
    onSaved(wb: EditorInstance, data: Record<string, unknown>): void;
    publish(wb: EditorInstance): Promise<boolean>;
    confirmPublish(wb: EditorInstance, run: () => Promise<boolean>): void;
    /** 单节点片段编译（POST /workbench/preview/node）：返回目标子树 HTML 与增量 CSS。 */
    fetchNodePreview?: (wb: EditorInstance, nodeId: string) => Promise<{ html: string; css: string }>;
    presets?: () => BusinessPreset[] | null | undefined;
    blocks?: () => BlockSummary[];
    normalizeAssetURL?: (value: unknown) => string;
    openBusinessPreset: (wb: EditorInstance, preset: BusinessPreset) => void;
    cloneBlock: (block: BlockSummary) => unknown;
    /** 文章选择器：按标题搜索文章，或按 id 回填已选项（缺省时控件明说不可用）。 */
    searchArticles?: (query: ArticleSearchQuery) => Promise<ArticleOption[]>;
    /** 商品选择器：按名称搜索商品，或按 id 回填已选项。 */
    searchProducts?: (query: ProductSearchQuery) => Promise<ProductOption[]>;
    [key: string]: unknown;
}

/**
 * host — 应用宿主适配器。编辑器只调用这些窄操作，不内置应用端点、权限码或表访问。
 * 每个类型的方法由应用在启动前通过 configureHost 注入；未注入时明确失败（不静默回落旧路径）。
 */
let host: EditorHost | null = null;
export function configureHost(next: EditorHost) {
    if (!next) throw new Error('编辑器宿主适配器未提供');
    host = next;
}
export function getHost(): EditorHost {
    if (!host) throw new Error('编辑器宿主适配器未配置');
    return host;
}
export function hasHost() { return !!host; }

/**
 * configureHostExtras 注入应用扩展点（如业务组件专属检查器面板）。
 * 与 configureHost 分开：核心宿主操作保持最小，扩展面板可缺省（缺省即不显示）。
 */
let hostExtras: Record<string, unknown> = {};
export function configureHostExtras(next: Record<string, unknown> | null | undefined) {
    hostExtras = next || {};
}
export function getHostExtras(): Record<string, unknown> { return hostExtras; }

/** configureHostMeta 用应用注入的 bootstrap 覆盖 meta / 初始文档 / schema（同对象引用，模块内只读消费者同步生效）。 */
export function configureHostMeta(nextMeta: Partial<EditorMeta> | null | undefined, nextDoc: BootstrapDocument | null | undefined, nextSchemas: ComponentSchemas | null | undefined) {
    if (nextMeta) Object.assign(meta, nextMeta);
    if (nextDoc) initialDoc = normalizeDoc(nextDoc);
    if (nextSchemas) componentSchemas = nextSchemas;
}

/** normalizeAssetURL 经宿主把媒体值补成可信完整地址（工具只负责展示/回填）。 */
export function normalizeAssetURL(value: unknown): string {
    var normalize = getHost().normalizeAssetURL;
    return normalize ? normalize(value) : String(value == null ? '' : value);
}

/** blocks 当前工程可引用的全局块事实（宿主提供）。 */
export function hostBlocks() {
    var blocks = getHost().blocks;
    return blocks ? (blocks() || []) : [];
}

/** hostCall 调用宿主操作；缺方法时抛出可定位错误，不伪造成功。 */
export function hostCall(name: string, ...args: unknown[]): unknown {
    var h = getHost();
    if (typeof h[name] !== 'function') throw new Error('编辑器宿主未实现操作：' + name);
    return h[name](...args);
}
