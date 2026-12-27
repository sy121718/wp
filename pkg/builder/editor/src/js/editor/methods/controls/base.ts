import { geometryField, commitGeometryEdit } from '../../geometry-inspector.js';
// editor/methods/controls/base.js — 检查器基础字段原语（从 methods/inspector.js 的 syncInspector 闭包提取）。
// 约定：所有函数首参为 ctx = { panel, node, self }；ctx.panel 可被临时改写（slot 填充 / 分组挂载）。

import { wbColorPicker, optionLabel } from '../../core.js';
import { wbText } from '../../i18n.js';
import type { ComponentNode, ControlOption } from '../../contracts.ts';
import type { EditorInstance } from '../../instance.ts';
import { createMediaField } from './media-field.js';

/** 控件构建上下文：面板根、当前节点与编辑器实例。 */
export interface ControlContext {
    /** 字段挂载根；slot 填充时会被临时改写（只用到 Element 的成员）。 */
    panel: Element;
    /** 当前正在编辑的节点。 */
    node: ComponentNode;
    /** 编辑器实例：提交、刷新与画布补丁都经它。 */
    self: EditorInstance;
}

/** 提交完成后的附加动作（例如联动后重新同步检查器）。 */
export type AfterCommit = (ctx: ControlContext, value: unknown) => void;

/** 字段的额外选项：数值范围 / 滑块 / 按数字提交，以及输入提示。 */
export interface FieldExtra {
    min?: number;
    max?: number;
    step?: number;
    maxLen?: number;
    range?: boolean;
    number?: boolean;
    /** 输入框占位符（ct tag 的 placeholder=）。 */
    placeholder?: string;
    /** 字段下方的一行说明（ct tag 的 help=）。格式自解释的取值必须有这行。 */
    hint?: string;
}

/** 分段 / 下拉选项：[值, 文本, 默认选中?]。 */
export type SegmentChoice = [value: string | number, text: string, active?: boolean];

/** 分段选项的实际入参：对象（{value,label}）或纯字符串。 */
export type SegmentedOption = ControlOption | string;

export function get(ctx: ControlContext, path: string): unknown {
    return path.split('.').reduce<unknown>(function (value, key) {
        if (value == null) { return undefined; }
        return (value as Record<string, unknown>)[key];
    }, (ctx.self?.findNode?.(ctx.node.id)||ctx.node) as unknown as Record<string, unknown>);
}

/**
 * unbindBoundProp 在显式手改单个属性时只剥离该属性的动态绑定，
 * 保留同一节点或同一页面上其它未修改的动态绑定继续跟随数据源。
 */
export function unbindBoundProp(node: ComponentNode | null | undefined, path: string): boolean {
    if (!node || !node.bindings) return false;
    var norm = String(path || '').replace(/^props\./, '').trim();
    if (!norm || norm === 'props') return false;
    var root = norm.split('.')[0];
    var removed = false;
    [norm, root].forEach(function (k) {
        if (k && Object.prototype.hasOwnProperty.call(node.bindings, k)) {
            delete node.bindings![k];
            removed = true;
        }
    });
    if (removed && Object.keys(node.bindings).length === 0) {
        delete node.bindings;
    }
    return removed;
}

export function set(ctx: ControlContext, path: string, value: unknown): void {
    var parts = path.split('.');
    var target = ctx.node as unknown as Record<string, unknown>;
    for (var i = 0; i < parts.length - 1; i++) {
        if (!target[parts[i]]) { target[parts[i]] = {}; }
        target = target[parts[i]] as Record<string, unknown>;
    }
    target[parts[parts.length - 1]] = value;
}

/**
 * 检查器字段的即时契约校验（P2-1）：非法组合阻止写入并在字段旁就地提示。
 * 规则与服务端组件 Validate 同源；这里只挡「用户此刻正在填的字段」，
 * 其余跨字段状态仍以服务端为准。返回空串表示合法。
 */
/**
 * 检查器字段前置校验结果：error 非空表示非法组合要阻止写入；
 * normalized 非空表示值合法但要归一后再写（如 anchor 的 #id 去掉 #）。
 */
export interface FieldContract {
    error: string;
    normalized?: unknown;
}

export function fieldContract(node: ComponentNode, path: string, value: unknown): FieldContract {
    var field = path.replace(/^props\./, '');
    // 媒体地址中的逗号是采集包常见形态（如 Cloudinary 的 f_auto,dpr_1.0），
    // 前端放行原样；这里只挡脚本协议与空白/引号注入，不挡逗号。
    // 三端响应式媒体对象（如 core.image 的 props.src = { desktop, tablet, mobile }）
    // 必须逐端取字符串校验，绝不能对整个对象 String(value) 产生 "[object Object]" 误报含空格。
    if (/(^|\.)(src|bgImage|bgVideoPoster|url|link)(\.|$)/.test(field)) {
        var checkMediaUrl = function (u: string): string {
            var trimmed = u.trim();
            if (!trimmed) return '';
            if (/[\s"'<>`;]/.test(trimmed)) return wbText('wbCtl001', '地址不能含空格或引号，请检查粘贴内容');
            if (/^(javascript|data|vbscript):/i.test(trimmed)) return wbText('wbCtl002', '不支持该协议，请使用 http(s) 地址或站内路径');
            return '';
        };
        if (value !== null && typeof value === 'object' && !Array.isArray(value)) {
            var map = value as Record<string, unknown>;
            var keys = Object.keys(map);
            for (var i = 0; i < keys.length; i++) {
                var entry = map[keys[i]];
                if (typeof entry === 'string') {
                    var entryErr = checkMediaUrl(entry);
                    if (entryErr) return { error: entryErr };
                } else if (entry != null) {
                    return { error: wbText('wbCtl003', '媒体地址格式无效') };
                }
            }
            return { error: '' };
        }
        var mediaRaw = typeof value === 'string' ? value : (value == null ? '' : String(value));
        return { error: checkMediaUrl(mediaRaw) };
    }
    var raw = value == null ? '' : String(value).trim();
    if (!raw) return { error: '' };
    if (node.type === 'core.button' && field === 'value') {
        var action = String(((node.props as Record<string, unknown> | undefined) || {})['action'] || '');
        if (action === 'internal' && /^https?:\/\//i.test(raw)) {
            return { error: wbText('wbCtl004', '站内链接需以 / 开头；外链请先把「点击动作」切成「外链」') };
        }
        if ((action === 'anchor' || action === 'modal') && raw.charAt(0) === '#') {
            // 服务端只接受裸 ID；这里把 #demo 归一成 demo，写入即合法，
            // 不再让作者因为一个 # 在存草稿时吃到 422。
            var id = raw.replace(/^#+/, '');
            if (/^[A-Za-z][A-Za-z0-9_-]{0,63}$/.test(id)) return { error: '', normalized: id };
            return { error: wbText('wbCtl005', '锚点/弹窗只填元素 ID（字母开头，不含 #）') };
        }
    }
    return { error: '' };
}

/** 兼容只读判定：给只需要「是否非法」的调用方使用。 */
export function fieldContractError(node: ComponentNode, path: string, value: unknown): string {
    return fieldContract(node, path, value).error;
}

/** 字段元素：两条提交路径分别传 props.xxx 与 xxx，DOM 上只有后者。 */
function fieldElement(ctx: ControlContext, path: string): HTMLElement | null {
    var key = path.replace(/"/g, '').replace(/^props\./, '');
    return ctx.panel.querySelector<HTMLElement>('[data-wb-path="' + key + '"]');
}

/** 在字段所在行就地显示校验错误；错误区只在字段旁插入，不整页替换面板。 */
export function showFieldError(ctx: ControlContext, path: string, text: string): void {
    var key = path.replace(/"/g, '');
    var el = fieldElement(ctx, path);
    var wrap = el && el.closest ? el.closest('.wb-field') : null;
    if (!wrap) { wrap = ctx.panel.querySelector<HTMLElement>('[data-wb-field-error="' + key + '"]'); }
    if (!wrap) { wrap = ctx.panel as HTMLElement; }
    var old = wrap.querySelector<HTMLElement>('.wb-field-error[data-wb-field-error="' + key + '"]');
    if (!old) {
        old = document.createElement('p');
        // 独立类名：refreshFieldHints 会清掉所有 .wb-field-hint，
        // 复用它会让校验提示在每次提交后被误删；样式用内联值，不新增样式表。
        old.className = 'wb-field-error';
        old.setAttribute('role', 'alert');
        old.setAttribute('data-wb-field-error', key);
        old.style.cssText = 'margin:6px 0 0;font-size:12px;line-height:1.5;color:var(--sky-c-danger,#c0392b)';
        wrap.appendChild(old);
    }
    old.textContent = text;
}

/** 清掉字段旁的旧校验错误（合法提交与面板重渲染时调用）。 */
export function clearFieldError(ctx: ControlContext, path: string): void {
    var key = path.replace(/"/g, '');
    var found = ctx.panel.querySelectorAll?.('.wb-field-error[data-wb-field-error="' + key + '"]');
    found?.forEach(function (el) { el.remove(); });
}

export function commit(ctx: ControlContext, path: string, value: unknown, after?: AfterCommit | null): void {
    if (ctx.panel.isConnected === false || ctx.self.selectedId !== ctx.node.id) return;
    const current = ctx.self.findNode(ctx.node.id);
    if (!current || current.type !== ctx.node.type) return;
    // 撤销、重做可能替换文档实例，仍挂载的字段只改当前版本。
    if (current !== ctx.node) ctx = { ...ctx, node: current };
    // 锁定节点只读：字段在面板里已禁用，闭包控件（取色器/滑块等）也要能挡住程序化写入。
    // 例外是名字与隐藏/锁定标记本身 —— 解锁入口必须始终可写。
    if (ctx.node.locked && path !== 'name' && path !== 'locked' && path !== 'hidden') { return; }
    var contract = fieldContract(ctx.node, path, value);
    if (contract.error) { showFieldError(ctx, path, contract.error); return; }
    clearFieldError(ctx, path);
    if (contract.normalized !== undefined) value = contract.normalized;
    if(geometryField(path)){void commitGeometryEdit(ctx.self,ctx.node,{[path]:value},(node,proxy)=>{if(after)after({...ctx,node,self:proxy},value);proxy.applyLinkedFields?.(path);});return;}
    // 值没变就不写历史：失焦补发的 change 会重复提交同一个值，
    // 一次编辑被记成两条历史会让撤销看起来「要按两次」。
    var prev = get(ctx, path);
    if (JSON.stringify(prev) === JSON.stringify(value)) { return; }
    ctx.self.snapshot();
    set(ctx, path, value);
    var liveNode = ctx.self.findNode ? ctx.self.findNode(ctx.node.id) : ctx.node;
    var unbound = unbindBoundProp(liveNode || ctx.node, path);
    if (after) { after(ctx, value); }
    // 字段联动：源字段写入后，把 WB_FIELD_LINKS 声明过的目标字段归一为新值
    // （如 button 的 action → value），与 inspector.js 的提交路径共用同一实现。
    var linked = ctx.self.applyLinkedFields ? ctx.self.applyLinkedFields(path) : false;
    ctx.self.renderTree(); ctx.self.renderUI();
    // 属性改动只 patch 当前节点（局部刷新，不重载 iframe）；
    // 无节点上下文（页面设置等）回退整页刷新。
    var nid = ctx.node && ctx.node.id ? ctx.node.id : '';
    if (path === 'props.pickedIds' && ctx.node.type === 'core.productList' && !!prev !== !!value) {
        // 指定商品会切换访客筛选脚本和预览状态，需同步整页依赖。
        ctx.self._canvasNeedsFull = true;
        ctx.self.refreshCanvas();
    } else if (nid) { ctx.self.patchCanvas(nid); } else { ctx.self.refreshCanvas(); }
    // 联动改写了其它字段或剥离了动态绑定：重渲染面板，让输入框与绑定徽标与模型一致。
    if ((linked || unbound) && ctx.self.syncInspector) { ctx.self.syncInspector(); }
    else if (ctx.self.refreshFieldHints) { ctx.self.refreshFieldHints(); }
}

/**
 * iconInto 把图标库的图标画进元素：图标库按需加载，加载间隙先用回退文字占位。
 * 图标名必须是图标库白名单里的名字；SVG 内容由图标库常量提供。
 */
export function iconInto(el: HTMLElement, name: string, fallback: string): void {
    function draw(): void {
        if (window.WPIcons && window.WPIcons.names.indexOf(name) >= 0) {
            el.innerHTML = window.WPIcons.svg(name);
            return;
        }
        el.textContent = fallback;
    }
    if (window.WPIcons) { draw(); return; }
    var ensure = window.WBUI && window.WBUI.ensureIcons;
    if (ensure) { ensure().then(draw, draw); return; }
    draw();
}

export function heading(ctx: ControlContext, text: string): void {
    var h = document.createElement('h3'); h.className = 'wb-inspector-section'; h.textContent = text; ctx.panel.appendChild(h);
}

/** 分段单选一行最多几项（含「（默认）」，与服务端 segmentChipsMax 一致）。 */
var SEGMENT_CHIPS_MAX = 5;
/** 分段单选一行按钮的总宽度预算（与服务端 segmentWidthMax 一致）。 */
var SEGMENT_WIDTH_MAX = 40;

/**
 * segmentChipWidth 估算按钮显示宽度：全角字符算 2、半角算 1，再加固定开销 3。
 * 与后端 segmentChipWidth 同一算式 —— 两处规则一致才不会出现「同一种字段两种形态」。
 */
function segmentChipWidth(text: string): number {
    var width = 3;
    Array.from(text).forEach(function (ch) { width += ch.charCodeAt(0) > 0x7F ? 2 : 1; });
    return width;
}

/**
 * segmentFriendly 判断一组选项能否平铺成分段单选：项数与总宽度都在一行预算内，
 * 且标签互不相同（同名选项平铺后看不出来区别）。
 */
export function segmentFriendly(choices: SegmentChoice[]): boolean {
    if (choices.length < 2) return false;
    var hasEmpty = choices.some(function (ch) { return ch[0] === ''; });
    if (choices.length + (hasEmpty ? 0 : 1) > SEGMENT_CHIPS_MAX) return false;
    var seen: Record<string, boolean> = {};
    var width = hasEmpty ? 0 : segmentChipWidth(wbText('wbCtl006', '（默认）'));
    for (var i = 0; i < choices.length; i++) {
        var text = String(choices[i][1] || '').trim();
        if (!text || seen[text]) return false;
        seen[text] = true;
        width += segmentChipWidth(text);
    }
    return width <= SEGMENT_WIDTH_MAX;
}

// 数值输入和滑块共用延迟写入，面板销毁或立即提交时取消旧值。
export function deferredFieldWrite(el: HTMLElement) {
    let timer: ReturnType<typeof setTimeout> | undefined;
    function cancel() {
        if (timer !== undefined) clearTimeout(timer);
        timer = undefined;
    }
    let disposed = false;
    window.WBUI?.mount?.(el, 'InspectorWrite', signal => signal.addEventListener('abort', () => {
        disposed = true;
        cancel();
    }, { once: true }));
    return {
        cancel,
        schedule(write: () => void, delay: number) {
            if (disposed) return;
            cancel();
            timer = setTimeout(() => {
                timer = undefined;
                if (el.isConnected !== false) write();
            }, delay);
        }
    };
}

export function field(
    ctx: ControlContext, label: string, path: string, kind: string,
    choices?: SegmentChoice[] | null, after?: AfterCommit | null, extra?: FieldExtra | null,
): void {
    if (kind === 'input' && /\.(src|bgImage)$/.test(path)) {
        createMediaField(ctx, label, path, get(ctx, path), function (url) { commit(ctx, path, url, after); });
        return;
    }
    // 短枚举下拉直接平铺：能看到全部选项就不用先点开。
    // 显式 kind='segment' 的调用方给的是完整取值域（布局引擎只有 Flex/Grid，清空它没有意义），
    // 不补「默认」；自动平铺的下拉没有空值项时才补，否则选定一个值就回不到默认态。
    const declared = choices?.find(choice => choice[2])?.[0];
    const raw = get(ctx, path);
    const picked = String(raw == null || raw === '' ? declared ?? '' : raw);
    var segAuto = false;
    if (kind === 'select' && choices && !/\.(fontFamily|fontWeight|source|sortBy|dataSource|categoryId|templateId)$/.test(path) && segmentFriendly(choices)) {
        kind = 'segment';
        segAuto = true;
    }
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    wrap.dataset.propKey = path.replace(/^props\./, '');
    if (kind === 'segment') {
        // 分段按钮组:choices = [[value, text]],当前值高亮。
        var seg = document.createElement('div'); seg.className = 'wb-seg';
        var current = picked;
        var segBtns: HTMLButtonElement[] = [];
        var chips: SegmentChoice[] = (choices || []).slice();
        // 自动平铺时补「（默认）」：没有空值项就回不到默认态（显式 segment 调用方自带完整取值域）。
        if (segAuto && declared == null && !chips.some(function (ch) { return ch[0] === ''; })) chips.unshift(['', wbText('wbCtl006', '（默认）')]);
        chips.forEach(function (ch) {
            var b = document.createElement('button');
            b.type = 'button'; b.className = 'wb-seg-btn'; b.textContent = ch[1]; b.title = ch[1];
            if (String(ch[0]) === current) b.classList.add('is-active');
            b.addEventListener('click', function () {
                commit(ctx, path, ch[0], after);
                segBtns.forEach(function (x) { x.classList.toggle('is-active', x === b); });
            });
            segBtns.push(b); seg.appendChild(b);
        });
        var cap = document.createElement('label'); cap.textContent = label;
        wrap.appendChild(cap); wrap.appendChild(seg); ctx.panel.appendChild(wrap);
        return;
    }
    var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    if (kind === 'select') {
        // 自定义下拉：跨平台一致交互（原生 select 在 Linux 为按下即选）；
        // 点选即 commit，程序化赋值不触发（对齐原生 change 语义）。
        // 与分段共用同一项生效值，初始化不回写。
        var pairs = (choices || []).map(function (ch): [string | number, string] { return [ch[0], ch[1]]; });
        wrap.appendChild(window.WBUI.select.create(pairs, picked, {
            key: path, label: label,
            onChange: function (v) { commit(ctx, path, extra && extra.number ? (v === '' ? 0 : Number(v)) : v, after); }
        }).root);
        ctx.panel.appendChild(wrap);
        return;
    }
    // 颜色类字段：内联取色器（可调透明度 → transparent，文本框支持 var(--token)）。
    var colorKeyMatch = path.match(/\.(color|bgColor|borderColor|titleColor|border|bg|fill)$/i) || /^props\.(color|bgColor|background|bg|border|fill)$/.test(path);
    if (kind === 'input' && colorKeyMatch) {
        // 拖动取色：150ms 防抖合并提交，避免连续整帧刷新与 undo 栈污染；
        // 松手 / 文本输入结束立即提交。
        const colorWrite = deferredFieldWrite(wrap);
        wrap.appendChild(wbColorPicker({
            value: get(ctx, path) == null ? '' : String(get(ctx, path)),
            onInput: function (v, final) {
                colorWrite.cancel();
                if (!wrap.isConnected) return;
                if (final) { commit(ctx, path, v, after); return; }
                colorWrite.schedule(() => commit(ctx, path, v, after), 150);
            }
        }));
        ctx.panel.appendChild(wrap);
        return;
    }
    var input = document.createElement(kind === 'textarea' ? 'textarea' : 'input') as HTMLInputElement | HTMLTextAreaElement;
    input.className = kind === 'textarea' ? 'form-textarea' : 'form-input form-input--sm';
    if (kind === 'textarea') { (input as HTMLTextAreaElement).rows = 4; }
    var numeric = input as HTMLInputElement;
    if (kind === 'number') { numeric.type = 'number'; }
    if (extra) {
        if (extra.min !== undefined) numeric.min = String(extra.min);
        if (extra.max !== undefined) numeric.max = String(extra.max);
        if (extra.step !== undefined) numeric.step = String(extra.step);
        if (extra.maxLen !== undefined && extra.maxLen > 0) input.maxLength = extra.maxLen;
    }
    if (kind === 'number' && window.WBUI && window.WBUI.scrub) {
        window.WBUI.scrub.attach(numeric, {
            handle: caption,
            min: extra ? extra.min : undefined,
            max: extra ? extra.max : undefined,
            step: extra ? extra.step : undefined
        });
    }
    if (extra && extra.placeholder) input.placeholder = extra.placeholder;
    input.value = get(ctx, path) == null ? '' : String(get(ctx, path));
    // 键入中的空串、半截指数和越界值仅留在控件内，结束编辑时才允许清空或夹到边界。
    var clampValue = function (): string | number {
        var raw = input.value;
        if (kind !== 'number') { return raw; }
        if (raw === '') { return ''; }
        var n = Number(raw);
        if (!isFinite(n)) { return ''; }
        if (extra) {
            if (extra.min !== undefined && n < extra.min) { n = extra.min; }
            if (extra.max !== undefined && n > extra.max) { n = extra.max; }
        }
        return n;
    };
    var commitNumber = function (value: string | number): void {
        var before = get(ctx, path);
        var same = value === '' ? (before == null || before === '') : Number(before) === Number(value);
        if (kind === 'number' && value !== '') { input.value = String(value); }
        if (same) { return; }
        commit(ctx, path, value, after);
    };
    const pending = kind === 'number' ? deferredFieldWrite(input) : null;
    var flushNumber = function (): void {
        pending?.cancel();
        if (kind === 'number' && numeric.validity.badInput) return;
        commitNumber(clampValue());
    };
    if (pending) {
        numeric.addEventListener('input', event => {
            pending.cancel();
            if ((event as InputEvent).isComposing || !numeric.value || numeric.validity.badInput ||
                numeric.validity.rangeOverflow || numeric.validity.rangeUnderflow) return;
            const value = numeric.valueAsNumber;
            if (Number.isFinite(value)) pending.schedule(() => commitNumber(value), 300);
        });
    }
    input.addEventListener('change', flushNumber);
    // 数值字段可选并联滑块（ct:"slider" 声明的字段）：拖动即时回填数字框，
    // 松手立即提交 —— 避免每一帧都进 undo 栈与整树重渲染。
    if (kind === 'number' && extra && extra.range && extra.min !== undefined && extra.max !== undefined) {
        var slider = document.createElement('input');
        slider.type = 'range';
        slider.className = 'wb-range';
        slider.min = String(extra.min);
        slider.max = String(extra.max);
        slider.step = extra.step !== undefined ? String(extra.step) : '1';
        slider.value = input.value === '' ? String(extra.min) : String(Number(input.value));
        // 拖动过程中只回填数字框（不提交）：滑条的值天然在 [min,max] 内，
        // 但每帧提交会把整棵文档编译一遍；松手（change）才落盘一次。
        slider.addEventListener('input', function () { pending?.cancel(); input.value = slider.value; });
        slider.addEventListener('change', function () { pending?.cancel(); input.value = slider.value; commitNumber(Number(slider.value)); });
        input.addEventListener('input', function () {
            if (input.value !== '' && Number(input.value) >= Number(slider.min) && Number(input.value) <= Number(slider.max)) {
                slider.value = input.value;
            }
        });
        var rangeRow = document.createElement('div');
        rangeRow.className = 'wb-range-row';
        rangeRow.appendChild(slider);
        rangeRow.appendChild(input);
        wrap.appendChild(rangeRow);
        if (window.WBUI && window.WBUI.vernier) {
            window.WBUI.vernier.attach(slider);
        }
    } else {
        wrap.appendChild(input);
    }
    if (extra && extra.hint) {
        var hint = document.createElement('div');
        hint.className = 'wb-field-hint is-help';
        hint.textContent = extra.hint;
        wrap.appendChild(hint);
    }

    ctx.panel.appendChild(wrap);
}

export function checkbox(ctx: ControlContext, label: string, path: string, after?: AfterCommit | null): void {
    var wrap = document.createElement('label'); wrap.className = 'wb-check-field';
    var input = document.createElement('input');
    input.type = 'checkbox';
    input.checked = !!get(ctx, path);
    input.dataset.wbPath = path.replace(/^props\./, '');
    input.addEventListener('change', function () { commit(ctx, path, input.checked, after); });
    wrap.appendChild(input); wrap.appendChild(document.createTextNode(label)); ctx.panel.appendChild(wrap);
}

// 分段按钮组(WP 式):短枚举平铺,点选即提交,当前值高亮。
export function segmentedField(
    ctx: ControlContext, label: string, path: string,
    ctl: { options?: SegmentedOption[]; default?: string; numeric?: boolean }, after?: AfterCommit | null,
): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field wb-field-seg';
    var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    var seg = document.createElement('div'); seg.className = 'wb-seg';
    var rawCur = get(ctx, path);
    var current = rawCur == null || (ctl.numeric && rawCur === 0) ? '' : String(rawCur);
    var buttons: HTMLButtonElement[] = [];
    // 选项支持 {value,label} 对象（ct tag 声明中文标签）或纯字符串。
    (ctl.options || []).forEach(function (o) {
        var value = (o && typeof o === 'object') ? o.value : o;
        var text = (o && typeof o === 'object' && o.label) ? o.label : optionLabel(value);
        var b = document.createElement('button');
        b.type = 'button'; b.className = 'wb-seg-btn';
        b.textContent = text;
        b.title = value;
        if (value === current || (!current && ctl.default && value === ctl.default)) b.classList.add('is-active');
        b.addEventListener('click', function () {
            var nextVal: unknown = ctl.numeric ? (value === '' ? 0 : Number(value)) : value;
            commit(ctx, path, nextVal, after);
            buttons.forEach(function (x) { x.classList.toggle('is-active', x === b); });
        });
        buttons.push(b);
        seg.appendChild(b);
    });
    wrap.appendChild(seg); ctx.panel.appendChild(wrap);
}
