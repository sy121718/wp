const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');
const source = fs.readFileSync(path.join(__dirname, 'assets/enhance.js'), 'utf8');

test('生成资产可加载，空页面初始化不产生副作用', () => {
  let queried = '';
  const context = vm.createContext({ document: { querySelectorAll(selector) { queried = selector; return []; } } });
  new vm.Script(source).runInContext(context);
  assert.equal(typeof context.initImageCarousels, 'function');
  assert.equal(typeof context.initImageCarousel, 'function');
  context.initImageCarousels();
  assert.equal(queried, '[data-imgcarousel]');
});
