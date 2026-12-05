/**
 * product_variant_write.js 的 builder 契约测试。
 *
 * 写基座调用 builder(form, submitter)。测试按同一签名提供表单，
 * 守住宿主字段和变体清单组装出的请求形状。
 * 组合是否合法由服务端判断。
 */
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function variantRow({ id, sku, optionValues }) {
    const attrs = {'data-variant-id': id, 'data-option-values': optionValues};
    return {
        getAttribute: name => attrs[name] ?? null,
        querySelector: selector => selector === '[data-variant-sku]' ? {value: sku ?? ''} : null
    };
}

function install({ rows = [], fields = {} } = {}) {
    const form = {fields};
    const document = {
        addEventListener() {},
        querySelectorAll: selector => selector === '[data-variant-row]' ? rows : []
    };
    let build;
    const window = {document, WBUI: {writeBase: {
        registerPayloadBuilder(name, fn) {
            assert.equal(name, 'product-variant-rows');
            build = fn;
        }
    }}};
    class FormDataStub {
        constructor(owner) {
            assert.equal(owner, form);
        }
        get(name) {
            return form.fields[name] ?? null;
        }
    }
    vm.runInNewContext(fs.readFileSync(__dirname + '/product_variant_write.js', 'utf8'), {window, FormData: FormDataStub});
    assert.ok(build, 'product-variant-rows 必须注册到写基座');
    return build(form, null);
}

function plain(value) {
    return JSON.parse(JSON.stringify(value));
}

test('空清单提交空数组而不是缺键', () => {
    const payload = install();
    assert.deepEqual(plain(payload.rows), []);
    assert.ok(Object.hasOwn(payload, 'rows'), 'rows 必须在载荷里：明确表示提交空清单');
});

test('一行一个对象，只带服务端认的三个键', () => {
    const payload = install({rows: [variantRow({id: 'v-1', sku: 'SKU-1', optionValues: '{"尺寸":"M"}'})]});
    assert.deepEqual(plain(payload.rows), [
        {variantId: 'v-1', skuCode: 'SKU-1', optionValues: {'尺寸': 'M'}}
    ]);
});

test('新行没有 variantId 时给空串而不是缺键', () => {
    const payload = install({rows: [variantRow({sku: 'NEW-1', optionValues: '{}'})]});
    assert.equal(payload.rows[0].variantId, '');
    assert.equal(payload.rows[0].skuCode, 'NEW-1');
});

test('optionValues 解析失败时退化成空对象，不把坏 JSON 发给服务端', () => {
    const payload = install({rows: [variantRow({id: 'v-1', sku: 'S', optionValues: '{坏掉了'})]});
    assert.deepEqual(plain(payload.rows[0].optionValues), {});
});

test('optionValues 缺省时是空对象', () => {
    const payload = install({rows: [variantRow({id: 'v-1', sku: 'S'})]});
    assert.deepEqual(plain(payload.rows[0].optionValues), {});
});

test('从宿主表单读取字符串 ID 并只提交请求字段', () => {
    const payload = install({fields: {projectId: 'p-1', productId: '42', title: '标题'}});
    assert.deepEqual(plain(payload), {projectId: 'p-1', productId: '42', rows: []});
});

test('多行顺序按 DOM 顺序，不去重不排序', () => {
    const payload = install({
        rows: [
            variantRow({id: 'b', sku: 'SKU-B', optionValues: '{}'}),
            variantRow({id: 'a', sku: 'SKU-A', optionValues: '{}'})
        ]
    });
    assert.deepEqual(plain(payload.rows.map((r) => r.variantId)), ['b', 'a']);
});
