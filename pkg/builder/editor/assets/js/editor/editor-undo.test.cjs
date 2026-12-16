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


let geometryJournal, geometryEpoch;
test.before(async () => {
    geometryJournal = await import('./geometry-journal.js');
    geometryEpoch = await import('./geometry-epoch.js');
});

// 撤销/重做链路的行为测试：真实加载 state.js（快照/undo/redo 的唯一实现），
// 验栈语义与失效约定；入栈时序按真实调用点约定——snapshot() 在变更**之前**调用
// （tree.js/canvas.js/inspector.js 全部 18 处同此），栈内存的是「变更前」状态。
// 形态沿用 editor-state.test.cjs：strip import 后在 vm 里执行，桩 document 与宿主。

function loadState() {
    // 产物导出是文末 `export { stateMethods };` 块，剥掉后剩 `const stateMethods` ——
    // vm 顶层 const 不挂 context，改成 var 取回。只换加载方式，断言不动。
    const source = stripModuleSyntax(fs.readFileSync(__dirname + '/methods/state.js', 'utf8'));
    const document = { getElementById() { return null; }, querySelector() { return null; } };
    const ctx = vm.createContext({
        document, console, JSON, setTimeout, clearTimeout,
        observeGeometrySnapshot: geometryJournal.observeGeometrySnapshot,
        rebaseGeometryJournal: geometryJournal.rebaseGeometryJournal,
        invalidateGeometry: geometryEpoch.invalidateGeometry,
        localStorage: { getItem() { return null; }, setItem() {}, removeItem() {} }
    });
    // 画布未挂载，仍执行真实取消逻辑和 epoch 失效，而非跳过几何依赖。
    const canvas = stripModuleSyntax(fs.readFileSync(__dirname + '/geometry-canvas.js', 'utf8'));
    vm.runInContext(canvas, ctx, { filename: 'geometry-canvas.js' });
    const historyPatch = stripModuleSyntax(fs.readFileSync(__dirname + '/history-patch.js', 'utf8'));
    vm.runInContext(historyPatch, ctx, { filename: 'history-patch.js' });
    vm.runInContext(source, ctx, { filename: 'methods/state.js' });
    return ctx.stateMethods;
}

// 最小编辑器实例：只带 state.js 依赖的字段与方法桩。
// renderTree/refreshCanvas/syncInspector 计数即可验证 undo/redo 的重绘约定。
// canUndo/canRedo getter 在真实编辑器由 index.js 工厂定义（不在 stateMethods），
// 桩实例按同一语义补齐，避免测试假手未定义值。
function editor(state) {
    var wb = Object.assign({
        doc: { root: [{ id: 'n1', props: { text: '原文' } }] },
        saveState: '', notice: '',
        undoStack: [], redoStack: [], renders: 0,
        invalidateInspector() { this.invalidated = true; },
        renderTree() { this.renders++; },
        refreshCanvas() { this.renders++; },
        syncInspector() { this.renders++; },
        renderUI() {},
        setNotice(text) { this.notice = text || ''; }
    }, state);
    Object.defineProperty(wb, 'canUndo', { get: function () { return this.undoStack.length > 0; } });
    Object.defineProperty(wb, 'canRedo', { get: function () { return this.redoStack.length > 0; } });
    return wb;
}

// change(wb, value) 模拟真实调用点的标准时序：先 snapshot（保住变更前状态）再赋值。
function change(wb, value) {
    wb.snapshot();
    wb.doc.root[0].props.text = value;
}

test('先快照后变更：undo 逐版回退，redo 恢复；新变更作废 redo 栈', () => {
    const wb = editor(loadState());
    wb.meta = { pageId: 'p1' };

    change(wb, '改一');
    change(wb, '改二');
    assert.equal(wb.undoStack.length, 2, '两次变更各留一份变更前快照');

    wb.undo();
    assert.equal(wb.doc.root[0].props.text, '改一', 'undo 应回到上一版本');
    assert.equal(wb.redoStack.length, 1, 'undo 应把当前态推入 redo 栈');

    wb.redo();
    assert.equal(wb.doc.root[0].props.text, '改二', 'redo 应恢复被撤销的版本');
    assert.equal(wb.undoStack.length, 2, 'redo 后 undo 栈回到撤销前深度');

    // 新 snapshot 必须作废 redo 栈（分支变更后不能再 redo 到废弃未来）。
    change(wb, '改三');
    assert.equal(wb.redoStack.length, 0, '新变更后 redo 栈必须清空');
    assert.equal(wb.saveState, 'dirty', '快照后标记为有未保存修改');
});

test('undo/redo 触发三处重绘并先失效检查器；空栈为 no-op 不重绘', () => {
    const wb = editor(loadState());
    wb.meta = { pageId: 'p1' };

    // 空栈 undo：不抛错、不重绘、不失效。
    wb.renders = 0; wb.invalidated = false;
    wb.undo();
    assert.equal(wb.renders, 0, '空栈 undo 不应重绘');
    assert.equal(wb.invalidated, false, '空栈 undo 不应失效检查器');

    change(wb, '改');
    wb.renders = 0; wb.invalidated = false;
    wb.undo();
    assert.equal(wb.invalidated, true, 'undo 前应先失效检查器缓存');
    assert.equal(wb.renders, 3, 'undo 应触发树/画布/检查器三处重绘');
    assert.equal(wb.doc.root[0].props.text, '原文', 'undo 回到变更前状态');
    assert.equal(wb.saveState, 'dirty', 'undo 后仍视为有未保存修改');
});

test('入栈是字节快照，不是引用——快照不受后续原地修改影响', () => {
    const wb = editor(loadState());
    wb.meta = { pageId: 'p1' };

    wb.snapshot();                       // 栈内定格 {原文}
    wb.doc.root[0].props.text = '改';
    assert.equal(JSON.parse(wb.undoStack[0].beforePatch).root[0].props.text, '原文',
        '占位步保存变更前文档，不应随后续原地修改变化');

    wb.undo();
    assert.equal(wb.doc.root[0].props.text, '原文');
    // undo 回来的 doc 是独立对象：再改不串 redo 栈。
    wb.doc.root[0].props.text = '又改';
    assert.equal(JSON.parse(wb.redoStack[0].changes[0].afterPatch).props.text, '改',
        'redo 补丁内定格 undo 时的 {改}，不被 undo 后的新修改污染');
});

test('快照上限 100：第 101 次变更丢弃最旧而不是无限增长', () => {
    const wb = editor(loadState());
    wb.meta = { pageId: 'p1' };

    // 循环 101 次变更产生 101 份「变更前」快照（原文 + v0..v99），首份（原文）被丢。
    for (var i = 0; i < 101; i++) {
        change(wb, 'v' + i);
    }
    assert.equal(wb.undoStack.length, 100, '栈深应封顶在 100');
    for (var j = 0; j < 100; j++) { wb.undo(); }
    assert.equal(wb.doc.root[0].props.text, 'v0', '连续 undo 到底停在最早可回退版本 v0');
    assert.equal(wb.canUndo, false);
});

test('撤销到栈底后不可继续回退；redo 栈空时 redo 为 no-op', () => {
    const wb = editor(loadState());
    wb.meta = { pageId: 'p1' };

    change(wb, '改一');
    wb.undo();
    assert.equal(wb.doc.root[0].props.text, '原文', '唯一一次变更可撤销回原文');
    assert.equal(wb.canUndo, false, '撤销到栈底后不可继续撤销');

    wb.redo();
    assert.equal(wb.doc.root[0].props.text, '改一', 'redo 恢复到改一');
    wb.redo();                            // redo 栈已空
    assert.equal(wb.doc.root[0].props.text, '改一', '空栈 redo 不应变化');
});
