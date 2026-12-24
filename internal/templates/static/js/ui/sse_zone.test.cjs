const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// 声明式 SSE 实时区（T54-B）：验证与 pkg/realtime 的 SSE 帧契约对齐、写入策略、
// 进度帧处理与可见性生命周期。跑真实构建产物。
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');
const source = name => fs.readFileSync(path.join(UI_SRC, name + '.js'), 'utf8');

class HTMLElement {}

function element(attrs = {}) {
  const listeners = {};
  const node = {
    __proto__: HTMLElement.prototype,
    matches(selector) { return selector === '[data-sse-zone]' && this.hasAttribute('data-sse-zone'); },
    hidden: false,
    textContent: '',
    innerHTML: '',
    isConnected: true,
    dataset: {},
    style: {},
    childNodes: [],
    classList: { add() {}, remove() {}, toggle() { return false; }, contains() { return false; } },
    getAttribute(name) { return name in attrs ? String(attrs[name]) : null; },
    setAttribute(name, value) { attrs[name] = String(value); },
    removeAttribute(name) { delete attrs[name]; },
    hasAttribute(name) { return name in attrs; },
    addEventListener(type, fn) { (listeners[type] = listeners[type] || []).push(fn); },
    fire(type) { (listeners[type] || []).forEach(fn => fn({})); },
    appendChild(fragment) { this.childNodes.push(...fragment.childNodes); },
    get attributes() { return Object.entries(attrs).map(([name, value]) => ({ name, value })); },
    querySelector(sel) { return (this._queries && this._queries[sel]) || null; },
    querySelectorAll(sel) { return (this._queries && this._queries[sel]) || []; },
  };
  node._attrs = attrs;
  return node;
}

function sandbox(zones, registry = {}, parseFrame) {
  const made = [];
  class FakeEventSource {
    constructor(url) {
      this.url = url;
      this.readyState = 0;
      this.closed = false;
      this.handlers = {};
      made.push(this);
    }
    addEventListener(name, fn) { (this.handlers[name] = this.handlers[name] || []).push(fn); }
    close() { this.closed = true; this.readyState = 2; }
    open() { this.readyState = 1; if (this.onopen) { this.onopen(); } }
    emit(name, data) {
      const e = { data };
      if (name === 'message' && this.onmessage) { this.onmessage(e); }
      (this.handlers[name] || []).forEach(fn => fn(e));
    }
    fail(state) { this.readyState = state; if (this.onerror) { this.onerror(); } }
  }
  const documentStub = {
    hidden: false,
    createElement(tag) {
      assert.equal(tag, 'template');
      return {
        set innerHTML(raw) {
          // 夹具只给出浏览器解析该帧的节点。选择器、过滤和插入都由真实控件执行。
          const childNodes = parseFrame(raw);
          for (const node of childNodes) {
            node.remove = () => childNodes.splice(childNodes.indexOf(node), 1);
          }
          this.content = {
            childNodes,
            querySelectorAll(selector) {
              const tags = selector.split(',').map(s => s.trim());
              return childNodes.filter(node => selector === '*' || tags.includes(node.localName));
            },
          };
        },
      };
    },
    querySelector(sel) { return registry[sel] || null; },
    querySelectorAll() { return zones; },
    addEventListener(type, fn) { documentStub['on' + type] = fn; },
  };
  const context = vm.createContext({
    window: { addEventListener() {} },
    Element: HTMLElement, HTMLElement, AbortController, CustomEvent,
    document: documentStub,
    EventSource: FakeEventSource,
    JSON,
    console,
  });
  vm.runInContext(source('_util'), context);
  vm.runInContext(source('sse_zone'), context);
  const ui = context.window.WBUI;
  return { ui, made, documentStub, registry, run: root => assert.equal(ui.scan(root).length, 0) };
}

test('缺省以 message 事件写 textContent，并按连接状态标记', () => {
  const zone = element({ 'data-sse-zone': '/admin/ai/jobs/sse?channel=c1' });
  const s = sandbox([zone]);
  s.run({ querySelectorAll: () => [zone] });

  assert.equal(s.made.length, 1);
  assert.equal(s.made[0].url, '/admin/ai/jobs/sse?channel=c1');
  assert.equal(zone.getAttribute('data-sse-state'), 'connecting');

  s.made[0].open();
  assert.equal(zone.getAttribute('data-sse-state'), 'live');
  s.made[0].emit('message', '第一行');
  assert.equal(zone.textContent, '第一行');
});

test('html + append 只追加片段，不重排已有内容', () => {
  const target = element();
  const zone = element({
    'data-sse-zone': '/sse',
    'data-sse-mode': 'html',
    'data-sse-insert': 'append',
    'data-sse-target': '#log',
  });
  const first = { localName: 'p', textContent: '第一行' };
  target.childNodes.push(first);
  const frame = '<p>第二行</p>';
  const unsafe = '<script>bad()</script><a href="javascript:bad()" onclick="bad()" title="链接">详情</a>';
  const s = sandbox([zone], { '#log': target }, raw => {
    if (raw === frame) return [{ localName: 'p', textContent: '第二行', attributes: [] }];
    assert.equal(raw, unsafe);
    return [{ localName: 'script' }, Object.assign(element({ href: 'javascript:bad()', onclick: 'bad()', title: '链接' }),
      { localName: 'a', textContent: '详情' })];
  });
  s.run({ querySelectorAll: () => [zone] });

  s.made[0].emit('message', frame);
  assert.equal(target.childNodes[0], first);
  assert.deepEqual(target.childNodes.map(n => [n.localName, n.textContent]), [['p', '第一行'], ['p', '第二行']]);
  assert.equal(target.textContent, '', 'html 模式不应写 textContent');

  s.made[0].emit('message', unsafe);
  assert.deepEqual(target.childNodes.map(n => n.localName), ['p', 'p', 'a']);
  assert.deepEqual(target.childNodes[2].attributes, [{ name: 'title', value: '链接' }]);
});

test('进度帧更新 aria-valuenow 与填充宽度，不再写入目标', () => {
  const fill = element();
  const label = element();
  const bar = element({ 'data-sse-progress': '' });
  bar._queries = { '[data-sse-progress-fill]': fill, '[data-sse-progress-label]': label };
  const zone = element({ 'data-sse-zone': '/sse', 'data-sse-event': 'progress' });
  zone._queries = { '[data-sse-progress]': bar };
  const s = sandbox([zone]);
  s.run({ querySelectorAll: () => [zone] });

  s.made[0].emit('progress', JSON.stringify({ percent: 42, label: '已处理 42/100' }));
  assert.equal(bar.getAttribute('aria-valuenow'), '42');
  assert.equal(fill.style.width, '42%');
  assert.equal(label.textContent, '已处理 42/100');
  assert.equal(zone.textContent, '', '进度帧不应污染实时区文本');
});

test('非法进度帧与超范围值被夹紧，不抛错', () => {
  const fill = element();
  const bar = element({ 'data-sse-progress': '' });
  bar._queries = { '[data-sse-progress-fill]': fill };
  const zone = element({ 'data-sse-zone': '/sse' });
  zone._queries = { '[data-sse-progress]': bar };
  const s = sandbox([zone]);
  s.run({ querySelectorAll: () => [zone] });

  s.made[0].emit('message', '不是 JSON');
  assert.equal(zone.textContent, '不是 JSON', '解析失败时退回普通文本写入');
  s.made[0].emit('message', JSON.stringify({ percent: 150 }));
  assert.equal(bar.getAttribute('aria-valuenow'), '100');
  assert.equal(fill.style.width, '100%');
});

test('页面隐藏时断开、恢复可见时重连，重复扫描不叠连接', () => {
  const zone = element({ 'data-sse-zone': '/sse' });
  const s = sandbox([zone]);
  s.run({ querySelectorAll: () => [zone] });
  s.run({ querySelectorAll: () => [zone] });
  assert.equal(s.made.length, 1, '同一元素只应建立一条连接');

  s.documentStub.hidden = true;
  s.documentStub.onvisibilitychange();
  assert.equal(s.made[0].closed, true);
  assert.equal(zone.getAttribute('data-sse-state'), 'closed');

  s.documentStub.hidden = false;
  s.documentStub.onvisibilitychange();
  assert.equal(s.made.length, 2);
  assert.equal(zone.getAttribute('data-sse-state'), 'connecting');
});

test('错误状态区分重连与关闭', () => {
  const zone = element({ 'data-sse-zone': '/sse' });
  const s = sandbox([zone]);
  s.run({ querySelectorAll: () => [zone] });

  s.made[0].fail(0);
  assert.equal(zone.getAttribute('data-sse-state'), 'retry');
  s.made[0].fail(2);
  assert.equal(zone.getAttribute('data-sse-state'), 'closed');
});

test('动态插入的实时区根节点随挂载建立连接，卸载后拒收旧连接的迟到帧', () => {
  const zone = element({ 'data-sse-zone': '/sse' });
  const s = sandbox([zone]);
  s.run(zone);
  assert.equal(s.made.length, 1);
  s.ui.dispose(zone);
  assert.equal(s.made[0].closed, true);
  s.run(zone);
  assert.equal(s.made.length, 2);
  s.made[1].open();
  s.made[1].emit('message', '最新');
  s.made[0].emit('message', '过期');
  s.made[0].fail(2);
  assert.equal(zone.textContent, '最新');
  assert.equal(zone.getAttribute('data-sse-state'), 'live');
});
