const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { registerHooks } = require('node:module');
registerHooks({
  resolve(specifier, context, next) {
    if (specifier.endsWith('.js') && context.parentURL?.includes('/src/js/')) {
      const url = new URL(specifier, context.parentURL);
      const ts = url.pathname.slice(0, -3) + '.ts';
      if (fs.existsSync(ts)) return next(new URL('file://' + ts).href, context);
    }
    return next(specifier, context);
  },
});

function makeEl(tag) {
  return {
    tagName: String(tag).toUpperCase(),
    children: [], listeners: {}, className: '', value: '', textContent: '', placeholder: '', type: '', title: '',
    appendChild(child) { this.children.push(child); return child; },
    addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); },
    fire(type) { for (const fn of this.listeners[type] || []) fn({ target: this }); },
    querySelectorAll() { return []; },
  };
}
function findAll(el, pred, out = []) {
  if (pred(el)) out.push(el);
  for (const child of el.children || []) findAll(child, pred, out);
  return out;
}

test('navPanel 在副本上编辑并提交后触发快照与 dirty', async () => {
  const originalDocument = global.document;
  global.document = { querySelector() { return null; }, createElement: makeEl, getElementById() { return null; }, body: { append() {} } };
  try {
    const { navPanel } = await import('./src/js/editor/methods/controls/repeater.ts');
    const node = { id: 'nav-1', type: 'core.nav', props: { items: [{ label: '旧名', url: '/a' }] } };
    const wb = {
      selectedId: 'nav-1',
      doc: { root: [node] }, saveState: 'saved', undoStack: [], history: [],
      findNode(id) { return this.doc.root.find((n) => n.id === id) || null; },
      findParent() { return null; },
      snapshot() { this.undoStack.push(JSON.stringify(this.doc)); this.saveState = 'dirty'; },
      applyLinkedFields() { return false; },
      renderTree() {}, renderUI() {}, patchCanvas() {}, refreshCanvas() {}, refreshFieldHints() {}, syncInspector() {},
    };
    const panel = makeEl('div');
    navPanel({ self: wb, node, panel });

    const lab = findAll(panel, (el) => el.tagName === 'INPUT' && el.placeholder === '菜单文字')[0];
    assert.ok(lab, '应渲染菜单文字输入框');
    lab.value = '新名';
    lab.fire('change');

    assert.equal(node.props.items[0].label, '新名');
    assert.equal(wb.saveState, 'dirty', '修改导航菜单文字后必须标记 dirty');
    assert.ok(wb.undoStack.length >= 1, '修改导航菜单文字后 undoStack 必须增长');

    // E03: 切换选中对象后，旧面板迟到 change 事件不得修改原节点。
    wb.selectedId = 'other-node';
    const undoBefore = wb.undoStack.length;
    lab.value = '越界写入';
    lab.fire('change');
    assert.equal(node.props.items[0].label, '新名', '切换对象后旧事件不得修改旧节点');
    assert.equal(wb.undoStack.length, undoBefore, '切换对象后旧事件不得产生历史记录');
  } finally {
    if (originalDocument === undefined) delete global.document; else global.document = originalDocument;
  }
});
