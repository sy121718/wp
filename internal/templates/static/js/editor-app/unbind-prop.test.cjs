const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function stripModuleSyntax(src) {
    const exported = [];
    const body = src
        .replace(/\bimport\s*\{([\s\S]*?)\}\s*from\s*["'][^"']+["']\s*;?/g, function (_, bindings) {
            return bindings.split(',').map(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                return m ? 'var ' + m[2] + ' = typeof ' + m[1] + ' !== "undefined" ? ' + m[1] + ' : undefined;' : '';
            }).join('');
        })
        .replace(/\bexport\s*\{([\s\S]*?)\}\s*;?/g, function (_, list) {
            list.split(',').forEach(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                if (m) exported.push([m[2], m[1]]);
                else if (part.trim()) exported.push([part.trim(), part.trim()]);
            });
            return '';
        })
        .replace(/\bexport\s+(?=(?:async\s+)?(?:function|const|var|let|class)\b)/g, '');
    const assign = exported.map(function (pair) {
        return 'globalThis[' + JSON.stringify(pair[0]) + ']=' + pair[1] + ';';
    }).join('');
    return '(function(){\n' + body + '\n' + assign + '\n})();';
}


function loadUnbindBoundProp() {
  const source = stripModuleSyntax(
    fs.readFileSync(
      __dirname + '/../../../../../pkg/builder/editor/assets/js/editor/methods/controls/base.js',
      'utf8',
    ),
  );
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
