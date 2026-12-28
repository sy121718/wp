const test = require('node:test');
const assert = require('node:assert/strict');
const { nodesMethods } = require('./methods/nodes.js');

// moveNode/moveNodeOrder 的行为测试：树拖拽与画布内重排共用这一落地实现
// （tree.js 的 x-wb-node drop 与 shortcuts.js 的 wb-canvas-drop 都调它）。
// 钉住的判据：拒绝路径（自拖/拖入自身子树/空参）不产生快照；
// 成功路径先 snapshot 后变更；同父 before/after 的索引稳定性。
// 结构型对齐（tabs/accordion 的标签数组）依赖 catalog.alignFromChildren 的真实实现，
// 在组件契约测试里覆盖；这里钉的是 moveNode 对对齐入口的调用与否。

// 最小实例：直接复用真实编译产物 methods/nodes.js 与其依赖模块。
function editor() {
    const wb = Object.assign({
        doc: null, selectedId: '', device: 'desktop',
        undoStack: [], redoStack: [], renders: 0,
        snapshot() { this.undoStack.push(JSON.stringify(this.doc)); },
        renderTree() { this.renders++; },
        refreshCanvas() { this.renders++; },
        backupDoc() { this.backup = JSON.stringify(this.doc); },
        invalidateInspector() { this.invalidated = true; },
        syncInspector() {},
        renderUI() {},
        syncAlignFromChildren(parent, op) { this.aligns = this.aligns || []; this.aligns.push([parent.id, op.op, op.index, op.to]); },
        // findLocation 由 nodes.js 自带；containsNode/isInsideTarget/maxDepth 同。
    }, nodesMethods);
    return wb;
}

// 构造一棵三层的文档：
// root
//   ├─ sec-a（容器）
//   │    ├─ heading-a1
//   │    └─ box-a2（容器）
//   │         └─ text-a2x
//   ├─ sec-b（容器）
//   │    └─ heading-b1
//   └─ quote-c
function seed(wb) {
    wb.doc = {
        root: [
            { id: 'sec-a', type: 'core.container', children: [
                { id: 'heading-a1', type: 'core.heading' },
                { id: 'box-a2', type: 'core.container', children: [
                    { id: 'text-a2x', type: 'core.text' }
                ] }
            ] },
            { id: 'sec-b', type: 'core.container', children: [
                { id: 'heading-b1', type: 'core.heading' }
            ] },
            { id: 'quote-c', type: 'core.quote' }
        ]
    };
    wb.undoStack.length = 0; wb.renders = 0; wb.aligns = [];
}

test('同父 before：拖到兄弟前面，顺序与快照时序正确', () => {
    const wb = editor(); seed(wb);
    // quote-c 拖到 sec-a 之前：root 层级换位。
    wb.moveNode('quote-c', 'sec-a', 'before');
    assert.equal(wb.doc.root.map(n => n.id).join(','), 'quote-c,sec-a,sec-b', '应插到 sec-a 之前');
    assert.equal(wb.undoStack.length, 1, '成功移动应恰好入一份快照');
    assert.equal(JSON.parse(wb.undoStack[0]).root[0].id, 'sec-a', '快照存的是变更前状态');
    assert.equal(wb.selectedId, 'quote-c', '移动后选中跟随源节点');
});

test('同父 after：拖到兄弟后面，索引在摘除源后重算', () => {
    const wb = editor(); seed(wb);
    // sec-a 拖到 quote-c 之后：摘除 sec-a 后 quote-c 下标从 2 变 1，插在 2 即队尾。
    wb.moveNode('sec-a', 'quote-c', 'after');
    assert.equal(wb.doc.root.map(n => n.id).join(','), 'sec-b,quote-c,sec-a',
        '源摘除后目标索引前移应被重算，结果稳定');
});

test('inside：拖入容器末尾；拖进自己的子树被拒绝', () => {
    const wb = editor(); seed(wb);

    // sec-b 的 heading-b1 拖入 sec-a：跨父 inside。
    wb.moveNode('heading-b1', 'sec-a', 'inside');
    assert.equal(wb.doc.root[0].children.map(n => n.id).join(','),
        'heading-a1,box-a2,heading-b1', 'inside 应追加到目标 children 末尾');
    assert.equal(wb.doc.root[1].children.length, 0, '源父应收空');

    // 拒绝路径：把 sec-a 拖进它自己的后代 box-a2。
    seed(wb);
    wb.moveNode('sec-a', 'box-a2', 'inside');
    assert.equal(wb.doc.root[0].id, 'sec-a', '拖入自身子树不得变更');
    assert.equal(wb.undoStack.length, 0, '拒绝路径不应产生快照');
});

test('自拖与空参为 no-op：不快照不重绘', () => {
    const wb = editor(); seed(wb);

    wb.moveNode('sec-a', 'sec-a', 'inside');
    assert.equal(wb.undoStack.length, 0, '自拖不得入栈');

    wb.moveNode('', 'sec-a', 'after');
    wb.moveNode('sec-a', '', 'after');
    wb.moveNode('missing', 'sec-a', 'after');
    wb.moveNode('sec-a', 'missing', 'after');
    assert.equal(wb.undoStack.length, 0, '空参与查无节点均不得入栈');
    assert.deepEqual(wb.doc.root.map(n => n.id), ['sec-a', 'sec-b', 'quote-c'], '文档不得被破坏');
});

test('moveNodeOrder：同层上移下移；非结构型父不触发对齐数组', () => {
    const wb = editor(); seed(wb);

    // sec-a 内部：heading-a1 下移一位。core.container 非结构型（无 alignKey），
    // 对齐分支按实现返回 false 不写 props —— 这里钉住换位本身与入栈。
    wb.moveNodeOrder('heading-a1', 1);
    assert.equal(wb.doc.root[0].children.map(n => n.id).join(','),
        'box-a2,heading-a1', '下移一位应换位成功');
    assert.equal(wb.undoStack.length, 1, '重排应入栈');
    assert.equal(wb.backup, JSON.stringify(wb.doc), '重排后备份最新文档');
    assert.equal(wb.invalidated, true, "重排后检查器应失效");
    assert.equal(wb.doc.root[0].children[1].props, undefined,
        '非结构型父不应被对齐逻辑写入 props');

    // 边界：队首继续上移不得生效。
    seed(wb);
    wb.moveNodeOrder('sec-a', -1);
    assert.equal(wb.undoStack.length, 0, '越界移动不得入栈');
    assert.equal(wb.doc.root[0].id, 'sec-a', '越界移动不得变更文档');
});
