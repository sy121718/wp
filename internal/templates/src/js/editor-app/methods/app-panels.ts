import { wbText, wbFormat } from '../../editor/i18n.js';
// editor-app/methods/app-panels.ts — 应用业务面板：页面设置、全局主题与修订历史。
// 端点、评分服务与主题保存属于应用；通用检查器面板在 pkg/builder/editor。
import { showPanelMessage, meta, clone, wbColorPicker } from '../../editor/core.js';
import type { ComponentNode } from '../../../../../../pkg/builder/editor/src/js/editor/contracts.ts';
import type { EditorInstance } from '../../../../../../pkg/builder/editor/src/js/editor/instance.ts';

/**
 * 应用业务面板在通用实例上追加的方法。
 *
 * 通用实例只把设置/全局/检查三个面板声明为可选扩展点；它们在本模块内互调，
 * 因此本层给出必需签名。页面设置面板还附带若干只在应用宿主使用的内部方法。
 */
interface AppPanelEditor extends EditorInstance {
    renderSettingsPanel(): void;
    applyAccessPassword(): void;
    refreshSeoScore(): void;
    bindSettings(body: HTMLElement): void;
    findNodeByType(nodes: ComponentNode[], type: string): ComponentNode | null;
    renderGlobalPanel(): void;
    bindGlobal(body: HTMLElement): void;
    bindThemePresets(body: HTMLElement): void;
    commitGlobalSave(form: Element | null, requestBody: unknown): void;
    setThemePath(obj: object, path: string, value: unknown): void;
    refreshThemeContrast(body: HTMLElement): void;
    bindThemeSession(body: HTMLElement): void;
    recordThemeSession(body: HTMLElement): void;
    syncThemeSession(body: HTMLElement, reset?: boolean): void;
    applyThemeSession(body: HTMLElement, form: HTMLFormElement, snapshot: Record<string, string>): void;
}

/** 一次性的挂载标记：元素只绑定一次监听，避免面板整块替换后监听器累积。 */
const panelBound = new WeakSet<HTMLElement>();
const saveBound = new WeakSet<HTMLElement>();
const diagBound = new WeakSet<HTMLElement>();

/** 把任意值收成按字符串键读取的对象视图；不是对象时返回 null。 */
function recordOf(value: unknown): Record<string, unknown> | null {
    return typeof value === 'object' && value !== null ? (value as Record<string, unknown>) : null;
}

/** 事件目标收窄：只在是 Element 时才允许 closest / getAttribute。 */
function elementOf(target: EventTarget | null): Element | null {
    return target instanceof Element ? target : null;
}

/** 按点分路径读取嵌套值；中途不是对象时返回 undefined（与 reduce 的 o==null 语义一致）。 */
function readByPath(root: unknown, path: string): unknown {
    let cur: unknown = root;
    const parts = path.split('.');
    for (let i = 0; i < parts.length; i++) {
        const record = recordOf(cur);
        if (!record) return undefined;
        cur = record[parts[i]];
    }
    return cur;
}

/** 定位路径的父对象并读末段值；父对象不存在时 parent=false（调用方据此跳过写入）。 */
function probePath(root: unknown, path: string): { parent: boolean; value: unknown } {
    let cur: unknown = root;
    const parts = path.split('.');
    for (let i = 0; i < parts.length - 1; i++) {
        const record = recordOf(cur);
        if (!record) return { parent: false, value: undefined };
        cur = record[parts[i]];
    }
    const record = recordOf(cur);
    if (!record) return { parent: false, value: undefined };
    return { parent: true, value: record[parts[parts.length - 1]] };
}

/** 按点分路径写入嵌套值；中途缺失的对象就地补成空对象。 */
function writeByPath(root: object, path: string, value: unknown): void {
    let cursor = root as Record<string, unknown>;
    const parts = path.split('.');
    for (let i = 0; i < parts.length - 1; i++) {
        const next = cursor[parts[i]];
        if (!next) {
            const made: Record<string, unknown> = {};
            cursor[parts[i]] = made;
            cursor = made;
            continue;
        }
        cursor = next as Record<string, unknown>;
    }
    cursor[parts[parts.length - 1]] = value;
}

/** 解析 data-wb-setting 控件值为对应的 JS 类型（支持 list / int / bool / checkbox / text）。 */
function parseSettingValue(field: Element, raw: string | undefined): unknown {
    if (field instanceof HTMLInputElement && field.type === 'checkbox') return field.checked;
    var kind = field.getAttribute('data-wb-kind');
    if (kind === 'list') return String(raw || '').split(/\s+/).filter(Boolean);
    if (kind === 'int') {
        var n = parseInt(String(raw || '0'), 10);
        return Number.isFinite(n) ? n : 0;
    }
    if (kind === 'bool') return raw === 'true';
    return raw;
}

/** 读取表单控件的值；非表单控件返回 undefined（与原生 .value 缺席一致）。 */
function controlValue(el: Element): string | undefined {
    if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement) return el.value;
    return undefined;
}

// 表单声明端点、请求构造器和目标，面板只负责触发原生提交。
function submitPanel(id: string) {
    const form = document.getElementById(id);
    if (form instanceof HTMLFormElement) form.requestSubmit();
}

/** 解析主题颜色（#hex / rgb(a) / hsl(a)），用于面板实时 WCAG AA 提示。 */
function parseThemeColor(raw: string): [number, number, number] | null {
    const v = String(raw || '').trim().toLowerCase();
    if (!v) return null;
    let m = v.match(/^#([0-9a-f]{3}|[0-9a-f]{6})$/);
    if (m) {
        let h = m[1];
        if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
        return [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16)];
    }
    m = v.match(/^rgba?\(([^)]+)\)$/);
    if (m) {
        const parts = m[1].split(',').map(x => x.trim());
        if (parts.length < 3) return null;
        const conv = (x: string, max: number) => {
            const pct = x.endsWith('%');
            const n = parseFloat(x);
            if (!Number.isFinite(n)) return NaN;
            return Math.max(0, Math.min(max, pct ? n * max / 100 : n));
        };
        const rgb: [number, number, number] = [conv(parts[0], 255), conv(parts[1], 255), conv(parts[2], 255)];
        return rgb.some(Number.isNaN) ? null : rgb;
    }
    m = v.match(/^hsla?\(([^)]+)\)$/);
    if (m) {
        const parts = m[1].split(',').map(x => x.trim());
        if (parts.length < 3) return null;
        let h = parseFloat(parts[0]);
        const sValue = parseFloat(parts[1]) / 100, lValue = parseFloat(parts[2]) / 100;
        if (!Number.isFinite(h) || !Number.isFinite(sValue) || !Number.isFinite(lValue)) return null;
        h = ((h % 360) + 360) % 360;
        const c = (1 - Math.abs(2 * lValue - 1)) * sValue;
        const x = c * (1 - Math.abs((h / 60) % 2 - 1));
        const mm = lValue - c / 2;
        let rr = 0, gg = 0, bb = 0;
        if (h < 60) { rr = c; gg = x; } else if (h < 120) { rr = x; gg = c; }
        else if (h < 180) { gg = c; bb = x; } else if (h < 240) { gg = x; bb = c; }
        else if (h < 300) { rr = x; bb = c; } else { rr = c; bb = x; }
        return [(rr + mm) * 255, (gg + mm) * 255, (bb + mm) * 255];
    }
    return null;
}

function themeContrastRatio(fg: string, bg: string): number {
    const a = parseThemeColor(fg), b = parseThemeColor(bg);
    if (!a || !b) return 0;
    const lum = (c: [number, number, number]) => {
        const lin = (n: number) => { const s = n / 255; return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4); };
        return 0.2126 * lin(c[0]) + 0.7152 * lin(c[1]) + 0.0722 * lin(c[2]);
    };
    const la = lum(a), lb = lum(b);
    const hi = Math.max(la, lb), lo = Math.min(la, lb);
    return (hi + 0.05) / (lo + 0.05);
}

interface ThemeFormSession {
    baseline: Record<string, string>;
    current: Record<string, string>;
    history: Array<Record<string, string>>;
}
const themeSessions = new WeakMap<HTMLFormElement, ThemeFormSession>();

function readThemeFormSnapshot(form: HTMLFormElement): Record<string, string> {
    const out: Record<string, string> = {};
    form.querySelectorAll<HTMLElement>('[data-wb-theme-path]').forEach(function (el) {
        const path = el.getAttribute('data-wb-theme-path') || el.getAttribute('name') || '';
        if (!path) return;
        let value = '';
        if (el instanceof HTMLInputElement || el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement) {
            value = el.value || '';
        } else {
            const name = el.getAttribute('data-wb-theme-color') || '';
            const hidden = name ? el.querySelector<HTMLInputElement>('input[type=hidden][name="' + name + '"]') : null;
            const text = el.querySelector<HTMLInputElement>('.wb-color-text');
            if (hidden instanceof HTMLInputElement) value = hidden.value || '';
            else if (text instanceof HTMLInputElement) value = text.value || '';
        }
        out[path] = value;
    });
    return out;
}

function sameThemeSnapshot(a: Record<string, string>, b: Record<string, string>): boolean {
    const ak = Object.keys(a), bk = Object.keys(b);
    if (ak.length !== bk.length) return false;
    for (let i = 0; i < ak.length; i++) {
        if (a[ak[i]] !== b[ak[i]]) return false;
    }
    return true;
}

function themeSnapshotDiff(a: Record<string, string>, b: Record<string, string>): number {
    let count = 0;
    const keys: Record<string, boolean> = {};
    Object.keys(a).forEach(function (k) { keys[k] = true; });
    Object.keys(b).forEach(function (k) { keys[k] = true; });
    Object.keys(keys).forEach(function (k) { if ((a[k] || '') !== (b[k] || '')) count++; });
    return count;
}

export const appPanelMethods = {
            // ---- 页面设置面板 （docs/09 §3）----
            // 表单与评分均由服务端渲染；客户端只做「值变更 → 回写 doc.settings → 刷新画布/评分」。
            renderSettingsPanel() {
                var hostNode = document.getElementById('wb-settings-body');
                if (!hostNode) return;
                // 收窄后另存 const：事件回调闭包里仍是非空元素。
                const host = hostNode;
                var self = this;
                // 成功监听必须挂在**存活的外壳**上：面板与「设置访问密码」是两个兄弟
                // 表单写同一个区域，挂在某一个表单上时，另一个表单成功就收不到事件
                // （密码哈希回填链因此断开）。write:success 从发起表单冒泡，按
                // data-write-builder 区分是谁成功。
                if (!panelBound.has(host)) {
                    panelBound.add(host);
                    host.addEventListener('write:success', function (e: Event) {
                        var owner = elementOf(e.target);
                        // 一律读 id 属性，不用 `.id`：表单里有 name="id" 的控件时，
                        // 该控件会遮蔽表单自身的 id 属性（真实 Chrome 实测）。
                        var formID = owner ? owner.getAttribute('id') || '' : '';
                        if (formID === 'wb-settings-form') {
                            self.bindSettings(host);
                            self.refreshSeoScore();
                            return;
                        }
                        // 「设置访问密码」只换同一块面板：回填新哈希后不必再请求评分。
                        if (formID === 'wb-settings-password-form') {
                            const input = host.querySelector('[name=wb-access-password]');
                            if (input instanceof HTMLInputElement) input.value = '';
                            self.bindSettings(host);
                            return;
                        }
                        if (formID === 'wb-seo-form') self.bindSettings(host);
                    });
                }
                // 面板输入是整份编辑器文档：由 workbench-settings 提供对象，写基座发送。
                submitPanel('wb-settings-form');
            },
            // 访问密码重设（PIPE-6 AccessGuard）：明文只在这一跳里出现，服务端 bcrypt
            // 后借 data-wb-apply 的隐藏字段回填哈希 —— 明文绝不写进文档
            // （文档会进 page_revisions 与历史版本，密码不该出现在那里）。
            applyAccessPassword() {
                var body = document.getElementById('wb-settings-body');
                if (!body) return;
                var input = body.querySelector('[name=wb-access-password]');
                if (!(input instanceof HTMLInputElement)) return;
                if (input.value) submitPanel('wb-settings-password-form');
            },
            refreshSeoScore() {
                // 评分区是设置面板内的子区域：请求同样走写基座，失败只落本宿主的错误区。
                submitPanel('wb-seo-form');
            },
            bindSettings(body: HTMLElement) {
                var self = this;
                function setByPath(path: string, value: unknown) {
                    writeByPath(self.doc, path, value);
                    self.saveState = 'dirty';
                    self.refreshCanvas();
                }
                // 覆盖式绑定：面板 DOM 每次整块替换，避免监听器累积。
                body.onchange = function (e: Event) {
                    var el = elementOf(e.target);
                    var field = el ? el.closest('[data-wb-setting]') : null;
                    if (!field || field.tagName === 'BUTTON') return;
                    var path = field.getAttribute('data-wb-setting') || '';
                    var value = parseSettingValue(field, controlValue(field));
                    self.snapshot();
                    setByPath(path, value);
                    if (path.indexOf('settings.seo.') === 0) self.refreshSeoScore();
                };
                var pendingSlot = (window as unknown as { __wbPendingSlotFocus?: string }).__wbPendingSlotFocus;
                if (pendingSlot) {
                    var slotSelMap: Record<string, string> = {
                        header: 'settings.structureOverride.headerTemplateId',
                        footer: 'settings.structureOverride.footerTemplateId',
                        announcement: 'settings.structureOverride.announcementTemplateId',
                        popup: 'settings.structureOverride.popupTemplateId',
                    };
                    var wantPath = slotSelMap[pendingSlot];
                    if (wantPath) {
                        var targetInput = body.querySelector('[data-wb-setting="' + wantPath + '"]');
                        if (targetInput instanceof HTMLElement) {
                            delete (window as unknown as { __wbPendingSlotFocus?: string }).__wbPendingSlotFocus;
                            targetInput.scrollIntoView({ block: 'center' });
                            targetInput.focus();
                        }
                    }
                }
                body.onclick = function (e: Event) {
                    // 访问密码：明文不回写文档，交给服务端 bcrypt（PIPE-6）。
                    var el = elementOf(e.target);
                    if (el?.closest('[data-wb-page-colors]')) { self.showPanel('global'); return; }
                    var setPwd = el ? el.closest('[data-wb-access-set]') : null;
                    if (setPwd) { self.applyAccessPassword(); return; }
                    var btn = el ? el.closest<HTMLButtonElement>('button[data-wb-setting]') : null;
                    if (!btn) return;
                    var path = btn.getAttribute('data-wb-setting') || '';
                    var rawVal = btn.getAttribute('data-wb-value');
                    var btnVal: unknown = btn.getAttribute('data-wb-kind') === 'bool' ? rawVal === 'true' : rawVal;
                    self.snapshot();
                    setByPath(path, btnVal);
                    var seg = btn.parentNode;
                    if (seg) {
                        seg.querySelectorAll('.wb-seg-btn').forEach(function (x) {
                            x.classList.toggle('is-active', x === btn);
                        });
                    }
                    if (path.indexOf('settings.seo.') === 0) self.refreshSeoScore();
                };
                // 服务端就地下发的值（目前只有刚设置的访问密码哈希）：它不是用户输入，
                // 不会触发 change —— 面板整块替换后在这里应用一次。
                // 值没变就不写回，避免每次打开面板都把文档标脏、顺便刷一次画布。
                body.querySelectorAll('[data-wb-setting][data-wb-apply]').forEach(function (el) {
                    var path = el.getAttribute('data-wb-setting') || '';
                    var raw = controlValue(el);
                    var value: unknown = el.getAttribute('data-wb-kind') === 'list'
                        ? String(raw || '').split(/\s+/).filter(Boolean) : raw;
                    var current = probePath(self.doc, path);
                    if (!current.parent || current.value === value) return;
                    self.snapshot();
                    setByPath(path, value);
                });
                // 评分建议跳转（data-wb-jump）：settings.seo.x → 聚焦对应输入；node:type → 选中首个该类型组件。
                var box = document.getElementById('wb-seo-score');
                if (!box) return;
                box.onclick = function (e: Event) {
                    var el = elementOf(e.target);
                    var li = el ? el.closest('[data-wb-jump]') : null;
                    if (!li) return;
                    var target = li.getAttribute('data-wb-jump') || '';
                    if (target.indexOf('settings.seo.') === 0) {
                        var map: Record<string, string> = {
                            title: wbText('wbCfgSeoTitle', 'SEO 标题'), description: wbText('wbCfgSeoDesc', 'SEO 描述'), focusKeyword: wbText('wbFocusKeyword', '焦点关键词'),
                            secondaryKeywords: wbText('wbSecondaryKws', '次级关键词'), canonical: wbText('wbCfgCanonical', 'Canonical 链接'), schemaType: wbText('wbCfgSchemaType', '结构化数据')
                        };
                        var label = map[target.replace('settings.seo.', '')];
                        var wrap = Array.from(body.querySelectorAll<HTMLElement>('.wb-field')).filter(function (w) {
                            var l = w.querySelector('label');
                            return l && l.textContent === label;
                        })[0];
                        if (wrap) {
                            var inp = wrap.querySelector('input, textarea');
                            if (inp instanceof HTMLElement) { inp.focus(); inp.scrollIntoView({ block: 'center', behavior: 'smooth' }); }
                        }
                        return;
                    }
                    if (target.indexOf('node:') === 0) {
                        var found = self.findNodeByType(self.doc.root, target.slice(5));
                        if (found) self.select(found.id);
                    }
                };
            },
            // findNodeByType 深度优先查找首个指定组件类型（评分建议跳转用）。
            findNodeByType(nodes: ComponentNode[], type: string): ComponentNode | null {
                var want = 'core.' + type;
                var found: ComponentNode | null = null;
                var walk = function (list: ComponentNode[] | undefined) {
                    (list || []).forEach(function (n) {
                        if (found) return;
                        if (n.type === want) { found = n; return; }
                        walk(n.children || []);
                    });
                };
                walk(nodes);
                return found;
            },


            // ---- 全局设置面板 （docs/09 §3）----
            // 字段表与渲染在服务端（workbench/global_panel）；客户端只做取色器增强与保存。
            renderGlobalPanel() {
                var bodyNode = document.getElementById('wb-global-body');
                var content = document.getElementById('wb-global-content');
                if (!bodyNode || !content) return;
                // 收窄后另存 const：事件回调闭包里仍是非空元素。
                const body = bodyNode;
                var self = this;
                // 主题设置是多层对象：由 workbench-global 提供对象，写基座发送并交换。
                // 保存表单在服务端片段里，每次交换都会换新节点：两个表单都只能靠
                // 委托到**存活的外壳**上识别（write:success 从发起表单冒泡）。
                if (!saveBound.has(body)) {
                    saveBound.add(body);
                    body.addEventListener('write:success', function (e: Event) {
                        if (!(e instanceof CustomEvent)) return;
                        // 一律用 getAttribute('id')：表单里有 name="id" 的隐藏控件时，
                        // 该控件会遮蔽表单的 `.id` 属性（真实 Chrome 实测为 INPUT 对象）。
                        var owner = elementOf(e.target);
                        var formID = owner ? owner.getAttribute('id') || '' : '';
                        var detail = recordOf(e.detail);
                        var requestBody = detail ? detail['requestBody'] : undefined;
                        if (formID === 'wb-global-load') self.bindGlobal(body);
                        else if (formID === 'wb-global-save') self.commitGlobalSave(owner, requestBody);
                    });
                }
                if (!content.firstChild) showPanelMessage(content, wbText('wbCommonLoading', '加载中…'));
                submitPanel('wb-global-load');
            },
            bindGlobal(body: HTMLElement) {
                var self = this;
                const page = body.querySelector<HTMLElement>('[data-page-theme]');
                if (page) {
                    bindPagePalette(page, self);
                    return;
                }
                var t = meta.themeSettings || {};
                // 颜色槽：hidden input（提交名）+ 内联取色器（复用旧控件）。
                // hidden 只在首次增强时补一次：morph 会复用这些节点，重复补会让同名
                // 字段提交两遍（Gin 首值绑定下等同于值漂移）。
                body.querySelectorAll('[data-wb-theme-color]').forEach(function (slot) {
                    var name = slot.getAttribute('data-wb-theme-color') || '';
                    var path = slot.getAttribute('data-wb-theme-path') || name;
                    var existing = slot.querySelector('input[type=hidden][name="' + name + '"]');
                    if (!(existing instanceof HTMLInputElement)) {
                        // 新建分支用 const：取色器闭包直接引用这个非空控件。
                        const hidden = document.createElement('input');
                        hidden.type = 'hidden';
                        hidden.name = name;
                        hidden.value = String(readByPath(t, path) || '');
                        slot.appendChild(hidden);
                        slot.appendChild(wbColorPicker({
                            value: hidden.value,
                            onInput: function (v) { hidden.value = v; self.refreshThemeContrast(body); }
                        }));
                    }
                });
                this.bindThemePresets(body);
                this.refreshThemeContrast(body);
                this.bindThemeSession(body);
            },
            // 主题预设：按钮与多语言标签已由 Jet 渲染在 workbench/global_panel.html；
            // 这里读取 #wb-theme-presets 数值映射，点击后回填表单并实时刷新画布预览。
            bindThemePresets(body: HTMLElement) {
                var script = body.querySelector('#wb-theme-presets');
                var form = body.querySelector('form#wb-global-save');
                if (!(script instanceof HTMLScriptElement) || !(form instanceof HTMLFormElement)) return;
                var defs: Array<{ key: string; values: Record<string, string> }> = [];
                try {
                    var parsed = JSON.parse(script.textContent || '[]');
                    if (Array.isArray(parsed)) defs = parsed;
                } catch (e) { return; }
                var byKey: Record<string, Record<string, string>> = {};
                defs.forEach(function (d) { if (d && d.key) byKey[d.key] = d.values || {}; });
                var self = this;
                form.querySelectorAll<HTMLButtonElement>('[data-wb-theme-preset]').forEach(function (btn) {
                    if (btn.dataset.wbPresetBound === '1') return;
                    btn.dataset.wbPresetBound = '1';
                    btn.addEventListener('click', function () {
                        var key = btn.getAttribute('data-wb-theme-preset') || '';
                        var values = byKey[key];
                        if (!values) return;
                        var t = clone(recordOf(meta.themeSettings) || {});
                        self.snapshot();
                        Object.keys(values).forEach(function (path) {
                            applyThemePresetValue(form as HTMLFormElement, path, values[path]);
                            self.setThemePath(t, path, values[path]);
                        });
                        meta.themeSettings = t;
                        self.doc.settings = self.doc.settings || {};
                        self.doc.settings.theme = clone(t);
                        self.saveState = 'dirty';
                        self.refreshCanvas();
                        self.refreshThemeContrast(body);
                        self.recordThemeSession(body);
                        self.setNotice(wbFormat(wbText('wbPresetNotice', '已套用预设「{name}」，点击保存生效'), { name: btn.textContent || key }));
                    });
                });
            },
            bindThemeSession(body: HTMLElement): void {
                const form = body.querySelector('form#wb-global-save');
                if (!(form instanceof HTMLFormElement)) return;
                let session = themeSessions.get(form);
                if (!session) {
                    const initial = readThemeFormSnapshot(form);
                    session = { baseline: clone(initial) as Record<string, string>, current: clone(initial) as Record<string, string>, history: [] };
                    themeSessions.set(form, session);
                    const self = this;
                    form.addEventListener('input', function () { self.recordThemeSession(body); });
                    form.addEventListener('change', function () { self.recordThemeSession(body); });
                    const undoBtn = form.querySelector<HTMLButtonElement>('[data-wb-theme-undo]');
                    const revertBtn = form.querySelector<HTMLButtonElement>('[data-wb-theme-revert]');
                    if (undoBtn) {
                        undoBtn.addEventListener('click', function () {
                            const s = themeSessions.get(form as HTMLFormElement);
                            if (!s || s.history.length === 0) return;
                            const prev = s.history.pop() as Record<string, string>;
                            s.current = clone(prev) as Record<string, string>;
                            self.applyThemeSession(body, form as HTMLFormElement, prev);
                            self.syncThemeSession(body);
                        });
                    }
                    if (revertBtn) {
                        revertBtn.addEventListener('click', function () {
                            const s = themeSessions.get(form as HTMLFormElement);
                            if (!s) return;
                            s.history = [];
                            s.current = clone(s.baseline) as Record<string, string>;
                            self.applyThemeSession(body, form as HTMLFormElement, s.baseline);
                            self.syncThemeSession(body);
                        });
                    }
                }
                this.syncThemeSession(body);
            },
            recordThemeSession(body: HTMLElement): void {
                const form = body.querySelector('form#wb-global-save');
                if (!(form instanceof HTMLFormElement)) return;
                const session = themeSessions.get(form);
                if (!session) return;
                const now = readThemeFormSnapshot(form);
                if (sameThemeSnapshot(now, session.current)) return;
                session.history.push(clone(session.current) as Record<string, string>);
                if (session.history.length > 50) session.history.shift();
                session.current = now;
                this.syncThemeSession(body);
            },
            syncThemeSession(body: HTMLElement, reset?: boolean): void {
                const form = body.querySelector('form#wb-global-save');
                if (!(form instanceof HTMLFormElement)) return;
                let session = themeSessions.get(form);
                if (!session) return;
                if (reset) {
                    const initial = readThemeFormSnapshot(form);
                    session.baseline = clone(initial) as Record<string, string>;
                    session.current = clone(initial) as Record<string, string>;
                    session.history = [];
                }
                const undoBtn = form.querySelector<HTMLButtonElement>('[data-wb-theme-undo]');
                const revertBtn = form.querySelector<HTMLButtonElement>('[data-wb-theme-revert]');
                const compare = form.querySelector<HTMLElement>('[data-wb-theme-compare]');
                if (undoBtn) undoBtn.disabled = session.history.length === 0;
                const diff = themeSnapshotDiff(session.baseline, session.current);
                if (revertBtn) revertBtn.disabled = diff === 0;
                if (compare) {
                    compare.textContent = wbFormat(wbText('wbThemeDiff', '已修改 {count} 项'), { count: diff });
                }
            },
            applyThemeSession(body: HTMLElement, form: HTMLFormElement, snapshot: Record<string, string>): void {
                const t = clone(recordOf(meta.themeSettings) || {});
                Object.keys(snapshot).forEach((path) => {
                    applyThemePresetValue(form, path, snapshot[path]);
                    this.setThemePath(t, path, snapshot[path]);
                });
                meta.themeSettings = t;
                this.doc.settings = this.doc.settings || {};
                this.doc.settings.theme = clone(t);
                this.refreshCanvas();
                this.refreshThemeContrast(body);
            },
            refreshThemeContrast(body: HTMLElement): void {
                const form = body.querySelector('form#wb-global-save');
                if (!(form instanceof HTMLFormElement)) return;
                if (form.getAttribute('data-wb-contrast-bound') !== '1') {
                    form.setAttribute('data-wb-contrast-bound', '1');
                    var self = this;
                    form.addEventListener('input', function () { self.refreshThemeContrast(body); });
                    form.addEventListener('change', function () { self.refreshThemeContrast(body); });
                }
                var valueOf = function (name: string): string {
                    var el = form.querySelector('[name="' + name + '"]');
                    if (el instanceof HTMLInputElement || el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement) return el.value || '';
                    return '';
                };
                var checks: Array<[string, string, string, number]> = [
                    ['text/background', valueOf('colors.text'), valueOf('colors.background'), 4.5],
                    ['heading/background', valueOf('colors.heading'), valueOf('colors.background'), 3],
                    ['button', valueOf('button.color'), valueOf('button.background'), 4.5],
                    ['link/background', valueOf('typography.link.color'), valueOf('colors.background'), 4.5],
                ];
                const host = body.querySelector('[data-wb-theme-warnings]');
                if (!(host instanceof HTMLElement)) return;
                host.textContent = '';
                checks.forEach(function (check) {
                    if (!check[1].trim() || !check[2].trim()) return;
                    var ratio = themeContrastRatio(check[1], check[2]);
                    if (!(ratio > 0) || ratio >= check[3]) return;
                    var row = document.createElement('p');
                    row.className = 'badge badge-warning';
                    row.textContent = wbText('themeAAWarn', '可读性告警：对比度低于 WCAG AA') +
                        ' · ' + check[0] + ' ' + ratio.toFixed(2) + ':1 < ' + check[3].toFixed(1) + ':1';
                    host.appendChild(row);
                });
            },
            // 保存成功：把刚提交的字段合回本地主题状态并刷新画布。
            // 服务端的成功回执只说明「这一跳成功」，本地状态仍要按本次提交值更新。
            commitGlobalSave(form: Element | null, requestBody: unknown) {
                if (!(form instanceof HTMLFormElement) || typeof requestBody !== 'string') return;
                var submitted = new URLSearchParams(requestBody);
                var current = new FormData(form);
                var t = clone(recordOf(meta.themeSettings) || {});
                var self = this;
                var pending = false;
                form.querySelectorAll('[data-wb-theme-path]').forEach(function (el) {
                    var name = el.getAttribute('data-wb-theme-color') || el.getAttribute('name');
                    var path = el.getAttribute('data-wb-theme-path');
                    if (!name || !path || !submitted.has(name)) return;
                    // 只合回发出的值；等待期间的新输入留在原控件里，不冒认为已保存。
                    self.setThemePath(t, path, submitted.get(name));
                    var colorText = el.querySelector('.wb-color-text');
                    var colorValue = colorText instanceof HTMLInputElement ? colorText.value : undefined;
                    if ((colorText ? colorValue : current.get(name)) !== submitted.get(name)) pending = true;
                });
                if (submitted.has('customFontsFields')) {
                    const columns = ['customFontFamily', 'customFontURL', 'customFontWeight', 'customFontStyle'].map((name) => {
                        const values = submitted.getAll(name);
                        const latest = current.getAll(name);
                        if (values.length !== latest.length || values.some((v, i) => latest[i] !== v)) pending = true;
                        return values;
                    });
                    const fonts = columns[0].map((family, i) => ({
                        family: family.trim(), url: (columns[1][i] || '').trim(),
                        weight: (columns[2][i] || '').trim(), style: (columns[3][i] || '').trim()
                    })).filter((font) => font.family || font.url);
                    self.setThemePath(t, 'typography.customFonts', fonts);
                }
                meta.themeSettings = t;
                this.doc.settings = this.doc.settings || {};
                this.doc.settings.theme = clone(t);
                this.setNotice(pending ? wbText('wbThemeDirty', '本次提交已保存；面板仍有未保存修改') :
                    wbText('wbThemeSaved', '主题已保存，站点外观需单独应用'));
                this.refreshCanvas();
                const body = form.closest<HTMLElement>('#wb-global-body') || form.parentElement;
                if (body) this.syncThemeSession(body, true);
            },
            setThemePath(obj: object, path: string, value: unknown) {
                // 原生表单提交字符串，主题 JSON 中的骨架屏开关是布尔值。
                if (path === 'images.skeleton' && typeof value === 'string') {
                    value = value === 'true' ? true : value === 'false' ? false : undefined;
                }
                writeByPath(obj, path, value);
            },


            // ---- 检查面板（只读诊断清单）----
            // 清单由服务端诊断片段渲染（workbench/diagnostics_list），请求走共享写基座
            // （workbench-diagnostics 提供器提交当前文档）；客户端只做触发与点击跳转。
            renderDiagnosticsPanel() {
                var bodyNode = document.getElementById('wb-diagnostics-body');
                if (!bodyNode) return;
                // 收窄后另存 const：事件回调闭包里仍是非空元素。
                const body = bodyNode;
                var self = this;
                // 事件委托挂在存活的外壳上：片段每次整块替换，逐项绑定会累积监听器。
                if (!diagBound.has(body)) {
                    diagBound.add(body);
                    body.addEventListener('click', function (e: Event) {
                        var el = elementOf(e.target);
                        var item = el ? el.closest('[data-wb-node]') : null;
                        if (!item) return;
                        // 复用既有节点选中机制；节点在诊断后被删除时 select 会静默失败。
                        // 属性存在即节点事实；缺失时按空串交给 select（与原实现一致）。
                        self.select(item.getAttribute('data-wb-node') || '');
                    });
                }
                var run = document.getElementById('wb-diagnostics-run');
                if (run && !diagBound.has(run)) {
                    diagBound.add(run);
                    run.addEventListener('click', function () { submitPanel('wb-diagnostics-form'); });
                }
                if (!body.firstChild) showPanelMessage(body, wbText('wbCommonLoading', '加载中…'));
                submitPanel('wb-diagnostics-form');
            },

} satisfies Pick<AppPanelEditor,
    | 'renderSettingsPanel' | 'applyAccessPassword' | 'refreshSeoScore' | 'bindSettings'
    | 'findNodeByType'
    | 'renderGlobalPanel' | 'bindGlobal' | 'bindThemePresets' | 'commitGlobalSave' | 'setThemePath' | 'refreshThemeContrast' | 'bindThemeSession' | 'recordThemeSession' | 'syncThemeSession' | 'applyThemeSession'
    | 'renderDiagnosticsPanel'
> & ThisType<AppPanelEditor>;

/** 把预设的一个路径值写进面板内对应字段（select / input / 取色槽）。 */
function applyThemePresetValue(form: HTMLFormElement, path: string, value: string): void {
    form.querySelectorAll('[data-wb-theme-path]').forEach(function (el) {
        if (el.getAttribute('data-wb-theme-path') !== path) return;
        if (el instanceof HTMLSelectElement || el instanceof HTMLInputElement) {
            el.value = value;
            return;
        }
        if (el instanceof HTMLElement && el.hasAttribute('data-wb-theme-color')) {
            var name = el.getAttribute('data-wb-theme-color') || '';
            var hidden = el.querySelector('input[type=hidden][name="' + name + '"]');
            if (hidden instanceof HTMLInputElement) hidden.value = value;
            var text = el.querySelector('.wb-color-text');
            if (text instanceof HTMLInputElement) {
                text.value = value;
                text.dispatchEvent(new Event('input', { bubbles: true }));
            }
        }
    });
}

// 画布只改页面草稿。站点副本始终作为色块预览，不能写回为页面显式值。
function bindPagePalette(panel: HTMLElement, editor: EditorInstance): void {
    const fields = Array.from(panel.querySelectorAll<HTMLElement>('[data-page-color]'));
    const defs: unknown = JSON.parse(panel.querySelector('#wb-page-presets')?.textContent || '[]');
    const presets = new Map<string, Record<string, unknown>>();
    if (Array.isArray(defs)) {
        for (const def of defs) {
            const values = recordOf(def?.values);
            if (typeof def?.key === 'string' && values) presets.set(def.key, values);
        }
    }
    function pathFor(field: HTMLElement): string {
        return 'settings.themeOverride.' + (field.dataset.pageMotion || field.dataset.pageColor);
    }
    function apply(changes: Map<HTMLElement, string>, refreshControls: boolean): void {
        let changed = false;
        for (const [field, value] of changes) {
            const path = pathFor(field);
            if ((readByPath(editor.doc, path) || '') === value) continue;
            if (!changed) editor.snapshot();
            changed = true;
            writeByPath(editor.doc, path, value);
        }
        if (changed) {
            editor.saveState = 'dirty';
            editor.refreshCanvas();
        }
        if (refreshControls) fields.forEach(render);
    }
    function render(field: HTMLElement): void {
        const holder = field.querySelector<HTMLElement>('[data-page-picker]');
        const reset = field.querySelector<HTMLButtonElement>('[data-page-reset]');
        if (!holder || !reset) return;
        const value = String(readByPath(editor.doc, pathFor(field)) || '');
        const inherited = field.dataset.inherit || '';
        reset.disabled = !value;
        const picker = wbColorPicker({
            value, preview: inherited, placeholder: inherited,
            onInput(raw, final) {
                if (!final) return;
                const next = raw.trim();
                reset.disabled = !next;
                apply(new Map([[field, next]]), false);
            }
        });
        const input = picker.querySelector('input');
        if (input) input.id = field.querySelector('label')?.htmlFor || '';
        holder.replaceChildren(picker);
        reset.onclick = () => {
            apply(new Map([[field, '']]), true);
            holder.querySelector('input')?.focus();
        };
    }
    fields.forEach(render);
    panel.querySelectorAll<HTMLSelectElement>('[data-page-motion]').forEach(select => {
        select.value = String(readByPath(editor.doc, pathFor(select)) || '');
        select.onchange = () => apply(new Map([[select, select.value]]), false);
    });
    panel.querySelectorAll<HTMLButtonElement>('[data-page-preset]').forEach(button => {
        button.onclick = () => {
            const key = button.dataset.pagePreset || '';
            const preset = presets.get(key);
            if (!preset) return;
            const changes = new Map<HTMLElement, string>();
            for (const field of fields) {
                const value = key === 'reset' ? '' : preset[field.dataset.pageColor || ''];
                changes.set(field, typeof value === 'string' ? value : '');
            }
            apply(changes, true);
        };
    });
    const structure = panel.querySelector<HTMLButtonElement>('[data-page-structure]');
    if (structure) structure.onclick = () => {
        (window as Window & { __wbPendingSlotFocus?: string }).__wbPendingSlotFocus = 'header';
        editor.showPanel('settings');
    };
}
