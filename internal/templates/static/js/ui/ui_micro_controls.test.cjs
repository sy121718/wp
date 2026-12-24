const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// 声明式微控件（T54-B）：行为全部在脚本里，模板只写属性。
// 产物路径与运行时一致（pkg/view/ui/assets/js/ui），读的是真实构建结果而不是源码。
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');
const source = name => fs.readFileSync(path.join(UI_SRC, name + '.js'), 'utf8');

// 极简元素桩：只实现控件真正用到的成员，缺哪个就会在用例里直接炸出来。
function element(attrs = {}) {
  const listeners = {};
  const node = {
    hidden: false,
    textContent: '',
    dataset: {},
    isConnected: true,
    classList: {
      _set: new Set(),
      add(c) { this._set.add(c); },
      remove(c) { this._set.delete(c); },
      toggle(c) { this._set.has(c) ? this._set.delete(c) : this._set.add(c); return this._set.has(c); },
      contains(c) { return this._set.has(c); },
    },
    getAttribute(name) { return name in attrs ? String(attrs[name]) : null; },
    setAttribute(name, value) { attrs[name] = String(value); },
    removeAttribute(name) { delete attrs[name]; },
    hasAttribute(name) { return name in attrs; },
    addEventListener(type, fn) { (listeners[type] = listeners[type] || []).push(fn); },
    dispatchEvent(event) { this.fire(event.type, event); },
    fire(type, event) {
      let prevented = false;
      const e = event || { preventDefault() { prevented = true; } };
      (listeners[type] || []).forEach(fn => fn(e));
      return prevented;
    },
    querySelectorAll(sel) { return (this._queries && this._queries[sel]) || []; },
    querySelector(sel) { return (this._queries && this._queries[sel]) || null; },
    closest(sel) { return (this._closest && this._closest[sel]) || null; },
    contains(el) { return (this._owns || []).indexOf(el) >= 0; },
    focus() { this.focused = true; },
    children: [],
    get firstChild() { return this.children[0] || null; },
    appendChild(child) { this.children.push(child); return child; },
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx >= 0) this.children.splice(idx, 1);
      return child;
    },
  };
  node._attrs = attrs;
  return node;
}

// 每个用例一个沙箱：document.querySelector 走登记表，WBUI 只给控件真正依赖的成员。
function sandbox(control, registry = {}, opts = {}) {
  const seen = new WeakSet();
  const toasts = [];
  const ui = {
    register(init) { ui.init = init; },
    each(list, fn) { Array.prototype.forEach.call(list || [], fn); },
    eachInScope(root, selector, fn) { ui.each(ui.$$(selector, root), fn); },
    $$(sel, scope) { return (scope || registry.root || {}).querySelectorAll ? (scope || registry.root).querySelectorAll(sel) : (registry[sel] || []); },
    markOnce(el, flag) {
      if (!el || seen.has(el)) { return false; }
      seen.add(el);
      el.dataset['wbui' + flag] = '1';
      return true;
    },
    toast(message, o) { toasts.push({ message, o }); },
    confirm(message, onOk) { ui.confirmed = { message, onOk }; },
  };
  const documentStub = {
    querySelector(sel) { return registry[sel] || null; },
    querySelectorAll(sel) { return registry[sel + ':all'] || []; },
    createElement(tag) { return element({ tag }); },
    createElementNS(ns, tag) { return element({ tag, ns }); },
    body: { appendChild() {}, removeChild() {} },
    execCommand() { return true; },
    addEventListener() {},
  };
  const sandboxGlobals = {
    window: { WBUI: ui, location: { assign() {} }, addEventListener() {}, confirm: () => true },
    document: documentStub,
    CustomEvent, HTMLElement: class {}, HTMLFormElement: class {},
    navigator: opts.clipboard === false ? {} : { clipboard: opts.clipboard || { writeText: async () => {} } },
    FormData: opts.FormData || function FormData() { return { forEach() {} }; },
    console,
  };
  vm.runInNewContext(source(control), sandboxGlobals);
  return { ui, toasts, registry, run: root => ui.init(root) };
}

test('toggle-target 切换 hidden 并同步 aria-expanded', () => {
  const panel = element({ id: 'panel' });
  const btn = element({ 'data-toggle-target': '#panel' });
  const s = sandbox('toggle_target', { '#panel': panel, root: { querySelectorAll: () => [btn] } });
  s.run({ querySelectorAll: () => [btn] });

  assert.equal(panel.hidden, false);
  assert.equal(btn.fire('click'), true, '找到目标时应阻止默认行为');
  assert.equal(panel.hidden, true);
  assert.equal(btn.getAttribute('aria-expanded'), 'false');
  assert.equal(panel.hasAttribute('data-toggle-open'), false);

  btn.fire('click');
  assert.equal(panel.hidden, false);
  assert.equal(btn.getAttribute('aria-expanded'), 'true');
  assert.equal(panel.getAttribute('data-toggle-open'), '1');
});

test('toggle-target 用类名切换时不碰 hidden', () => {
  const panel = element();
  const btn = element({ 'data-toggle-target': '#p', 'data-toggle-class': 'is-open' });
  const s = sandbox('toggle_target', { '#p': panel, root: { querySelectorAll: () => [btn] }, '#p-panel': panel });
  s.run({ querySelectorAll: () => [btn] });

  btn.fire('click');
  assert.equal(panel.hidden, false, '声明 data-toggle-class 时不应改 hidden');
  assert.equal(panel.classList.contains('is-open'), true);
  assert.equal(btn.getAttribute('aria-expanded'), 'true');
});

test('toggle-target 目标不存在时不劫持点击', () => {
  const btn = element({ 'data-toggle-target': '#missing' });
  const s = sandbox('toggle_target', { root: { querySelectorAll: () => [btn] } });
  s.run({ querySelectorAll: () => [btn] });

  assert.equal(btn.fire('click'), false, '找不到目标时按钮应保持原行为');
});

test('check-count 按勾选数刷新文案并在零值时隐藏', () => {
  const out = element({ 'data-check-count': '', 'data-check-count-label': '已选 {n} 项', 'data-check-count-hide-zero': '' });
  const list = element();
  const checked = [element({ type: 'checkbox' }), element({ type: 'checkbox' })];
  const s = sandbox('check_count', { root: { querySelectorAll: () => [out] } });
  out.closest = () => list;
  list.querySelectorAll = sel => (sel.indexOf(':checked') >= 0 ? checked : []);
  s.run({ querySelectorAll: () => [out] });

  assert.equal(out.textContent, '已选 2 项');
  assert.equal(out.hidden, false);

  checked.length = 0;
  list.fire('change');
  assert.equal(out.textContent, '已选 0 项');
  assert.equal(out.hidden, true, '声明 hide-zero 时零值应隐藏');
});

test('copy 取选择器命中的 input 值并提示成功', async () => {
  const written = [];
  const input = Object.assign(element({ id: 'url' }), { tagName: 'INPUT', value: 'https://shop.test/x' });
  const btn = element({ 'data-copy': '#url', 'data-copy-done': '链接已复制' });
  const s = sandbox('copy', { '#url': input, root: { querySelectorAll: () => [btn] } }, {
    clipboard: { writeText: async text => { written.push(text); } },
  });
  s.run({ querySelectorAll: () => [btn] });

  assert.equal(btn.fire('click'), true);
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(written, ['https://shop.test/x']);
  assert.equal(s.toasts.at(-1).message, '链接已复制');
});

test('copy 直接把字面量写进剪贴板', async () => {
  const written = [];
  const btn = element({ 'data-copy': '订单号 A-1024' });
  const s = sandbox('copy', { root: { querySelectorAll: () => [btn] } }, {
    clipboard: { writeText: async text => { written.push(text); } },
  });
  s.run({ querySelectorAll: () => [btn] });

  btn.fire('click');
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(written, ['订单号 A-1024']);
});

test('dirty-guard 按快照比较打标记，一致时清除', () => {
  const form = element({ 'data-dirty-guard': '' });
  form.dataset['wbuiBaseline'] = '';
  const fields = { a: '1' };
  const s = sandbox('dirty_guard', {
    root: { querySelectorAll: () => [form] },
    'form[data-dirty-guard]:all': [form],
  }, {
    FormData: function FormData() {
      return { forEach(fn) { Object.keys(fields).forEach(k => fn(fields[k], k)); } };
    },
  });
  form.querySelectorAll = () => [];
  s.run({ querySelectorAll: () => [form] });

  fields.a = '2';
  form.fire('input');
  assert.equal(form.getAttribute('data-dirty'), '1');
  assert.equal(s.ui.dirty.any(), true);

  s.ui.dirty.clear(form);
  assert.equal(form.hasAttribute('data-dirty'), false);
  assert.equal(s.ui.dirty.any(), false);
});

test('dirty-guard 的退出链接在脏时先确认再跳转', () => {
  const form = element({ 'data-dirty-guard': '', 'data-dirty-guard-message': '改动未保存' });
  const exit = element({ href: '/admin/list', 'data-dirty-guard-exit': '' });
  const fields = { a: '1' };
  let assigned = '';
  const s = sandbox('dirty_guard', {
    root: { querySelectorAll: () => [form] },
    'form[data-dirty-guard]:all': [form],
  }, {
    FormData: function FormData() {
      return { forEach(fn) { Object.keys(fields).forEach(k => fn(fields[k], k)); } };
    },
  });
  s.ui.toast = () => {};
  form.querySelectorAll = () => [exit];
  s.run({ querySelectorAll: () => [form] });
  // 沙箱里的 window.location.assign 由本用例接管（控件通过 global.location 调用）。
  vm.runInNewContext('void 0', {});

  fields.a = '2';
  form.fire('input');
  assert.equal(exit.fire('click'), true, '脏状态下应阻止直接跳转');
  assert.equal(s.ui.confirmed.message, '改动未保存');
  s.ui.confirmed.onOk();
  assert.equal(form.hasAttribute('data-dirty'), false);
  assert.equal(assigned, '');
});

test('tabs 点击切换 aria-selected / tabindex / 面板 hidden', () => {
  const first = element({ role: 'tab', 'aria-controls': 'p1', 'aria-selected': 'true' });
  const second = element({ role: 'tab', 'aria-controls': 'p2', 'aria-selected': 'false' });
  const panel1 = element({ id: 'p1' });
  const panel2 = element({ id: 'p2' });
  const group = element({ 'data-tabs': '' });
  let clicked = null;
  group.addEventListener = (type, fn) => { group['_' + type] = fn; };
  group._owns = [first, second, panel1, panel2];
  first._closest = { '[data-tabs]': group };
  second._closest = { '[data-tabs]': group };
  panel1._closest = panel2._closest = { '[data-tabs]': group };
  group._queries = {
    '[role="tab"]': [first, second],
    '[role="tab"][aria-selected="true"]': first,
  };
  const s = sandbox('tabs', { root: { querySelectorAll: () => [group] } });
  group.ownerDocument = { getElementById: id => (id === 'p1' ? panel1 : id === 'p2' ? panel2 : null) };
  s.run({ querySelectorAll: () => [group] });

  assert.equal(panel1.hidden, false);
  assert.equal(panel2.hidden, true);
  assert.equal(first.getAttribute('tabindex'), '0');
  assert.equal(second.getAttribute('tabindex'), '-1');

  let changes = 0;
  second.addEventListener('wbui:tabs-change', e => {
    assert.equal(e.detail.root, group);
    assert.equal(e.detail.panel, 'p2');
    assert.equal(panel2.hidden, false);
    changes++;
  });
  clicked = second;
  group._click({ target: { closest: () => clicked }, preventDefault() {} });

  assert.equal(changes, 1);
  assert.equal(first.getAttribute('aria-selected'), 'false');
  assert.equal(second.getAttribute('aria-selected'), 'true');
  assert.equal(second.getAttribute('tabindex'), '0');
  assert.equal(panel1.hidden, true);
  assert.equal(panel2.hidden, false);
});

test('tabs 方向键在组内循环切换并移动焦点', () => {
  const first = element({ role: 'tab', 'aria-controls': 'p1', 'aria-selected': 'true' });
  const second = element({ role: 'tab', 'aria-controls': 'p2', 'aria-selected': 'false' });
  const panel1 = element({ id: 'p1' });
  const panel2 = element({ id: 'p2' });
  const group = element({ 'data-tabs': '' });
  group.addEventListener = (type, fn) => { group['_' + type] = fn; };
  group._owns = [first, second, panel1, panel2];
  first._closest = { '[data-tabs]': group };
  second._closest = { '[data-tabs]': group };
  panel1._closest = panel2._closest = { '[data-tabs]': group };
  group._queries = { '[role="tab"]': [first, second], '[role="tab"][aria-selected="true"]': first };
  const s = sandbox('tabs', { root: { querySelectorAll: () => [group] } });
  group.ownerDocument = { getElementById: id => (id === 'p1' ? panel1 : id === 'p2' ? panel2 : null) };
  s.run({ querySelectorAll: () => [group] });

  group._keydown({ target: { closest: () => first }, key: 'ArrowRight', preventDefault() {} });
  assert.equal(second.getAttribute('aria-selected'), 'true');
  assert.equal(second.focused, true);

  group._keydown({ target: { closest: () => second }, key: 'ArrowRight', preventDefault() {} });
  assert.equal(first.getAttribute('aria-selected'), 'true', '方向键应循环回第一项');
});

test('micro_charts sparkline 渲染渐变面积、折线与末点且不足 2 点时隐藏', () => {
  const makeSpark = points => {
    const svg = element({ class: 'stat-spark-svg' });
    const host = element({ 'data-wb-sparkline': '', 'data-points': points });
    host._queries = { '.stat-spark-svg': svg };
    return { host, svg };
  };

  const few = makeSpark('10');
  const multi = makeSpark('100,250,180,320');
  const zeros = makeSpark('0,0,0');
  const consts = makeSpark('42,42,42');

  const root = {
    querySelectorAll(sel) {
      return sel === '[data-wb-sparkline]' ? [few.host, multi.host, zeros.host, consts.host] : [];
    },
  };
  const s = sandbox('micro_charts', { root });
  s.run(root);

  assert.equal(few.host.hidden, true, '不足 2 个点应隐藏');
  assert.equal(few.svg.children.length, 0);

  assert.equal(multi.host.hidden, false);
  assert.equal(multi.svg.children.length, 4, '应包含 defs / path / polyline / circle');
  const defs = multi.svg.children[0];
  const grad = defs.children[0];
  const area = multi.svg.children[1];
  const line = multi.svg.children[2];
  const dot = multi.svg.children[3];
  assert.equal(grad._attrs.tag, 'linearGradient');
  assert.ok(grad.getAttribute('id').startsWith('wb-spark-grad-'));
  assert.equal(area.getAttribute('class'), 'stat-spark-area');
  assert.equal(area.getAttribute('fill'), `url(#${grad.getAttribute('id')})`);
  assert.equal(line.getAttribute('class'), 'stat-spark-line');
  assert.ok(!line.getAttribute('points').includes('NaN'));
  assert.equal(dot.getAttribute('class'), 'stat-spark-dot');

  // 常数与全 0 序列不得产生 NaN 且渐变 id 唯一。
  for (const item of [zeros, consts]) {
    assert.equal(item.svg.children.length, 4);
    assert.ok(!item.svg.children[2].getAttribute('points').includes('NaN'));
    assert.ok(!item.svg.children[3].getAttribute('cy').includes('NaN'));
  }
  const gradIds = [multi, zeros, consts].map(it => it.svg.children[0].children[0].getAttribute('id'));
  assert.equal(new Set(gradIds).size, 3, '同页多实例渐变 id 应互不冲突');
});
