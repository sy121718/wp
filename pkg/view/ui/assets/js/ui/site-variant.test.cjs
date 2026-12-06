const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function loadSiteVariantHarness() {
  const listeners = {};
  class FakeClassList {
    constructor(set) { this.set = set; }
    toggle(name, force) {
      if (force === true) this.set.add(name);
      else if (force === false) this.set.delete(name);
      else if (this.set.has(name)) this.set.delete(name);
      else this.set.add(name);
    }
    contains(name) { return this.set.has(name); }
  }
  class FakeElement {
    constructor(attrs = {}, children = {}) {
      this.attrs = { ...attrs };
      this.children = children;
      this.classes = new Set();
      this.classList = new FakeClassList(this.classes);
      this.style = {
        display: '',
        removeProperty: (k) => { if (k === 'display') this.style.display = ''; },
      };
      this.textContent = '';
    }
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; }
    removeAttribute(k) { delete this.attrs[k]; }
    querySelector(sel) { return this.children[sel] || null; }
    querySelectorAll() { return []; }
    closest() { return null; }
  }
  class FakeImage extends FakeElement {
    constructor(attrs = {}) {
      super(attrs);
      this.src = attrs.src || '';
      this.alt = attrs.alt || '';
    }
  }

  const elements = [];
  const src = fs.readFileSync(path.join(__dirname, 'site-variant.js'), 'utf8');
  const win = {
    document: {
      addEventListener(type, fn) { listeners[type] = fn; },
      querySelectorAll(sel) { return sel === '[data-sky-variant-field]' ? elements : []; },
    },
  };
  const ctx = vm.createContext({
    window: win,
    HTMLElement: FakeElement,
    HTMLImageElement: FakeImage,
    Number,
    parseFloat,
  });
  vm.runInContext(src, ctx);
  return {
    FakeElement,
    FakeImage,
    register(el) { elements.push(el); return el; },
    emit(detail) { listeners['sky:variant-change']({ detail }); },
  };
}

test('site-variant 文本只更新 data-sky-variant-text 宿主，划线价低于或等于现价时隐藏，图片同步 alt', () => {
  const h = loadSiteVariantHarness();
  const innerSpan = new h.FakeElement();
  const badge = h.register(new h.FakeElement({
    'data-sky-variant-field': 'price',
    'data-sky-variant-before': '¥',
  }, { '[data-sky-variant-text]': innerSpan }));
  badge.textContent = '保留图标壳';

  const compareEl = h.register(new h.FakeElement({
    'data-sky-variant-field': 'comparePrice',
    'data-sky-variant-before': '原价 ¥',
  }));
  const img = h.register(new h.FakeImage({
    'data-sky-variant-field': 'image',
    srcset: '/old-2x.jpg 2x',
    sizes: '100vw',
    alt: '默认图',
  }));

  h.emit({
    price: '$20.00',
    priceRaw: '20.00',
    comparePrice: '$18.00',
    comparePriceRaw: '18.00',
    image: '/v2.jpg',
    imageAlt: '钛灰 256G',
  });
  assert.equal(innerSpan.textContent, '¥20.00');
  assert.equal(badge.textContent, '保留图标壳');
  assert.equal(compareEl.classList.contains('sky-hidden-empty'), true);
  assert.equal(compareEl.style.display, 'none');
  assert.equal(img.src, '/v2.jpg');
  assert.equal(img.alt, '钛灰 256G');
  assert.equal(img.getAttribute('srcset'), null);
  assert.equal(img.getAttribute('sizes'), null);

  h.emit({
    price: '$20.00',
    priceRaw: '20.00',
    comparePrice: '$25.00',
    comparePriceRaw: '25.00',
    image: '/v3.jpg',
    imageAlt: '月银 512G',
  });
  assert.equal(compareEl.classList.contains('sky-hidden-empty'), false);
  assert.equal(compareEl.textContent, '原价 ¥25.00');
  assert.equal(img.alt, '月银 512G');
});
