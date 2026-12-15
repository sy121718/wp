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


let geometryEpoch;
test.before(async () => { geometryEpoch = await import('./geometry-epoch.js'); });

// 锁定语义的行为测试：锁定后仍可选中（否则解锁入口自己就进不去），
// 但删除 / 拖放 / 样式套用 / 复制都要被拦住。
// 这组断言钉的是「锁定不能是单向死路」—— 它曾经拦掉 select()，
// 于是大纲树点不进去、检查器打不开，「解锁元素」按钮永远点不到。

function loadNodes() {
    const source = stripModuleSyntax(fs.readFileSync(__dirname + '/methods/nodes.js', 'utf8'));
    const ctx = vm.createContext({
        console, JSON,
        document: { getElementById() { return null; } },
        invalidateGeometry: geometryEpoch.invalidateGeometry,
        MAX_NEST_DEPTH: 8,
        alignKeyOf() { return ''; },
        alignFromChildren() { return null; },
    });
    // 同一 VM 加载真实取消/刷新实现，文档桩仅表示当前没有挂载画布。
    const canvas = stripModuleSyntax(fs.readFileSync(__dirname + '/geometry-canvas.js', 'utf8'));
    vm.runInContext(canvas, ctx, { filename: 'geometry-canvas.js' });
    vm.runInContext(source, ctx, { filename: 'methods/nodes.js' });
    return ctx.nodesMethods;
}

function editor() {
    const m = loadNodes();
    return Object.assign({
        doc: {
            root: [{
                id: 'sec', type: 'core.container', props: {}, children: [
                    { id: 'locked', type: 'core.heading', props: { text: '锁住的标题' }, locked: true, children: [] },
                    { id: 'free', type: 'core.heading', props: { text: '可动标题' }, children: [] },
                ],
            }],
        },
        selectedId: '', selectedSlot: null, renders: 0,
        snapshot() { this.snapshots = (this.snapshots || 0) + 1; },
        renderTree() { this.renders++; },
        refreshCanvas() { this.renders++; },
        syncInspector() { this.renders++; },
        renderUI() { this.renders++; },
        markTreeSelection() {},
        highlightInCanvas() {},
        showEdit() { this.edited = true; },
        syncAlignFromChildren() {},
    }, m);
}

test('锁定的节点仍可被选中（解锁入口必须可达）', () => {
    const wb = editor();
    wb.select('locked');
    assert.equal(wb.selectedId, 'locked');
    assert.equal(wb.edited, true, '点选锁定节点同样要打开编辑面板');
});

test('锁定节点不能上下移动，也不快照', () => {
    const wb = editor();
    wb.moveNodeOrder('locked', 1);
    assert.equal(wb.snapshots, undefined);
    const order = wb.doc.root[0].children.map(c => c.id);
    assert.deepEqual(order, ['locked', 'free']);
});

test('锁定节点不能作为拖放源，未锁定的照常移动', () => {
    const wb = editor();
    wb.moveNode('locked', 'free', 'after');
    assert.equal(wb.snapshots, undefined);
    assert.deepEqual(wb.doc.root[0].children.map(c => c.id), ['locked', 'free']);

    wb.moveNode('free', 'locked', 'before');
    assert.equal(wb.snapshots, 1);
    assert.deepEqual(wb.doc.root[0].children.map(c => c.id), ['free', 'locked']);
});
