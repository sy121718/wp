// 富文本附件 = 媒体库改道（node:test + vm，无浏览器、无依赖）。
//
// 背景：Trix 的「附件」按钮与拖入/粘贴文件原本会产生 pending attachment，等我们发
// XHR 把 url/href 回填给它。媒体单一入口的架构决定之后，这条自建上传必须消失：
// 附件一律在媒体库里选，选中的地址以 <a href> 落进正文。回归形态很隐蔽 ——
// 界面上「能插附件」，只是文件进了别的地方（绕过鉴权、校验与审计）。
//
// 这里跑真实产物 pkg/builder/editor/assets/js/editor/methods/controls/text.js，断言：
//   1. trix-attachment-add 带 file 时摘掉 pending 附件并打开媒体库；
//   2. 不带 file 的附件（内容附件 / 粘贴 HTML）保持 Trix 默认行为；
//   3. 工具条 attachFiles 在捕获阶段被接住，preventDefault 后开媒体库，Trix 自己的处理不执行；
//   4. 宿主没注入媒体库时按钮被移除，绝不退回原生文件框；
//   5. 选中后按 <a href="地址">文件名</a> 插入，编辑器实例缺失时退回隐藏 input；
//   6. 产物里不得出现 FormData / XMLHttpRequest / 上传端点（与 check-media-single-source.sh 同口径）。
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function stripModuleSyntax(src) {
    const exported = [];
    const body = src
        .replace(/\bimport\s*\{([\s\S]*?)\}\s*from\s*["'][^"']+["']\s*;?/g, function (_, bindings) {
            return bindings.split(',').map(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                return m ? 'var ' + m[2] + ' = typeof ' + m[1] + ' !== "undefined" ? ' + m[1] + ' : undefined;' : '';
            }).join('');
        })
        .replace(/\bexport\s*\{([\s\S]*?)\}\s*;?/g, function (_, list) {
            list.split(',').forEach(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                if (m) exported.push([m[2], m[1]]);
                else if (part.trim()) exported.push([part.trim(), part.trim()]);
            });
            return '';
        })
        .replace(/\bexport\s+(?=(?:async\s+)?(?:function|const|var|let|class)\b)/g, '');
    const assign = exported.map(function (pair) {
        return 'globalThis[' + JSON.stringify(pair[0]) + ']=' + pair[1] + ';';
    }).join('');
    return '(function(){\n' + body + '\n' + assign + '\n})();';
}

const TEXT_JS = path.join(__dirname, '..', '..', '..', '..', '..',
    'pkg/builder/editor/assets/js/editor/methods/controls/text.js');

function loadText() {
    const source = stripModuleSyntax(fs.readFileSync(TEXT_JS, 'utf8'));
    const context = vm.createContext({
        console,
        setTimeout,
        clearTimeout,
        document: { createElement: (tag) => el(tag), querySelectorAll: () => [] },
        window: {},
        get: () => '',
        set: () => {},
        commit: () => {},
        iconInto: () => {},
        unbindBoundProp: () => false,
        unitInput: () => el('input'),
    });
    vm.runInContext(source, context, { filename: TEXT_JS });
    return context;
}

// ---- 最小元素桩：只实现绑定与冒泡需要的那几条 ----
function el(tag) {
    const node = {
        tagName: String(tag).toUpperCase(),
        attrs: new Map(),
        listeners: {},
        removed: false,
        setAttribute(k, v) { this.attrs.set(k, String(v)); },
        getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; },
        addEventListener(type, fn, capture) {
            (this.listeners[type] = this.listeners[type] || []).push({ fn, capture: !!capture });
        },
        remove() { this.removed = true; },
        emit(type, event) {
            const list = (this.listeners[type] || []).slice();
            // 捕获阶段先跑（与浏览器一致：真实冒泡由父节点负责，这里只测本节点绑定）
            for (const item of list) {
                if (item.capture) item.fn.call(this, event);
            }
            if (event.propagationStopped) return;
            for (const item of list) {
                if (!item.capture) item.fn.call(this, event);
            }
        },
    };
    return node;
}

function buildWrap(attachButton) {
    const toolbar = el('trix-toolbar');
    if (attachButton) toolbar.querySelector = (sel) => (sel === '[data-trix-action="attachFiles"]' ? attachButton : null);
    else toolbar.querySelector = () => null;
    const wrap = el('div');
    wrap.querySelector = (sel) => (sel === 'trix-toolbar' ? toolbar : null);
    return { wrap, toolbar, attach: attachButton };
}

function ctxWith(picker) {
    // syncRichValue 的写回链（快照 → 存值 → 重画）：这里只验证值落到了哪与刷新调用，
    // 渲染由各自的测试负责。
    const flushCalls = [];
    const ctx = {
        node: { id: 'n1' },
        self: {
            snapshot() {}, renderTree() {}, refreshCanvas() {}, renderUI() {},
            patchCanvas() {}, flushCanvas() { flushCalls.push('flush'); }, syncInspector() {},
        },
        panel: el('div'),
        flushCalls,
    };
    if (picker) ctx.self.openMediaPicker = picker;
    return ctx;
}

function event(extra) {
    const ev = { prevented: false, propagationStopped: false, preventDefault() { ev.prevented = true; }, stopPropagation() { ev.propagationStopped = true; } };
    return Object.assign(ev, extra || {});
}

test('trix-attachment-add 带文件：摘掉附件并打开媒体库', () => {
    const text = loadText();
    const calls = [];
    const { wrap } = buildWrap(el('button'));
    const editor = el('trix-editor');
    const input = { value: '' };
    text.bindRichAttachmentPicker(editor, wrap, ctxWith((onPick) => calls.push(onPick)), 'props.rich', input);

    let removed = 0;
    editor.emit('trix-attachment-add', event({ attachment: { file: { name: 'a.pdf' }, remove() { removed += 1; } } }));

    assert.equal(removed, 1, 'pending 附件必须摘掉，否则正文里会留空 figure');
    assert.equal(calls.length, 1, '必须打开媒体库');
});

test('不带 file 的附件保持 Trix 默认行为', () => {
    const text = loadText();
    const calls = [];
    const { wrap } = buildWrap(el('button'));
    const editor = el('trix-editor');
    text.bindRichAttachmentPicker(editor, wrap, ctxWith((onPick) => calls.push(onPick)), 'props.rich', { value: '' });

    let removed = 0;
    editor.emit('trix-attachment-add', event({ attachment: { remove() { removed += 1; } } }));

    assert.equal(removed, 0);
    assert.equal(calls.length, 0, '内容附件不该被改道');
});

test('工具条附件按钮在捕获阶段改道媒体库，Trix 自己的处理不执行', () => {
    const text = loadText();
    const calls = [];
    const attach = el('button');
    let trixOwnHandler = 0;
    attach.addEventListener('click', () => { trixOwnHandler += 1; });  // 模拟 Trix 自己的冒泡处理器
    const { wrap } = buildWrap(attach);
    text.bindRichAttachmentPicker(el('trix-editor'), wrap, ctxWith((onPick) => calls.push(onPick)), 'props.rich', { value: '' });

    const ev = event();
    attach.emit('click', ev);

    assert.equal(ev.prevented, true, '必须阻止原生文件框');
    assert.equal(ev.propagationStopped, true, '必须挡住 Trix 的处理');
    assert.equal(trixOwnHandler, 0);
    assert.equal(calls.length, 1);
});

test('宿主没注入媒体库时移除附件按钮，不退回原生文件框', () => {
    const text = loadText();
    const attach = el('button');
    const { wrap } = buildWrap(attach);
    text.bindRichAttachmentPicker(el('trix-editor'), wrap, ctxWith(null), 'props.rich', { value: '' });
    assert.equal(attach.removed, true);
});

test('选中后插入 <a href> 链接，编辑器实例缺失时退回隐藏 input', () => {
    const text = loadText();
    const pickers = [];
    const editor = el('trix-editor');
    const input = { value: '' };
    const { wrap } = buildWrap(el('button'));
    const ctx = ctxWith((onPick) => pickers.push(onPick));
    text.bindRichAttachmentPicker(editor, wrap, ctx, 'props.rich', input);
    // 媒体库回调由「拖入文件」这条入口交出来（按钮那条已验证过同一函数）
    editor.emit('trix-attachment-add', event({ attachment: { file: { name: 'a.pdf' }, remove() {} } }));
    assert.equal(pickers.length, 1, '选取入口必须交出回调');

    // 有编辑器实例：走 insertHTML
    const inserted = [];
    editor.editor = { insertHTML: (html) => inserted.push(html) };
    pickers[0]('/storage/a.pdf', '9', { file_name: '报价单.pdf' });
    assert.deepEqual(inserted, ['<a href="/storage/a.pdf">报价单.pdf</a>&nbsp;']);

    // 没有编辑器实例：直接拼进隐藏 input 并触发 flushCanvas 刷新画布
    delete editor.editor;
    pickers[0]('/storage/b.pdf');
    assert.equal(input.value, '<a href="/storage/b.pdf">/storage/b.pdf</a>&nbsp;');
    assert.equal(ctx.flushCalls.length, 1, '回退写入隐藏 input 后必须刷新画布');

    // 空地址不产生空链接
    pickers[0]('', '');
    assert.equal(input.value, '<a href="/storage/b.pdf">/storage/b.pdf</a>&nbsp;');
    assert.equal(ctx.flushCalls.length, 1, '空地址不得触发额外刷新');
});

test('产物里不得残留自建上传接线', () => {
    const source = fs.readFileSync(TEXT_JS, 'utf8');
    for (const banned of ['FormData', 'XMLHttpRequest', '/api/media/upload']) {
        assert.equal(source.includes(banned), false, '富文本附件必须走媒体库，产物里不能出现 ' + banned);
    }
});
