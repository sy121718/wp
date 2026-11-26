// editor/methods/controls/text.js — 富文本/排版/图标/类名控件（从 methods/inspector.js 提取）。

import { commit, get, iconInto, set } from './base.js';
import type { ControlContext } from './base.js';
import { unitInput } from './spacing.js';
import { getHost, normalizeAssetURL } from '../../core.js';
import type { Control } from '../../contracts.js';

// 富文本编辑器（Trix 2.x，本地 vendor 资源 /static/vendor/trix/）：
// 工具条与构建期白名单对齐（加粗/斜体/删除线/列表/引用/代码/链接），
// 提交 HTML 在发布构建时经 sanitizeRichHTML 白名单清洗（h1~h5 原样保留，不做标题层级降级）。
// 正文内容由 Trix 自动同步进关联的 <input type="hidden">（见 Trix README
// 「Integrating with Forms」），因此不写任何表单同步 / 提交钩子 JS。
//
// 附件上传（见下方 bindRichAttachmentUpload）：Trix 2.x 没有「用属性指定上传 URL」
// 的内置能力，粘贴/拖入图片只产生 pending attachment，必须自行监听
// trix-attachment-add → XHR 上传 → 回填 url/href，否则保存的 HTML 里 src 会被
// 协议白名单剥离成空 figure。上传端点由宿主提供（getHost().uploadURL）。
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

/** 上传接口的最小响应形状。 */
type UploadPayload = WPHTTP<Pick<import('../../../ui/browser-contracts.generated.js').AttachmentResp, 'url'>>;

// syncRichValue 把 Trix 写入隐藏 input 的 HTML 同步回 AST 节点属性。
// 工作台草稿以 AST JSON 提交（methods/api.js draft/save），不是表单提交，
// 因此必须写回节点属性；值未变化时跳过，避免初始化污染 undo 栈。
function syncRichValue(ctx: ControlContext, path: string, input: HTMLInputElement): void {
    if (ctx.self.findNode && ctx.self.findNode(ctx.node.id) !== ctx.node) return;
    var html = input.value || '';
    var prev = get(ctx, path) == null ? '' : String(get(ctx, path));
    if (html === prev) return;
    ctx.self.snapshot();
    set(ctx, path, html);
    ctx.self.renderTree(); ctx.self.refreshCanvas(); ctx.self.renderUI();
}

// bindRichAttachmentUpload 接管 Trix 附件上传（Trix 官方约定，见 README
// 「Storing Attachments」；本地 vendor 为 trix 2.1.19）。
//
// 用到的 Trix 附件 API（已按 2.1.19 源码核对，ManagedAttachment 逐项代理）：
//   - 事件 trix-attachment-add，event.attachment 为 ManagedAttachment
//     （Trix 把 detail 平铺到事件对象上，同时保留 event.detail.attachment 兜底）
//   - attachment.setUploadProgress(0~100)：进度是百分数，不是 0~1
//   - attachment.setAttributes({ url, href })：上传成功后回填，Trix 随即渲染 figure/img
//   - attachment.remove()：失败时移除 pending 附件（留着会写进正文变成空 figure）
function bindRichAttachmentUpload(editor: HTMLElement, wrap: HTMLElement, ctx: ControlContext, path: string, input: HTMLInputElement): void {
    var hintTimer: ReturnType<typeof setTimeout> | null = null;

    // 可见提示：上传中/成功/失败都在字段下方显示一行文字，8 秒后自动清空。
    function hint(text: string, isError: boolean) {
        var box = wrap.querySelector<HTMLElement>('.wb-richtext-upload-hint');
        if (!box) {
            box = document.createElement('div');
            box.className = 'wb-richtext-upload-hint';
            box.style.marginTop = '6px';
            box.style.fontSize = '12px';
            box.style.lineHeight = '1.5';
            wrap.appendChild(box);
        }
        box.style.color = isError ? '#cf1322' : '#8c8c8c';
        box.textContent = text;
        if (hintTimer) { clearTimeout(hintTimer); hintTimer = null; }
        if (text) {
            const target = box;
            hintTimer = setTimeout(function () { target.textContent = ''; }, 8000);
        }
    }

    editor.addEventListener('trix-attachment-add', function (event) {
        var trixEvent = event as TrixAttachmentEvent;
        var attachment = trixEvent.attachment || (trixEvent.detail && trixEvent.detail.attachment);
        // 非文件附件（内容附件 / 粘贴的富 HTML）没有 file，保持 Trix 默认行为。
        if (!attachment || !attachment.file) return;
        // 收窄后的值供下面的闭包共用（闭包会让可变量的收窄失效）。
        const item = attachment;
        const file = attachment.file;
        var form = new FormData();
        form.append('file', file);   // 字段名对齐 media 模块的 c.FormFile("file")

        var xhr = new XMLHttpRequest();
        // 附件上传端点由宿主装配；工具只接 URL 与回填结果。
        xhr.open('POST', getHost().uploadURL as string, true);
        // CSRF 头由宿主提供；不设置 Content-Type——浏览器自动补 multipart boundary。
        var headers = getHost().csrfHeaders({});
        Object.keys(headers).forEach(function (key) { xhr.setRequestHeader(key, headers[key]); });

        item.setUploadProgress(0);
        xhr.upload.onprogress = function (e) {
            if (!e.lengthComputable || !e.total) return;
            item.setUploadProgress(Math.round(e.loaded / e.total * 100));
        };

        function fail(message: string) {
            // 失败必须移除 pending 附件：留着会被写进正文并渲染成空 figure。
            try { item.remove(); } catch (e) { /* 已不在文档中 */ }
            hint((message || '上传失败') + '（已移除该附件）', true);
        }

        xhr.onload = function () {
            var payload: UploadPayload | null = null;
            try { payload = JSON.parse(xhr.responseText) as UploadPayload; } catch (e) { payload = null; }
            var url = normalizeAssetURL(payload && payload.data && payload.data.url);
            var failed = xhr.status < 200 || xhr.status >= 300 ||
                (payload && typeof payload.code === 'number' && payload.code >= 400) || !url;
            if (failed) {
                fail((payload && payload.message) || ('上传失败（HTTP ' + xhr.status + '）'));
                return;
            }
            item.setUploadProgress(100);
            item.setAttributes({ url: url, href: url });
            hint('已上传：' + (file.name || '附件'), false);
            // attachment-add 只更新隐藏 input 的 value、不派发 trix-change，
            // 故这里主动回写 AST；延到下一帧，等 Trix 渲染完 figure 再读 value。
            setTimeout(function () { syncRichValue(ctx, path, input); }, 0);
        };
        xhr.onerror = function () { fail('网络错误，上传失败'); };
        xhr.onabort = function () { fail('上传已取消'); };

        hint('上传中：' + (file.name || '附件'), false);
        xhr.send(form);
    });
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

    // 对齐扩展要在创建编辑器之前注册：工具栏 HTML 在元素挂载时就生成了。
    ensureTrixAlign();

    var editor = document.createElement('trix-editor');
    editor.setAttribute('input', inputId);
    editor.setAttribute('placeholder', '输入正文…');
    editor.className = 'wb-richtext-editor';
    wrap.appendChild(editor);

    // AST 回写：正文变化（含附件上传成功后的 figure 更新）统一走 syncRichValue。
    editor.addEventListener('trix-change', function () { syncRichValue(ctx, path, input); });

    // 图片/文件附件上传：粘贴、拖入、工具条插图都产生 pending attachment，
    // 由这里接管上传并回填 URL。
    bindRichAttachmentUpload(editor, wrap, ctx, path, input);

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
    var device = 'desktop';
    // [设备键, 图标名, 加载间隙的回退字]
    var devices: Array<[string, string, string]> = [['desktop', 'monitor', '桌'], ['tablet', 'tablet', '平'], ['mobile', 'smartphone', '手']];
    var devRow = document.createElement('div'); devRow.className = 'wb-device-row';
    var devBtns: HTMLButtonElement[] = [];
    devices.forEach(function (d) {
        var b = document.createElement('button');
        b.type = 'button'; b.className = 'wb-dev-btn'; b.title = d[0]; b.dataset.dev = d[0];
        var ico = document.createElement('span'); iconInto(ico, d[1], d[2]); b.appendChild(ico);
        b.addEventListener('click', function () {
            device = d[0];
            devBtns.forEach(function (x) { x.classList.toggle('is-active', x.dataset.dev === device); });
            rebuild();
        });
        devBtns.push(b); devRow.appendChild(b);
    });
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
        devBtns.forEach(function (x) { x.classList.toggle('is-active', x.dataset.dev === device); });
        var save = ctx.panel;
        ctx.panel = host;
        unitInput(ctx, '字号', base() + '.fontSize', ['px', 'rem', 'em', 'vw']);
        unitInput(ctx, '行高', base() + '.lineHeight', ['', 'px', 'rem']);
        var alignSeg = document.createElement('div'); alignSeg.className = 'wb-seg';
        var aligns = [['left', '左'], ['center', '中'], ['right', '右'], ['justify', '两端']];
        var cur = get(ctx, base() + '.textAlign') || '';
        var btns: HTMLButtonElement[] = [];
        aligns.forEach(function (a) {
            var b = document.createElement('button');
            b.type = 'button'; b.className = 'wb-seg-btn'; b.textContent = a[1];
            if (cur === a[0]) b.classList.add('is-active');
            b.addEventListener('click', function () {
                commit(ctx, base() + '.textAlign', a[0]);
                btns.forEach(function (x) { x.classList.toggle('is-active', x === b); });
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
    btn.addEventListener('click', function(){
        if (pop.style.display === 'block') { closePop(); return; }
        pop.style.display = 'block';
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

