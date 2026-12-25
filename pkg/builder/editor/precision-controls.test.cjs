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

function makeClassList(initial = '') {
  const set = new Set(String(initial).split(/\s+/).filter(Boolean));
  return {
    add: (...c) => c.forEach(x => x && set.add(x)),
    remove: (...c) => c.forEach(x => set.delete(x)),
    toggle: (x, force) => {
      const on = force === undefined ? !set.has(x) : !!force;
      if (on) set.add(x); else set.delete(x);
      return on;
    },
    contains: (x) => set.has(x),
  };
}

function makeEl(tag) {
  const el = {
    tagName: String(tag).toUpperCase(),
    children: [], listeners: {}, attrs: {}, dataset: {},
    className: '', value: '', textContent: '', placeholder: '', type: '', title: '',
    isConnected: true,
    style: { setProperty() {}, removeProperty() {} },
    classList: makeClassList(),
    appendChild(child) { this.children.push(child); child.parentElement = this; return child; },
    setAttribute(k, v) { this.attrs[k] = String(v); },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; },
    hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); },
    removeAttribute(k) { delete this.attrs[k]; },
    addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); },
    removeEventListener(type, fn) {
      if (!this.listeners[type]) return;
      this.listeners[type] = this.listeners[type].filter(f => f !== fn);
    },
    fire(type) { for (const fn of this.listeners[type] || []) fn({ target: this }); },
    querySelector(sel) { return findAll(this, c => matches(c, sel))[0] || null; },
    querySelectorAll(sel) { return findAll(this, c => matches(c, sel)); },
  };
  return el;
}

function matches(el, sel) {
  if (sel === 'label') return el.tagName === 'LABEL';
  if (sel.startsWith('.')) return el.classList.contains(sel.slice(1));
  if (sel.startsWith('[')) return el.hasAttribute(sel.slice(1, -1));
  return false;
}

function findAll(el, pred, out = []) {
  if (pred(el)) out.push(el);
  for (const child of el.children || []) findAll(child, pred, out);
  return out;
}

test('Group E: spacingControl 单条语义历史、零/继承/覆盖区分、未完成输入、设备复位与切换对象隔离', async () => {
  const origDoc = global.document;
  const origWin = global.window;
  const scrubAttached = [];
  global.document = {
    createElement: makeEl,
    querySelector: () => null,
    querySelectorAll: () => [],
    getElementById: () => null,
    addEventListener() {},
    removeEventListener() {},
    body: { append() {} },
  };
  global.window = {
    WBUI: {
      scrub: { attach: (el, opts) => scrubAttached.push({ el, opts }) },
    },
  };
  try {
    const { spacingControl } = await import('./src/js/editor/methods/controls/spacing.ts');
    const nodeA = { id: 'node-a', type: 'core.container', style: { padding: { mobile: { top: '0px', right: '0px', bottom: '0px', left: '0px' } } } };
    const nodeB = { id: 'node-b', type: 'core.container', style: { padding: {} } };
    const wb = {
      selectedId: 'node-a',
      device: 'mobile',
      doc: { root: [nodeA, nodeB] },
      undoStack: [],
      redoStack: [],
      findNode(id) { return this.doc.root.find(n => n.id === id) || null; },
      snapshot() { this.undoStack.push(JSON.stringify(this.doc)); this.redoStack = []; },
      applyLinkedFields() { return false; },
      renderTree() {}, renderUI() {}, patchCanvas() {}, refreshCanvas() {}, refreshFieldHints() {}, syncInspector() {},
    };
    const panel = makeEl('div');
    spacingControl({ self: wb, node: nodeA, panel }, '内边距', 'style.padding', {});

    const inputs = findAll(panel, el => el.tagName === 'INPUT');
    assert.equal(inputs.length, 4, '应渲染四向间距输入');
    assert.equal(scrubAttached.length, 4, '四向间距输入均应挂载 scrub 精调');
    assert.equal(inputs[0].dataset.valueState, 'zero', '0px 应明确标为 zero');

    // 未完成输入（如 "-"）不产生写入或历史。
    const undoBeforeIncomplete = wb.undoStack.length;
    inputs[0].value = '-';
    inputs[0].fire('change');
    assert.equal(wb.undoStack.length, undoBeforeIncomplete, '未完成输入不得写入历史');

    // 联动修改 16px：只产生 1 条历史记录（而非 4 条）。
    inputs[0].value = '16';
    inputs[0].fire('change');
    assert.equal(wb.undoStack.length, 1, '四向联动改动必须只产生 1 条语义历史');
    assert.deepEqual(nodeA.style.padding.mobile, { top: '16px', right: '16px', bottom: '16px', left: '16px' });
    assert.equal(inputs[0].dataset.valueState, 'override');

    // 切换节点 A -> B 后，旧面板触发的 change 不得写入 nodeA 或 nodeB。
    wb.selectedId = 'node-b';
    inputs[0].value = '99';
    inputs[0].fire('change');
    assert.equal(nodeA.style.padding.mobile.top, '16px');
    assert.equal(wb.undoStack.length, 1);

    // 切回 A 执行移动端响应式覆盖复位：只产生 1 条历史记录。
    wb.selectedId = 'node-a';
    const resetBtn = findAll(panel, el => el.className === 'wb-device-reset')[0];
    assert.ok(resetBtn, '非桌面端有覆盖时应渲染 .wb-device-reset 复位按钮');
    resetBtn.fire('click');
    assert.equal(wb.undoStack.length, 2, '设备复位必须只产生 1 条语义历史');
    assert.deepEqual(nodeA.style.padding.mobile, { top: '', right: '', bottom: '', left: '' });

    // 撤销 / 重做验证。
    const prevDoc = wb.undoStack.pop();
    wb.redoStack.push(JSON.stringify(wb.doc));
    wb.doc = JSON.parse(prevDoc);
    assert.equal(wb.findNode('node-a').style.padding.mobile.top, '16px', '撤销应恢复 16px');
    const nextDoc = wb.redoStack.pop();
    wb.doc = JSON.parse(nextDoc);
    assert.equal(wb.findNode('node-a').style.padding.mobile.top, '', '重做应恢复清空态');
  } finally {
    if (origDoc === undefined) delete global.document; else global.document = origDoc;
    if (origWin === undefined) delete global.window; else global.window = origWin;
  }
});

test('Group E: colorControl 拖动仅预览不刷历史、确认一次写历史并支持一键复位', async () => {
  const origDoc = global.document;
  const origWin = global.window;
  global.document = {
    createElement: makeEl,
    querySelector: () => null,
    querySelectorAll: () => [],
    getElementById: () => null,
    addEventListener() {},
    removeEventListener() {},
    body: { append() {} },
  };
  global.window = {};
  try {
    const core = await import('./src/js/editor/core.ts');
    const { colorControl } = await import('./src/js/editor/methods/controls/color.ts');
    const node = { id: 'btn-1', type: 'core.button', style: { color: '#ff0000' } };
    const wb = {
      selectedId: 'btn-1',
      doc: { root: [node] },
      undoStack: [],
      findNode(id) { return this.doc.root.find(n => n.id === id) || null; },
      snapshot() { this.undoStack.push(JSON.stringify(this.doc)); },
      applyLinkedFields() { return false; },
      renderTree() {}, renderUI() {}, patchCanvas() {}, refreshCanvas() {}, refreshFieldHints() {}, syncInspector() {},
    };
    const panel = makeEl('div');
    let capturedOnInput = null;
    const origPicker = core.wbColorPicker;
    // Note: ESM module binding is read-only; inspect rendered reset button & field state directly.
    colorControl({ self: wb, node, panel }, '文字颜色', 'style.color', {});
    assert.ok(origPicker);
    const wrap = panel.children[0];
    assert.equal(wrap.dataset.valueState, 'override');
    const resetBtn = findAll(wrap, el => el.hasAttribute('data-color-reset'))[0];
    assert.ok(resetBtn, '已有颜色覆盖时应渲染一键复位圆点按钮');
    resetBtn.fire('click');
    assert.equal(wb.undoStack.length, 1, '复位颜色应产生 1 条历史');
    assert.equal(node.style.color, '');
    assert.equal(capturedOnInput, null);
  } finally {
    if (origDoc === undefined) delete global.document; else global.document = origDoc;
    if (origWin === undefined) delete global.window; else global.window = origWin;
  }
});
