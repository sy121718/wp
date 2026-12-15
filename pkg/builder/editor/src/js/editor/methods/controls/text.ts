// editor/methods/controls/text.js — 富文本/排版/图标/类名控件（从 methods/inspector.js 提取）。

import { commit, get, set, unbindBoundProp } from './base.js';
import type { ControlContext } from './base.ts';
import { currentDevice } from './responsive.js';
import { effectiveWithSource } from '../../geometry.js';
import { unitInput } from './spacing.js';
import type { Control } from '../../contracts.ts';
import type { Device } from '../../instance.ts';

// 富文本编辑器（Trix 2.x，本地 vendor 资源 /static/vendor/trix/）：
// 工具条与构建期白名单对齐（加粗/斜体/删除线/列表/引用/代码/链接），
// 提交 HTML 在发布构建时经 sanitizeRichHTML 白名单清洗（h1~h5 原样保留，不做标题层级降级）。
// 正文内容由 Trix 自动同步进关联的 <input type="hidden">（见 Trix README
// 「Integrating with Forms」），因此不写任何表单同步 / 提交钩子 JS。
//
// 插入附件（见下方 bindRichAttachmentPicker）：媒体单一入口 —— 所有媒体的入库与
// 选择只走媒体库（/api/media/upload + openMediaPicker），本文件不持有文件输入、也不发
// 上传请求。Trix 自带的 attachFiles 与拖入/粘贴生成 pending attachment，这里在捕获
// 阶段改道媒体库，选中的地址以 <a href> 落进正文（正文白名单认识 a[href]）。
// 门禁：scripts/check-media-single-source.sh。
var richTextFieldSeq = 0;

/** Trix 的 pending 附件（只需我们用到的五个成员）。 */
interface TrixAttachment {
    file?: File;
    setUploadProgress(percent: number): void;
    setAttributes(attrs: { url: string; href: string }): void;
    remove(): void;
}

/** trix-attachment-add：Trix 把 attachment 平铺到事件上，detail 里也留一份。 */
interface TrixAttachmentEvent extends Event {
    attachment?: TrixAttachment;
    detail?: { attachment?: TrixAttachment };
}

/** 图片列表选择器的选项。 */
interface IconPickerOptions {
    names?: string[];
    allowEmpty?: boolean;
}

// syncRichValue 把 Trix 写入隐藏 input 的 HTML 同步回 AST 节点属性。
// 工作台草稿以 AST JSON 提交（methods/api.js draft/save），不是表单提交，
// 因此必须写回节点属性；值未变化时跳过，避免初始化污染 undo 栈。
function syncRichValue(ctx: ControlContext, path: string, input: HTMLInputElement): void {
    if (ctx.self.findNode && ctx.self.findNode(ctx.node.id) !== ctx.node) return;
    var html = window.SkyRichEditor?.documentHTML ? window.SkyRichEditor.documentHTML(input.value || '') : input.value || '';
    var prev = get(ctx, path) == null ? '' : String(get(ctx, path));
    if (html === prev) return;
    var liveNode = ctx.self.findNode ? ctx.self.findNode(ctx.node.id) : ctx.node;
    var unbound = unbindBoundProp(liveNode || ctx.node, path);
    ctx.self.snapshot();
    set(ctx, path, html);
    ctx.self.renderTree(); ctx.self.renderUI();
    var nid = ctx.node && ctx.node.id ? ctx.node.id : '';
    if (nid) { ctx.self.patchCanvas(nid); } else { ctx.self.refreshCanvas(); }
    if (unbound && ctx.self.syncInspector) { ctx.self.syncInspector(); }
}

// 富文本插入附件：媒体单一入口（用户下达的架构决定）。
//
// 所有媒体的入库与选择只走媒体库（internal/module/media 的 /api/media/upload 与前端
// openMediaPicker）；组件面板、检查器、富文本工具栏都不得持有文件输入，也不得各写一套
// 上传接线 —— 统一鉴权/校验/审计。门禁：scripts/check-media-single-source.sh。
//
// Trix 有两条把文件变成 pending attachment 的入口（工具条 attachFiles 按钮、拖入或粘贴
// 文件），它们原本要求我们自己发 XHR 并把 url/href 回填给 attachment；现在两条都改道：
//   - 工具条按钮在捕获阶段拦下，直接开媒体库；
//   - trix-attachment-add 一到就摘掉 pending 附件（留着会被写进正文变成空 figure），
//     然后开媒体库。
// 选中的地址以 <a href="地址">文件名</a> 落进正文：正文白名单认识 a[href]，附件（PDF 等）
// 用图片形态存不下。形态与后台富文本一致，见 internal/templates/src/js/rich-editor/attachment.ts。
interface TrixEditorHost extends HTMLElement {
    editor?: { insertHTML(html: string): void };
}

// 逐字符转义（& 必须最先替换）：只处理会破坏引号包裹或标签的三类字符。
function escapeAttr(value: string): string {
    return String(value == null ? '' : value).replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;');
}

function escapeText(value: string): string {
    return String(value == null ? '' : value).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

/** 媒体库是否可用（宿主注入）。没有它就插不了附件，也绝不退回自传。 */
function hasMediaPicker(ctx: ControlContext): boolean {
    return typeof ctx.self.openMediaPicker === 'function';
}

/** 附件文字用文件名（拿不到就退回地址），一串 storage 路径对读者没有意义。 */
function attachmentLabel(url: string, item: unknown): string {
    if (item && typeof item === 'object') {
        var raw = (item as { file_name?: unknown }).file_name;
        if (typeof raw === 'string' && raw !== '') return raw;
    }
    return url;
}

/** 把选中的附件以链接形态插进正文，并保证 AST 拿到这一笔改动。 */
function insertAttachmentLink(editor: HTMLElement, input: HTMLInputElement, ctx: ControlContext, path: string, url: string, label: string): void {
    var html = '<a href="' + escapeAttr(url) + '">' + escapeText(label) + '</a>&nbsp;';
    var host = editor as TrixEditorHost;
    if (host.editor && typeof host.editor.insertHTML === 'function') {
        // Trix 会派发 trix-change，交给 richTextField 里的监听统一回写 AST。
        host.editor.insertHTML(html);
        return;
    }
    // 编辑器实例尚未挂上（极早期）：直接拼进隐藏 input，至少不丢刚选中的附件。
    input.value = (input.value || '') + html;
    syncRichValue(ctx, path, input);
}

/** 打开媒体库选附件；返回是否真的打开了（未注入选择器 = 装配缺陷）。 */
function openAttachmentPicker(ctx: ControlContext, editor: HTMLElement, input: HTMLInputElement, path: string): boolean {
    if (!hasMediaPicker(ctx)) return false;
    ctx.self.openMediaPicker!(function (url: string, _id?: string, item?: unknown) {
        if (!url) return;
        insertAttachmentLink(editor, input, ctx, path, url, attachmentLabel(url, item));
    });
    return true;
}

export function bindRichAttachmentPicker(editor: HTMLElement, wrap: HTMLElement, ctx: ControlContext, path: string, input: HTMLInputElement): void {
    // 拖入/粘贴文件：摘掉 pending 附件后改走媒体库。
    editor.addEventListener('trix-attachment-add', function (event) {
        var trixEvent = event as TrixAttachmentEvent;
        var attachment = trixEvent.attachment || (trixEvent.detail && trixEvent.detail.attachment);
        // 非文件附件（内容附件 / 粘贴的富 HTML）没有 file，保持 Trix 默认行为。
        if (!attachment || !attachment.file) return;
        try { attachment.remove(); } catch (e) { /* 已不在文档中 */ }
        openAttachmentPicker(ctx, editor, input, path);
    });

    // 工具条「附件」按钮：捕获阶段接住，别让 Trix 先弹原生文件框。
    // 工具栏元素由 Trix 挂载编辑器时才创建，可能晚一拍，故这里重试一次。
    function wireToolbar(): boolean {
        var toolbar = wrap.querySelector('trix-toolbar');
        if (!toolbar) return false;
        var attach = toolbar.querySelector('[data-trix-action="attachFiles"]');
        if (!attach) return true;
        if (!hasMediaPicker(ctx)) {
            // 宿主没注入媒体库：藏掉这个按钮，而不是让它退回原生文件框。
            attach.remove();
            return true;
        }
        attach.addEventListener('click', function (event: Event) {
            event.preventDefault();
            event.stopPropagation();
            openAttachmentPicker(ctx, editor, input, path);
        }, true);
        return true;
    }
    if (!wireToolbar()) setTimeout(wireToolbar, 0);
}

/**
 * ensureTrixAlign 给 Trix 注册三个对齐块属性并往工具栏插按钮。
 *
 * Trix 原生没有对齐功能，但块属性机制支持任意 `htmlAttributes`：
 * 注册 textAlignLeft/Center/Right 三个终端属性，各自声明 style 样式，
 * 工具栏用 data-trix-attribute 触发（与粗体/斜体同一套机制）。
 *
 * 只注册一次：Trix.config 是全局单例，重复注册会覆盖但不必要。
 */
var trixAlignReady = false;
function ensureTrixAlign(): void {
    if (trixAlignReady || !window.Trix) return;
    trixAlignReady = true;
    var trix = window.Trix as unknown as {
        config: {
            blockAttributes: Record<string, unknown>;
            toolbar: { getDefaultHTML: () => string };
        };
    };
    if (!trix.config || !trix.config.blockAttributes) return;

    // 对齐走「直接改块元素 style」而不是 Trix 的块属性。
    //
    // 为什么不用 blockAttributes：Trix 的块属性只认 tagName 与 htmlAttributes（一个
    // 「允许哪些既有属性透传」的数组，值来自块自身的属性集），既不能带 inline style，
    // 三个又只能用同一个 tagName —— 注册了也激活不了。对齐是纯粹的呈现属性，
    // 直接写在块元素的 style 上最直接，且富文本清洗已放行 text-align 这一个值。
    //
    // 工具栏按钮用 data-wb-align（不是 data-trix-attribute，避免被 Trix 接管）。

    // 工具栏补一组对齐按钮（放在块工具之后）。
    var original = trix.config.toolbar.getDefaultHTML;
    trix.config.toolbar.getDefaultHTML = function (): string {
        var html = original();
        if (html.indexOf('data-trix-button-group="align-tools"') >= 0) {
            return html;
        }
        var group = '<span class="trix-button-group trix-button-group--align-tools" data-trix-button-group="align-tools">' +
            '<button type="button" class="trix-button" data-wb-align="left" title="左对齐">左</button>' +
            '<button type="button" class="trix-button" data-wb-align="center" title="居中">中</button>' +
            '<button type="button" class="trix-button" data-wb-align="right" title="右对齐">右</button>' +
            '</span>';
        // 插在 block-tools 组之后；找不到就退回追加到末尾。
        var marker = '</span>\n\n      <span class="trix-button-group trix-button-group--file-tools"';
        if (html.indexOf(marker) >= 0) {
            return html.replace(marker, '</span>\n\n      ' + group + '\n\n      <span class="trix-button-group trix-button-group--file-tools"');
        }
        return html.replace('</div>', group + '</div>');
    };

    // 已经渲染出来的工具栏要重建（它们在 config 改之前就已经生成了）。
    document.querySelectorAll<HTMLElement>('trix-toolbar').forEach(function (bar) {
        if (!bar.querySelector('[data-trix-button-group="align-tools"]')) {
            bar.innerHTML = trix.config.toolbar.getDefaultHTML();
        }
    });
}

export function richTextField(ctx: ControlContext, label: string, path: string): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field wb-field-richtext';
    var caption = document.createElement('label'); caption.textContent = label + '（富文本）'; wrap.appendChild(caption);

    // 关联隐藏 input：Trix 随编辑实时写入 value，表单 / htmx 序列化即可取到正文。
    var inputId = 'wb-richtext-' + (++richTextFieldSeq);
    var input = document.createElement('input');
    input.type = 'hidden';
    input.id = inputId;
    input.name = path.split('.').join('-');
    input.value = get(ctx, path) == null ? '' : String(get(ctx, path));
    wrap.appendChild(input);
    ctx.panel.appendChild(wrap);

    if (!window.Trix) {
        // vendor 资源缺失：退化为 textarea，保证正文仍可编辑（不静默丢内容）。
        var ta = document.createElement('textarea'); ta.rows = 8; ta.value = input.value;
        ta.addEventListener('change', function () { commit(ctx, path, ta.value); });
        wrap.appendChild(ta);
        return;
    }

    var originalHTML = input.value;
    var originalDoc = ctx.self.doc;
    var originalDevice = ctx.self.device;
    function mountEditor(): void {
    if (!wrap.isConnected || ctx.self.doc !== originalDoc || ctx.self.device !== originalDevice || ctx.self.findNode(ctx.node.id) !== ctx.node) return;
    input.value = window.SkyRichEditor!.hydrateValue!(originalHTML);
    // 对齐扩展要在创建编辑器之前注册。
    ensureTrixAlign();

    var editor = document.createElement('trix-editor');
    editor.setAttribute('input', inputId);
    editor.setAttribute('placeholder', '输入正文…');
    editor.className = 'wb-richtext-editor';
    (editor as HTMLElement & {__sreHydrated?: boolean}).__sreHydrated = true;
    // Trix 初始化会归一化 HTML；它不是作者修改，不写 AST 或历史。
    var initialized = false;
    var editorValue = '';
    editor.addEventListener('trix-initialize', function () {
        editorValue = input.value;
        initialized = true;
    });
    var richTimer: number | null = null;
    editor.addEventListener('trix-change', function () {
        if (!initialized || input.value === editorValue) return;
        editorValue = input.value;
        // 300ms 防抖：连续键入合并为一次历史快照与局部重绘。
        if (richTimer !== null) window.clearTimeout(richTimer);
        richTimer = window.setTimeout(function () {
            richTimer = null;
            syncRichValue(ctx, path, input);
        }, 300);
    });
    wrap.appendChild(editor);

    // 插入附件：粘贴、拖入、工具条按钮一律改道媒体库（不自传）。
    bindRichAttachmentPicker(editor, wrap, ctx, path, input);
    editor.addEventListener('trix-initialize', function () { wrap.dispatchEvent(new Event('wb-richtext-ready', {bubbles: true})); }, {once: true});

    // 段落对齐按钮：直接给光标所在的块元素写 style。
    // 捕获阶段监听：Trix 内部的 mousedown 会 preventDefault 掉按钮，等到冒泡就晚了。
    var toolbar = wrap.querySelector('trix-toolbar');
    if (toolbar) {
        toolbar.addEventListener('mousedown', function (ev: Event) {
            var target = ev.target as Element | null;
            var btn = target && target.closest ? target.closest<HTMLElement>('[data-wb-align]') : null;
            if (!btn) return;
            ev.preventDefault();
            var side = btn.getAttribute('data-wb-align') || '';
            var changed = applyBlockAlign(editor, side);
            markAlignButtons(toolbar!, side);
            // 对齐写在块元素的 style 上，Trix 的序列化结果里没有它 ——
            // 必须把 style 补回 input.value，否则保存后对齐丢失。
            if (changed) {
                input.value = serializeEditorHTML(editor);
                syncRichValue(ctx, path, input);
            }
        }, true);
    }
    }
    if (window.SkyRichEditor?.ready) void window.SkyRichEditor.ready.then(mountEditor);
}

/**
 * serializeEditorHTML 把编辑器 DOM 序列化成提交用的 HTML，并保留块级对齐 style。
 *
 * Trix 自己写的 input.value 不含「事后直接写上的 style」，所以这里以它的输出
 * 为基准，把每个块的 text-align 补回去。只动 text-align 一个属性，
 * 与富文本清洗白名单对齐（那边也只放行这一个值）。
 */
function serializeEditorHTML(editor: HTMLElement): string {
    var clone = editor.cloneNode(true) as HTMLElement;
    var live = editor.children;
    var copies = clone.children;
    for (var i = 0; i < live.length && i < copies.length; i++) {
        var from = live[i] as HTMLElement;
        var to = copies[i] as HTMLElement;
        var align = from.style ? from.style.textAlign : '';
        if (align === 'left' || align === 'center' || align === 'right') {
            to.setAttribute('style', 'text-align: ' + align);
        }
    }
    // 去掉 Trix 的内部块注释（<!--block-->）：它只是编辑器里的定位标记，
    // 存进正文既无意义又会让清洗后的产物带一段注释。
    return clone.innerHTML.replace(/<!--[\s\S]*?-->/g, '');
}

/**
 * applyBlockAlign 把对齐写到光标所在的块元素。
 *
 * 取当前块的方式：从 Trix 内部编辑器的选区拿到 anchorNode，
 * 再向上找到 trix-editor 的直接子元素（Trix 的块就是这一层 div）。
 * 清空对齐（side 为空）时移除 style。
 */
function applyBlockAlign(editor: HTMLElement, side: string): boolean {
    var sel = window.getSelection();
    var node: Node | null = sel && sel.anchorNode ? sel.anchorNode : null;
    if (!node) {
        // 没有选区时退化为「最后一个块」—— 作者刚点进编辑器还没放光标也能用。
        node = editor.lastElementChild;
    }
    if (!node) return false;
    var block: HTMLElement | null = null;
    var cur: Node | null = node;
    while (cur && cur !== editor) {
        if (cur.parentNode === editor && cur.nodeType === 1) { block = cur as HTMLElement; break; }
        cur = cur.parentNode;
    }
    if (!block) return false;
    if (side === 'left' || side === 'center' || side === 'right') {
        block.style.textAlign = side;
    } else {
        block.style.removeProperty('text-align');
        if (block.getAttribute('style') === '') block.removeAttribute('style');
    }
    return true;
}

/** markAlignButtons 同步工具栏的激活态（三个按钮互斥）。 */
function markAlignButtons(toolbar: Element, side: string): void {
    toolbar.querySelectorAll<HTMLElement>('[data-wb-align]').forEach(function (b) {
        b.classList.toggle('trix-active', b.getAttribute('data-wb-align') === side);
    });
}

// 排版组：组级设备切换，字号/行高/对齐绑 TextStyle 三端
// (fontSize 校验支持 clamp() 流式字号，输入以字母开头时不追加单位)。
// image 样式：固定高度三端（结构字段 schema 管不到）。
// 图片高度、标题对齐/宽度、副标题排版均已由 schema 驱动（ct tag / rtext 控件）渲染。
export function typographyPanel(ctx: ControlContext, typoPath: string): void {
    var device: Device = currentDevice(ctx);
    var devices: Array<[Device, string, string]> = [['desktop', '桌面', '桌'], ['tablet', '平板 768px', '平'], ['mobile', '手机 375px', '手']];
    var devLabel: Record<Device, string> = { desktop: '桌面', tablet: '平板', mobile: '手机' };
    var devRow = document.createElement('div'); devRow.className = 'wb-device-row';
    var devBtns: HTMLButtonElement[] = [];

    function devHasVal(d: Device): boolean {
        var branch = get(ctx, typoPath + '.' + d);
        if (!branch || typeof branch !== 'object') return false;
        var map = branch as Record<string, unknown>;
        return ['fontSize', 'lineHeight', 'textAlign'].some(function (k) {
            return map[k] != null && String(map[k]).trim() !== '';
        });
    }
    function inheritedField(field: 'fontSize' | 'lineHeight' | 'textAlign'): { value: string; source: Device | '' } {
        if (device === 'desktop') return { value: '', source: '' };
        var own = get(ctx, typoPath + '.' + device + '.' + field);
        if (own != null && String(own).trim() !== '') return { value: '', source: '' };
        var inf = effectiveWithSource({
            desktop: String(get(ctx, typoPath + '.desktop.' + field) || '').trim(),
            tablet: String(get(ctx, typoPath + '.tablet.' + field) || '').trim(),
            mobile: String(get(ctx, typoPath + '.mobile.' + field) || '').trim(),
        }, device);
        return inf.source && inf.source !== device ? inf : { value: '', source: '' };
    }

    var resetBtn = document.createElement('button');
    resetBtn.type = 'button'; resetBtn.className = 'wb-device-reset';
    resetBtn.textContent = '继承'; resetBtn.setAttribute('aria-label', '恢复继承值');
    resetBtn.hidden = true;
    resetBtn.addEventListener('click', function () {
        if (device === 'desktop') return;
        var curTypo = (get(ctx, typoPath) as Record<string, unknown> | undefined) || {};
        var nextTypo: Record<string, unknown> = {};
        Object.keys(curTypo).forEach(function (k) { if (k !== device) nextTypo[k] = curTypo[k]; });
        commit(ctx, typoPath, nextTypo, function () { rebuild(); });
    });

    function syncBadges(): void {
        devBtns.forEach(function (x) {
            var xd = x.dataset.dev as Device;
            x.classList.toggle('is-active', xd === device);
            x.setAttribute('aria-pressed', xd === device ? 'true' : 'false');
            x.classList.toggle('has-val', devHasVal(xd));
        });
        resetBtn.hidden = !(device !== 'desktop' && devHasVal(device));
    }

    devices.forEach(function (d) {
        var b = document.createElement('button');
        b.type = 'button'; b.className = 'wb-dev-btn'; b.title = d[1]; b.setAttribute('aria-label', d[1]); b.dataset.dev = d[0];
        var ico = document.createElement('span'); ico.className = 'wb-device-icon'; ico.textContent = d[2]; b.appendChild(ico);
        b.addEventListener('click', function () {
            if (ctx.self && typeof ctx.self.setDevice === 'function') {
                ctx.self.setDevice(d[0]);
            } else {
                device = d[0];
                rebuild();
            }
        });
        devBtns.push(b); devRow.appendChild(b);
    });
    devRow.appendChild(resetBtn);

    var host = document.createElement('div');
    var wrapAll = document.createElement('div'); wrapAll.className = 'wb-field wb-typo-group';
    var head = document.createElement('div'); head.className = 'wb-typo-head';
    var cap = document.createElement('label'); cap.textContent = '排版';
    head.appendChild(cap); head.appendChild(devRow);
    wrapAll.appendChild(head); wrapAll.appendChild(host);
    ctx.panel.appendChild(wrapAll);

    function base() { return typoPath + '.' + device; }
    function rebuild() {
        host.innerHTML = '';
        syncBadges();
        var save = ctx.panel;
        ctx.panel = host;
        var fsInh = inheritedField('fontSize');
        unitInput(ctx, '字号', base() + '.fontSize', ['px', 'rem', 'em', 'vw'], {
            placeholder: fsInh.value,
            inherited: !!fsInh.value,
            hint: fsInh.source ? '继承自' + devLabel[fsInh.source] + '：' + fsInh.value : '',
            onChange: syncBadges,
        });
        var lhInh = inheritedField('lineHeight');
        unitInput(ctx, '行高', base() + '.lineHeight', ['', 'px', 'rem'], {
            placeholder: lhInh.value,
            inherited: !!lhInh.value,
            hint: lhInh.source ? '继承自' + devLabel[lhInh.source] + '：' + lhInh.value : '',
            onChange: syncBadges,
        });
        var alignSeg = document.createElement('div'); alignSeg.className = 'wb-seg';
        var aligns = [['left', '左'], ['center', '中'], ['right', '右'], ['justify', '两端']];
        var cur = String(get(ctx, base() + '.textAlign') || '');
        var alignInh = cur ? { value: '', source: '' as Device | '' } : inheritedField('textAlign');
        var btns: HTMLButtonElement[] = [];
        aligns.forEach(function (a) {
            var b = document.createElement('button');
            b.type = 'button'; b.className = 'wb-seg-btn'; b.textContent = a[1];
            if (cur === a[0]) b.classList.add('is-active');
            else if (!cur && alignInh.value === a[0]) {
                b.classList.add('is-inherited');
                if (alignInh.source) b.title = '继承自' + devLabel[alignInh.source];
            }
            b.addEventListener('click', function () {
                var nextAlign = cur === a[0] ? '' : a[0];
                cur = nextAlign;
                commit(ctx, base() + '.textAlign', nextAlign);
                var nextInh = cur ? { value: '', source: '' as Device | '' } : inheritedField('textAlign');
                btns.forEach(function (x, idx) {
                    x.classList.toggle('is-active', cur === aligns[idx][0]);
                    x.classList.toggle('is-inherited', !cur && nextInh.value === aligns[idx][0]);
                });
                syncBadges();
            });
            btns.push(b); alignSeg.appendChild(b);
        });
        var aw = document.createElement('div'); aw.className = 'wb-field wb-field-seg';
        var ac = document.createElement('label'); ac.textContent = '对齐';
        aw.appendChild(ac); aw.appendChild(alignSeg); host.appendChild(aw);
        ctx.panel = save;
    }
    rebuild();
}

// renderIcon 安全渲染图标：仅白名单（WPIcons.names）名走 innerHTML（SVG 来自常量），
// 其余（自定义/未知名）退回 textContent，杜绝非白名单值注入。
export function renderIcon(el: HTMLElement | null, name: string | null | undefined, fallback: string): void {
    if (!el) { return; }
    const target = el;
    var wasConnected = target.isConnected;
    function draw() {
        if (wasConnected && !target.isConnected) { return; }
        if (name && window.WPIcons && window.WPIcons.names && window.WPIcons.names.indexOf(name) >= 0) {
            target.innerHTML = window.WPIcons.svg(name);
        } else {
            target.textContent = (name || fallback || '');
        }
    }
    var ensure = window.WBUI && window.WBUI.ensureIcons;
    if (window.WPIcons || !ensure) { draw(); return; }
    ensure().then(draw, draw);
}

// iconFilterBar 图标选择器工具栏：搜索框 + 分类标签。
// names 为可用图标名全集（可能是 opts.names 子集）；onchange 在筛选状态变化时回调。
// 返回 { el, filtered() }：el 为工具栏 DOM，filtered() 返回按当前分类+关键词筛选后的图标名。
export function iconFilterBar(names: string[], onchange: () => void): { el: HTMLElement; filtered(): string[] } {
    var state = { category: '', style: '', keyword: '' };
    var bar = document.createElement('div');
    bar.className = 'wb-icon-toolbar';
    var search = document.createElement('input');
    search.type = 'text';
    search.className = 'wb-icon-search';
    search.placeholder = '搜索图标…';
    search.addEventListener('input', function () { state.keyword = search.value; onchange(); });
    bar.appendChild(search);
    var styles = document.createElement('div');
    styles.className = 'wb-icon-styles';
    function styleBtn(v: string, label: string): HTMLButtonElement {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'wb-icon-cat';
        b.textContent = label;
        b.addEventListener('click', function () {
            state.style = v;
            Array.prototype.forEach.call(styles.children, function (x: Element) { x.classList.toggle('is-active', x === b); });
            onchange();
        });
        styles.appendChild(b);
        return b;
    }
    styleBtn('', '全部').classList.add('is-active');
    styleBtn('outlined', '描边');
    styleBtn('filled', '实心');
    bar.appendChild(styles);
    var cats = document.createElement('div');
    cats.className = 'wb-icon-cats';
    function catBtn(c: string, label: string): HTMLButtonElement {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'wb-icon-cat';
        b.textContent = label;
        b.addEventListener('click', function () {
            state.category = c;
            Array.prototype.forEach.call(cats.children, function (x: Element) { x.classList.toggle('is-active', x === b); });
            onchange();
        });
        cats.appendChild(b);
        return b;
    }
    catBtn('', '全部').classList.add('is-active');
    function fillCategories() {
        if (!window.WPIcons || !window.WPIcons.categories || cats.dataset.loaded === '1') { return; }
        cats.dataset.loaded = '1';
        window.WPIcons.categories.forEach(function (c) {
            catBtn(c, window.WPIcons.categoryLabel(c));
        });
    }
    if (window.WPIcons) {
        fillCategories();
    } else {
        var ensure = window.WBUI && window.WBUI.ensureIcons;
        if (ensure) { ensure().then(fillCategories, function () { /* 失败保持「全部」分类 */ }); }
    }
    bar.appendChild(cats);
    return {
        el: bar,
        filtered: function () {
            if (!window.WPIcons || !window.WPIcons.filter) return names;
            var out = window.WPIcons.filter(state.category, state.style, state.keyword);
            // opts.names 限定的子集取交集，保持调用方约束（如按钮只允许箭头图标）。
            if (names !== window.WPIcons.names) {
                var set: Record<string, boolean> = {};
                names.forEach(function (n) { set[n] = true; });
                out = out.filter(function (n) { return set[n]; });
            }
            return out;
        }
    };
}

// iconPopupPicker 弹层图标选择：点击小图标按钮弹出 SVG 网格，选后回填。
// onPick(value) 回调；当前值 current。
export function iconPopupPicker(
    ctx: ControlContext, triggerLabel: string, current: string,
    onPick: (value: string) => void, opts?: IconPickerOptions,
): { btn: HTMLElement; pop: HTMLElement; refresh(v: string): void } {
    const options = opts || {};
    var names = options.names || (window.WPIcons ? window.WPIcons.names : []);
    var ensure = window.WBUI && window.WBUI.ensureIcons;
    if (!options.names && !window.WPIcons && ensure) {
        ensure().then(function () {
            names = window.WPIcons ? window.WPIcons.names : names;
        }, function () { /* 失败保留空列表，下次打开重试 */ });
    }
    var btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'wb-icon-pop';
    renderIcon(btn, current, '＋');
    btn.title = '选择图标';
    btn.setAttribute('aria-label', triggerLabel || '选择图标');
    btn.setAttribute('aria-expanded', 'false');
    // 浮层。
    var pop = document.createElement('div');
    pop.className = 'wb-icon-pop-menu';
    pop.style.display = 'none';
    var grid = document.createElement('div');
    grid.className = 'wb-icon-grid';
    var pager = document.createElement('div');
    pager.className = 'wb-icon-pager';
    // 筛选条件变化时回到第一页（否则可能停在一个不存在的页码）。
    var toolbar = iconFilterBar(names, function () { page = 1; buildGrid(); });
    // 命名 closer：仅在浮层打开时挂载，关闭即解绑，避免每次构建累积 document 级监听器。
    function onDocClick(ev: MouseEvent) {
        var target = ev.target as Node | null;
        if (!pop.contains(target) && !btn.contains(target)) closePop();
    }
    function closePop() {
        pop.style.display = 'none';
        btn.setAttribute('aria-expanded', 'false');
        document.removeEventListener('click', onDocClick);
        window.removeEventListener('scroll', onViewportChange, true);
        window.removeEventListener('resize', onViewportChange);
    }
    // 分页：图标上千个，一次渲染既慢又难找；每页固定数量 + 底部翻页。
    var PAGE_SIZE = 60;
    var page = 1;
    function buildGrid() {
        grid.innerHTML = '';
        pager.innerHTML = '';
        var cur = current;
        var all = toolbar.filtered();
        var totalPages = Math.max(1, Math.ceil(all.length / PAGE_SIZE));
        if (page > totalPages) page = totalPages;
        if (page < 1) page = 1;
        var start = (page - 1) * PAGE_SIZE;
        var slice = all.slice(start, start + PAGE_SIZE);

        // 「无」（清空图标）只在第一页首位显示，避免每页都占一格。
        if (options.allowEmpty && page === 1) {
            var n0 = document.createElement('button'); n0.type='button'; n0.className='wb-icon-cell'+(cur===''?' is-active':'');
            n0.textContent='无'; n0.addEventListener('click', function(){ closePop(); onPick(''); });
            grid.appendChild(n0);
        }
        slice.forEach(function(nm){
            var b=document.createElement('button'); b.type='button';
            b.className='wb-icon-cell'+(cur===nm?' is-active':'');
            b.title=window.WPIcons?window.WPIcons.label(nm):nm;
            b.setAttribute('aria-label', b.title);
            renderIcon(b, nm, '');
            b.addEventListener('click', function(){ closePop(); onPick(nm); });
            grid.appendChild(b);
        });

        // 分页条：总数提示 + 上一页 / 页码 / 下一页。
        var info = document.createElement('span');
        info.className = 'wb-icon-page-info';
        info.textContent = all.length ? (all.length + ' 个 · 第 ' + page + '/' + totalPages + ' 页') : '没有匹配的图标';
        pager.appendChild(info);
        if (totalPages > 1) {
            var nav = document.createElement('span');
            nav.className = 'wb-icon-page-nav';
            function pageBtn(label: string, target: number, disabled: boolean) {
                var b = document.createElement('button');
                b.type = 'button'; b.className = 'wb-icon-page-btn';
                b.textContent = label;
                if (disabled) { b.disabled = true; b.classList.add('is-disabled'); }
                b.addEventListener('click', function () {
                    if (disabled) return;
                    page = target;
                    buildGrid();
                    grid.scrollTop = 0;
                });
                nav.appendChild(b);
            }
            pageBtn('‹', page - 1, page <= 1);
            // 页码窗口：当前页前后各 2 页 + 首尾。
            var win: number[] = [];
            for (var i = 1; i <= totalPages; i++) {
                if (i === 1 || i === totalPages || Math.abs(i - page) <= 2) win.push(i);
            }
            var last = 0;
            win.forEach(function (i) {
                if (last && i - last > 1) {
                    var dot = document.createElement('span');
                    dot.className = 'wb-icon-page-dot'; dot.textContent = '…';
                    nav.appendChild(dot);
                }
                var b = document.createElement('button');
                b.type = 'button';
                b.className = 'wb-icon-page-btn' + (i === page ? ' is-active' : '');
                b.textContent = String(i);
                b.addEventListener('click', function () { page = i; buildGrid(); grid.scrollTop = 0; });
                nav.appendChild(b);
                last = i;
            });
            pageBtn('›', page + 1, page >= totalPages);
            pager.appendChild(nav);
        }
    }
    // 不在创建时构建网格：图标上千个，预渲染会让检查器 DOM 膨胀到数百 KB。
    // 改为点击打开时才构建（buildGrid 在下方 click 处理里调用）。
    pop.appendChild(toolbar.el);
    pop.appendChild(grid);
    pop.appendChild(pager);
    // placePop 把浮层贴到触发按钮下方。
    //
    // 浮层是 position:fixed（见 editor.css）：absolute 会被检查器的滚动容器裁掉，
    // 而 width:100% 又会按包裹层（inline-block，宽度=按钮）算，把浮层压成一条缝。
    // 这里按按钮的视口坐标定位，并夹在视口内 —— 面板靠右时不让浮层溢出屏幕。
    function placePop(): void {
        var r = btn.getBoundingClientRect();
        var margin = 8;
        var w = pop.offsetWidth || 260;
        var h = pop.offsetHeight || 420;
        // 默认贴在按钮下方；下方放不下就翻到上方。
        var top = r.bottom + 6;
        if (top + h > window.innerHeight - margin && r.top - h - 6 > margin) {
            top = r.top - h - 6;
        }
        var left = r.left;
        if (left + w > window.innerWidth - margin) {
            left = Math.max(margin, window.innerWidth - w - margin);
        }
        pop.style.top = Math.max(margin, top) + 'px';
        pop.style.left = Math.max(margin, left) + 'px';
    }
    // 滚动 / 缩放时浮层会与按钮脱位：跟随重定位（按钮滚出视口则关闭）。
    function onViewportChange(): void {
        if (pop.style.display !== 'block') { return; }
        var r = btn.getBoundingClientRect();
        if (r.bottom < 0 || r.top > window.innerHeight) { closePop(); return; }
        placePop();
    }
    btn.addEventListener('click', function(){
        if (pop.style.display === 'block') { closePop(); return; }
        pop.style.display = 'block';
        placePop();
        window.addEventListener('scroll', onViewportChange, true);
        window.addEventListener('resize', onViewportChange);
        btn.setAttribute('aria-expanded', 'true');
        document.addEventListener('click', onDocClick);
        if (!names.length && ensure) {
            grid.textContent = '图标加载中…';
            ensure().then(function () {
                if (pop.style.display !== 'block') { return; }
                names = options.names || (window.WPIcons ? window.WPIcons.names : []);
                grid.textContent = '';
                buildGrid();
            }, function () {
                if (pop.style.display === 'block') {
                    grid.textContent = '图标库加载失败，关闭后重试';
                }
            });
            return;
        }
        buildGrid();
    });
    return { btn: btn, pop: pop, refresh: function(v){ current=v; renderIcon(btn, v, '＋'); } };
}

// iconPicker 视觉化图标选择：SVG 网格点选（无文字按钮）。
// opts.names 可用图标名列表（默认 WPIcons 全部）；opts.allowEmpty 首位加「无」。
export function iconPicker(ctx: ControlContext, label: string, path: string, opts?: IconPickerOptions): void {
    const options = opts || {};
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    var grid = document.createElement('div'); grid.className = 'wb-icon-grid';
    var names = options.names || (window.WPIcons ? window.WPIcons.names : []);
    var current = get(ctx, path) == null ? '' : String(get(ctx, path));
    var toolbar = iconFilterBar(names, paint);
    function paint() {
        grid.innerHTML = '';
        if (options.allowEmpty) {
            var none = document.createElement('button');
            none.type = 'button'; none.className = 'wb-icon-cell' + (current === '' ? ' is-active' : '');
            none.textContent = '无';
            none.addEventListener('click', function () { current = ''; commit(ctx, path, ''); paint(); });
            grid.appendChild(none);
        }
        toolbar.filtered().forEach(function (name) {
            var b = document.createElement('button');
            b.type = 'button';
            b.className = 'wb-icon-cell' + (current === name ? ' is-active' : '');
            b.title = window.WPIcons ? window.WPIcons.label(name) : name;
            renderIcon(b, name, '');
            b.addEventListener('click', function () {
                current = name;
                commit(ctx, path, name);
                paint();
            });
            grid.appendChild(b);
        });
    }
    paint();
    if (!names.length) {
        grid.textContent = '图标加载中…';
        var ensure = window.WBUI && window.WBUI.ensureIcons;
        if (ensure) {
            ensure().then(function () {
                if (!wrap.isConnected) { return; }
                names = options.names || (window.WPIcons ? window.WPIcons.names : []);
                grid.textContent = '';
                paint();
            }, function () {
                if (!wrap.isConnected) { return; }
                grid.textContent = '图标库加载失败，点击重试';
                grid.addEventListener('click', function () {
                    var retry = window.WBUI && window.WBUI.ensureIcons;
                    if (retry) { retry().then(function () { paint(); }, function () {}); }
                }, { once: true });
            });
        }
    }
    wrap.appendChild(toolbar.el);
    wrap.appendChild(grid);
    ctx.panel.appendChild(wrap);
}

