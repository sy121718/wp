const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// vm 沙箱没有浏览器全局。脚本用 instanceof 收窄输入框，浏览器里恒真；
// 桩必须是同名构造函数的实例，否则处理器一进来就 ReferenceError。
class HTMLInputElement {}
// 字数统计刷新靠派发 trix-change，沙箱里没有 CustomEvent 构造器。
class CustomEvent extends Event {
  constructor(type, init) { super(type, init); this.detail = init?.detail; }
}

function load(product, options = {}) {
  let init, loadedHTML;
  const dispatched = [];
  const source = product ? {textContent: JSON.stringify(product)} : null;
  const input = Object.assign(Object.create(HTMLInputElement.prototype), {id: 'rich-descriptionHtml-product', value: ''});
  const spec = {textContent: '', closest(selector) {
    assert.equal(selector, '[data-option-values]');
    return {dataset: {optionValues: JSON.stringify(options)}};
  }};
  const editor = Object.assign(new EventTarget(), {
    editor: {loadHTML: html => { loadedHTML = html; }},
  });
  editor.addEventListener('trix-change', event => {
    assert.equal(event.bubbles, true);
    dispatched.push(event.type);
  });
  const document = Object.assign(new EventTarget(), {
    getElementById: id => id === 'product-display-data' ? source : input,
    querySelector: selector => {
      assert.equal(selector, 'trix-editor[input="' + input.id + '"]');
      return editor;
    },
    querySelectorAll: selector => { assert.equal(selector, '[data-product-spec]'); return [spec]; },
  });
  const window = {document, WBUI: {register: callback => {init = callback;}, markOnce: () => true}};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, 'product-display.js'), 'utf8'), {window, HTMLInputElement, CustomEvent});
  init();
  return {api: window.WBProductDisplay, document, input, spec, loadedHTML, dispatched};
}

test('编辑页从原始描述对象恢复富文本并保留规格名称为纯文本', () => {
  const state = load({description: {html: '<p>原始描述</p>'},
    attributes: [{key: 'color', name: '颜色', values: [{key: 'red', label: '<红色>'}]}]}, {color: 'red'});
  assert.equal(state.input.value, '<p>原始描述</p>');
  assert.equal(state.loadedHTML, state.input.value);
  assert.equal(state.spec.textContent, '颜色 <红色>');
  assert.deepEqual(state.dispatched, ['trix-change']);
});

test('无描述和已删除属性值保留可编辑状态与可识别的规格键', () => {
  const state = load({description: null}, {size: 'XL', color: 'old'});
  assert.equal(state.input.value, '');
  assert.equal(state.loadedHTML, '');
  assert.equal(state.spec.textContent, 'color old · size XL');
  assert.equal(state.api.formatSpec({}, []), '—');
});

test('悬浮面板打开时更新规格文本并隐藏重复副标题', () => {
  const { document } = load(null);
  const sub = { textContent: '红色 / XL', hidden: false };
  const option = {
    textContent: '',
    getAttribute(key) {
      assert.equal(key, 'data-variant-opts');
      return JSON.stringify({ size: 'XL', color: '红色' });
    },
    parentElement: { querySelector: selector => selector === '.peek-sub' ? sub : null },
  };
  const panel = { querySelectorAll: selector => selector === '[data-variant-opts]' ? [option] : [] };
  document.dispatchEvent(new CustomEvent('wb:hover-open', { detail: { panel } }));
  assert.equal(option.textContent, '红色 / XL');
  assert.equal(sub.hidden, true);
});
