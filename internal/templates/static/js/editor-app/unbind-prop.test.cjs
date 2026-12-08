const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function loadUnbindBoundProp() {
  const source = fs
    .readFileSync(
      __dirname + '/../../../../../pkg/builder/editor/assets/js/editor/methods/controls/base.js',
      'utf8',
    )
    .replace(/\bimport\s*(?:\{[^}]*\}|\*\s*as\s+\w+|\w+(?:\s*,\s*\{[^}]*\})?)?\s*from\s*[\"'][^\"']+[\"']\s*;?/g, '')
    .replace(/\bexport\s+function\s+/g, 'function ')
    .replace(/\bexport\s*\{[\s\S]*?\}\s*;?/g, '');
  const context = vm.createContext({ console, Object, String });
  vm.runInContext(source + '\nglobalThis.__unbindBoundProp = unbindBoundProp;', context);
  return context.__unbindBoundProp;
}

test('unbindBoundProp 只剥离被覆盖的单个属性绑定，保留同节点其余绑定', () => {
  const unbindBoundProp = loadUnbindBoundProp();
  const node = {
    id: 'btn-1',
    type: 'core.button',
    props: { text: '买它', value: '/old' },
    bindings: {
      text: { field: 'product.name' },
      value: { field: 'product.url' },
    },
  };

  assert.equal(unbindBoundProp(node, 'props.text'), true);
  assert.deepEqual(node.bindings, { value: { field: 'product.url' } });

  // 再次修改无绑定的样式键不误删 value 绑定
  assert.equal(unbindBoundProp(node, 'props.style.color'), false);
  assert.deepEqual(node.bindings, { value: { field: 'product.url' } });

  // 修改整个 props 占位不误删所有绑定
  assert.equal(unbindBoundProp(node, 'props'), false);
  assert.deepEqual(node.bindings, { value: { field: 'product.url' } });

  // 删除最后一个绑定键后清空 bindings 属性
  assert.equal(unbindBoundProp(node, 'value'), true);
  assert.equal('bindings' in node, false);
});
