const test = require('node:test');
const assert = require('node:assert/strict');
const { wbText, wbFormat, resetWbI18n } = require('./src/js/editor/i18n.ts');

test.afterEach(() => {
  delete global.document;
  resetWbI18n();
});

test('只读取模板 content，命中保留参数，缺词回落调用处，切换语种时清缓存', () => {
  let value = '保存版本 {version}';
  let reads = 0;
  global.document = {
    querySelector(selector) {
      reads++;
      assert.equal(selector, '#wb-editor-texts');
      return { content: { querySelectorAll: () => [
        { dataset: { wbText: 'wbSavedVer' }, textContent: value },
        { dataset: { wbText: 'wbCat001' }, textContent: 'wbCat001' },
      ] } };
    },
  };
  assert.equal(wbFormat(wbText('wbSavedVer', ''), { version: 7 }), '保存版本 7');
  assert.equal(wbText('wbCat001', '分类'), '分类');
  assert.equal(wbText('unknown', '兜底'), '兜底');
  assert.equal(reads, 1);
  value = 'Saved {version}';
  resetWbI18n();
  assert.equal(wbFormat(wbText('wbSavedVer', ''), { version: 8 }), 'Saved 8');
});

test('没有模板宿主时保留调用处兜底', () => {
  assert.equal(wbText('wbCat001', '分类'), '分类');
});
