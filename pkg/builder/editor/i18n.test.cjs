const test = require('node:test');
const assert = require('node:assert/strict');
const i18n = require('./src/js/editor/i18n.ts');

function makeDocument({ metaText, templateTexts }) {
  const calls = [];
  const doc = {
    calls,
    getElementById(id) {
      calls.push(id);
      if (id === 'wb-meta') {
        return metaText === undefined ? null : { textContent: metaText };
      }
      if (id === 'wb-editor-texts') {
        if (!templateTexts) return null;
        return {
          querySelectorAll() {
            return Object.entries(templateTexts).map(([key, value]) => ({
              dataset: { wbText: key },
              textContent: value,
            }));
          },
        };
      }
      return null;
    },
  };
  return doc;
}

test.afterEach(() => {
  delete global.document;
  i18n.resetWbI18n();
});

test('合并后 meta 独有键、模板独有键与重叠键均可命中', () => {
  global.document = makeDocument({
    metaText: JSON.stringify({
      i18n: { metakey: 'Meta Only', sharedkey: '共享译文' },
    }),
    templateTexts: { tplkey: 'Template Only', sharedkey: '共享译文' },
  });
  i18n.resetWbI18n();

  assert.equal(i18n.wbText('metakey', 'fallback'), 'Meta Only');
  assert.equal(i18n.wbText('tplkey', 'fallback'), 'Template Only');
  assert.equal(i18n.wbText('sharedkey', 'fallback'), '共享译文');
  assert.equal(i18n.wbText('missingkey', '兜底'), '兜底');
});

test('模板词典为空时仍读取 meta.i18n', () => {
  global.document = makeDocument({
    metaText: JSON.stringify({ i18n: { metakey: 'Meta Only' } }),
    templateTexts: {},
  });
  i18n.resetWbI18n();

  assert.equal(i18n.wbText('metakey', 'fallback'), 'Meta Only');
});

test('仅有模板词典时仍可命中模板独有键', () => {
  global.document = makeDocument({
    metaText: JSON.stringify({ i18n: {} }),
    templateTexts: { tplkey: 'Template Only' },
  });
  i18n.resetWbI18n();

  assert.equal(i18n.wbText('tplkey', 'fallback'), 'Template Only');
});

test('合并词典只读一次 DOM，后续取词走缓存', () => {
  const doc = makeDocument({
    metaText: JSON.stringify({ i18n: { metakey: 'Meta Only' } }),
    templateTexts: { tplkey: 'Template Only' },
  });
  global.document = doc;
  i18n.resetWbI18n();

  assert.equal(i18n.wbText('metakey', 'fallback'), 'Meta Only');
  const readsAfterFirst = doc.calls.length;
  assert.ok(readsAfterFirst > 0);
  assert.equal(i18n.wbText('tplkey', 'fallback'), 'Template Only');
  assert.equal(i18n.wbText('metakey', 'fallback'), 'Meta Only');
  assert.equal(i18n.wbText('missingkey', '兜底'), '兜底');
  assert.equal(doc.calls.length, readsAfterFirst);
});

test('#wb-meta 解析失败时仍使用模板词典', () => {
  global.document = makeDocument({
    metaText: '{invalid',
    templateTexts: { tplkey: 'Template Only' },
  });
  i18n.resetWbI18n();

  assert.equal(i18n.wbText('tplkey', 'fallback'), 'Template Only');
});
