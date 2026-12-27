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

let geometryInspector;
const originalDocument = global.document;
const originalDOMParser = global.DOMParser;
test.before(async () => {
  global.document = { querySelector() { return null; },
    getElementById() { return null; },
    body: { append() {} },
    createElement() {
      return { style: {}, setAttribute() {}, remove() {}, contentDocument: { fonts: { ready: Promise.resolve() }, images: [], querySelectorAll() { return []; }, documentElement: { clientHeight: 0 } } };
    },
  };
  global.DOMParser = class { parseFromString() { return { querySelectorAll() { return []; }, documentElement: { outerHTML: '<html></html>' } }; } };
  geometryInspector = await import('./src/js/editor/geometry-inspector.ts');
});
test.after(() => {
  if (originalDocument === undefined) delete global.document; else global.document = originalDocument;
  if (originalDOMParser === undefined) delete global.DOMParser; else global.DOMParser = originalDOMParser;
});

test('geometryField 只对真实几何/布局属性返回 true', () => {
  for (const path of [
    'props.text', 'props.value', 'props.bg', 'props.color', 'props.items',
    'props.advanced.backgroundColor.desktop', 'props.advanced.fontSize.desktop', 'name', 'locked',
  ]) {
    assert.equal(geometryInspector.geometryField(path), false, path);
  }
  for (const path of [
    'props.advanced.width', 'props.advanced.height', 'props.advanced.minWidth',
    'props.advanced.maxWidth', 'props.advanced.aspectRatio', 'props.advanced.position',
    'props.advanced.offsetX', 'props.advanced.offsetY', 'props.advanced.margin.desktop.top',
    'props.advanced.padding.mobile.left', 'props.advanced.display', 'props.advanced.grid.columns',
    'props.layout.flex.gap', 'props.layout.grid.rowGap', 'props.layout.grid.columnGap',
    'props.layout.grid.columns', 'props.rowGap', 'props.columnGap', 'hidden',
  ]) {
    assert.equal(geometryInspector.geometryField(path), true, path);
  }
});
