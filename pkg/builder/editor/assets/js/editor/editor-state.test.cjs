const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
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


// 加载工具内核（core 的依赖目录需要桩）；只验通用状态语义，不触应用端点。
function loadCore() {
    // 产物由 esbuild 生成：import 与文末 `export { … };` 块要整体剥掉才能进 vm。
    const source = stripModuleSyntax(fs.readFileSync(__dirname + '/core.js', 'utf8'));
    const document = { getElementById() { return null; }, querySelector() { return null; } };
    const ctx = vm.createContext({ document, console, JSON, URL, URLSearchParams, window: {}, sessionStorage: { getItem() { return null; } },
        wbText: (_key, fallback) => fallback,
        wbFormat: (template, args) => String(template).replace(/\{(\w+)\}/g, (m, k) =>
            Object.prototype.hasOwnProperty.call(args, k) ? String(args[k]) : m) });
    vm.runInContext(source, ctx, { filename: 'core.js' });
    return ctx;
}

function loadApi(core, dependencies = {}) {
    const source = stripModuleSyntax(fs.readFileSync(__dirname + '/methods/api.js', 'utf8'));
    // fetch 桩只在工具误用全局取端点时被命中；宿主已提供 save 时不应走到。
    let fetchCalls = 0;
    const ctx = vm.createContext({ getHost: core.getHost, meta: core.meta, console, JSON, setTimeout, clearTimeout,
        wbText: (_key, fallback) => fallback,
        wbFormat: (template, args) => String(template).replace(/\{(\w+)\}/g, (m, k) =>
            Object.prototype.hasOwnProperty.call(args, k) ? String(args[k]) : m),
        flushGeometryEdits: dependencies.flushGeometryEdits || (async () => true),
        cancelGeometry: dependencies.cancelGeometry || (() => {}),
        fetch() { fetchCalls++; throw new Error('工具不得直接 fetch 应用端点'); } });
    vm.runInContext(source, ctx);
    return { api: ctx.apiMethods, fetchCalls: () => fetchCalls };
}

function editor(api, host) {
    let saveCalls = 0;
    const wb = Object.assign({
        doc: { root: [{ id: 'h', props: { text: '原文' } }] }, draftVersion: 1,
        busy: false, saveState: 'dirty', undoStack: [], redoStack: [], notice: '',
        backupCleared: 0, backupCount: 0,
        clearBackup() { this.backupCleared++; }, backupDoc() { this.backupCount++; },
        renderUI() {}, setNotice(text) { this.notice = text; },
        afterSave: api.afterSave
    }, api);
    return { wb, saveCalls: () => saveCalls };
}

test('保存成功后版本与状态更新，迟到的新输入不被标记为已保存', async () => {
    let resolve;
    let started;
    const savingStarted = new Promise(r => { started = r; });
    const host = {
        save(wb, savedDocument) { return new Promise(r => { resolve = () => r({ draftVersion: 2 }); started(); }); },
        afterSave() {}, onSaved() {}
    };
    const core = loadCore();
    core.configureHost(host);
    const { api } = loadApi(core);
    const { wb } = editor(api, host);
    const saving = wb.saveDraft();
    await savingStarted;
    wb.doc.root[0].props.text = '保存期间的新文字';
    resolve();
    assert.equal(await saving, true);
    assert.equal(wb.draftVersion, 2);
    assert.equal(wb.saveState, 'dirty');
    assert.equal(wb.backupCleared, 0);
    assert.equal(wb.doc.root[0].props.text, '保存期间的新文字');
});

test('保存失败保留版本与输入，并恢复忙碌态', async () => {
    const host = {
        save() { const e = new Error('版本冲突'); e.status = 409; return Promise.reject(e); },
        afterSave() {}, onSaved() {}
    };
    const core = loadCore();
    core.configureHost(host);
    const { api } = loadApi(core);
    const { wb } = editor(api, host);
    const failures = [];
    wb.feedback = {
        requestReason(error) { assert.equal(error.status, 409); return error.message; },
        fail(...args) { failures.push(args); }
    };
    const before = JSON.stringify(wb.doc);
    assert.equal(await wb.saveDraft(), false);
    assert.equal(wb.busy, false);
    assert.equal(wb.saveState, 'error');
    assert.equal(wb.draftVersion, 1);
    assert.equal(JSON.stringify(wb.doc), before);
    assert.deepEqual(failures,[['save', '版本冲突']]);
    assert.equal(wb.notice, '');
});

test('保存与发布只经宿主操作，工具不自行拼端点', async () => {
    let published = 0;
    const host = { save() { return Promise.resolve({ version: 2 }); }, afterSave() {}, onSaved() {}, publish() { published++; return Promise.resolve(true); } };
    const core = loadCore();
    core.configureHost(host);
    const { api, fetchCalls } = loadApi(core);
    const { wb } = editor(api, host);
    await wb.saveDraft();
    await wb.publishFlow();
    assert.equal(published, 1);
    assert.equal(fetchCalls(), 0);
});

test('保存等待真实几何日志验收，并保存等待期间的后续编辑', async () => {
    const journal = await import('./geometry-journal.js');
    const { flushGeometryEdits } = await import('./geometry-inspector.js');
    let release;
    const validation = new Promise(r => { release = r; });
    const saved = [];
    const core = loadCore();
    core.configureHost({ save(wb, doc) { saved.push(doc); return Promise.resolve({ version: 2 }); }, afterSave() {}, onSaved() {} });
    const { api } = loadApi(core, { flushGeometryEdits });
    const { wb } = editor(api);
    Object.assign(wb, { snapshot() { journal.observeGeometrySnapshot(this); this.undoStack.push(JSON.stringify(this.doc)); }, renderTree() {}, syncInspector() {} });
    const hooks = { validate: () => validation, present() {}, cancel() {} };
    const change = text => doc => { const next = structuredClone(doc); next.root[0].props.text = text; return next; };
    journal.submitGeometry(wb, change('首个几何输入'), hooks);
    const saving = wb.saveDraft();
    await Promise.resolve();
    assert.equal(saved.length, 0, '待验文档不得进入宿主持久化');
    journal.submitGeometry(wb, change('等待期间的后续输入'), hooks);
    release();
    assert.equal(await saving, true);
    assert.equal(saved.length, 1);
    assert.equal(JSON.parse(saved[0]).root[0].props.text, '等待期间的后续输入');
    assert.equal(wb.saveState, 'saved');
});

test('几何日志未收敛时降级按当前文档保存与发布，不阻断宿主提交', async () => {
    const saved = [];
    let published = 0;
    const core = loadCore();
    core.configureHost({
        save(wb, doc) { saved.push(doc); return Promise.resolve({ draftVersion: 2 }); },
        afterSave() {},
        onSaved() {},
        publish() { published++; return Promise.resolve(true); }
    });
    const { api } = loadApi(core, { flushGeometryEdits: async () => false });
    const { wb } = editor(api);
    const before = JSON.stringify(wb.doc);
    assert.equal(await wb.saveDraft(), true);
    assert.equal(saved.length, 1);
    assert.equal(saved[0], before);
    assert.equal(wb.draftVersion, 2);
    assert.equal(wb.saveState, 'saved');
    assert.equal(wb.busy, false);
    assert.equal(await wb.publishFlow(), true);
    assert.equal(published, 1);
});
