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

// 从生成按钮走实际委托、对话框、请求与回执。请求在测试修改清单后才返回。
async function generate(mode, patch = {}, beforeReply = () => {}) {
    let click, reply, save;
    class Element {}
    class HTMLDialogElement extends Element {
        showModal() { this.open = true; }
        close() { this.open = false; }
    }
    const dialog = new HTMLDialogElement();
    const box = {
        dataset: {}, isConnected: true,
        getAttribute: key => ({'data-product': 'p', 'data-project': 'pr', 'data-preview-url': '/preview'})[key],
        querySelectorAll: () => []
    };
    const trigger = Object.assign(new Element(), {
        hasAttribute: () => true,
        closest: selector => selector === '[data-variant-generate]' ? box : selector.includes('[data-generate-all]') ? trigger : null
    });
    const action = Object.assign(new Element(), {
        closest: selector => selector === '[data-gen-mode]' ? action : dialog,
        getAttribute: () => mode
    });
    function row(code, size) {
        const sku = {value: code}, price = {value: '13.50'};
        const attrs = {'data-option-values': JSON.stringify({size})};
        return {
            sku, price,
            getAttribute: name => attrs[name],
            setAttribute(name, value) { attrs[name] = value; },
            querySelector: selector => ({'[data-variant-sku]': sku, '[data-variant-price]': price, '[data-cell-spec]': {}})[selector],
            querySelectorAll: () => [sku, price],
            remove() { rows.splice(rows.indexOf(this), 1); }
        };
    }
    const rows = [row('edited', 's'), row('obsolete', 'l')];
    const originals = rows.slice();
    let changes = 0;
    const body = {
        appendChild: fragment => rows.push(...fragment.items), querySelector: () => null,
        dispatchEvent(event) {
            assert.equal(event.type, 'input');
            assert.equal(event.bubbles, true);
            changes++;
        }
    };
    const template = {content: {cloneNode() {
        const tr = row('', '');
        return {querySelector: () => tr};
    }}};
    const document = {
        addEventListener(name, fn) { if (name === 'click') click = fn; },
        querySelectorAll: selector => selector === '[data-variant-row]' ? rows : [],
        querySelector: selector => ({
            '[data-variant-list] > tbody': body, '[data-variant-gen-dialog]': dialog, '[data-variant-row-tpl]': template
        })[selector],
        createDocumentFragment: () => ({items: [], appendChild(fragment) { this.items.push(fragment.querySelector('tr')); }})
    };
    const window = {document, WBUI: {writeBase: {
        registerPayloadBuilder(name, fn) { save = fn; },
        readJSON: res => res.json()
    }}};
    function fetch(url, {body}) {
        assert.equal(url, '/preview');
        assert.equal(body.get('mode'), mode);
        assert.deepEqual(body.getAll('skuCode'), ['edited', 'obsolete']);
        assert.deepEqual(body.getAll('optionValues'), ['{"size":"s"}', '{"size":"l"}']);
        return new Promise(resolve => { reply = resolve; });
    }
    vm.runInNewContext(fs.readFileSync(__dirname + '/product_variant_write.js', 'utf8'), {
        window, Element, HTMLDialogElement, FormData, fetch, Event
    });
    click({target: trigger});
    assert.equal(dialog.open, true);
    click({target: action});
    beforeReply({rows, box, save, template});
    const data = {
        productId: 'p', mode, total: 2, skipped: 1, removeIndices: [1],
        rows: [{variantId: '', skuCode: 'new', optionValues: {size: 'm'}}], ...patch
    };
    reply({ok: true, status: 200, json: async () => ({code: 200, data})});
    await new Promise(setImmediate);
    assert.equal(box.dataset.genBusy, undefined);
    return {rows, originals, changes};
}

const resetPlan = {
    skipped: 0, removeIndices: [0, 1],
    rows: [{variantId: 'existing-s', skuCode: 'one', optionValues: {size: 's'}}, {variantId: '', skuCode: 'two', optionValues: {size: 'm'}}]
};

test('同步复用保留行的编辑值，追加不删行，重置整批替换', async () => {
    const {rows, originals, changes} = await generate('sync');
    assert.equal(changes, 1);
    assert.equal(rows[0], originals[0]);
    assert.equal(rows[0].price.value, '13.50');
    assert.deepEqual(rows.map(r => r.sku.value), ['edited', 'new']);
    const append = await generate('append', {removeIndices: []});
    assert.deepEqual(append.rows.map(r => r.sku.value), ['edited', 'obsolete', 'new']);
    const reset = await generate('reset', resetPlan);
    assert.equal(reset.rows[0].getAttribute('data-variant-id'), 'existing-s');
    assert.deepEqual(reset.rows.map(r => r.sku.value), ['one', 'two']);
});

test('无效重置回执、克隆失败和过期响应不清空原行', async () => {
    for (const patch of [
        {rows: [], total: 0}, {rows: [resetPlan.rows[0], null]}, {rows: [resetPlan.rows[0], {variantId: '', skuCode: 'x', optionValues: {}}]},
        {productId: 'other'}, {mode: 'sync'}, {removeIndices: [1, 1]}, {removeIndices: [0, 2]}
    ]) {
        const {rows, originals, changes} = await generate('reset', {...resetPlan, ...patch});
        assert.equal(changes, 0);
        assert.deepEqual(rows, originals);
    }
    for (const change of [
        ({rows}) => { rows[1].price.value = '29'; },
        ({rows}) => { rows[0].sku.value = 'late-edit'; },
        ({box}) => { box.isConnected = false; },
        ({save}) => save(),
        ({template}) => {
            const clone = template.content.cloneNode;
            let calls = 0;
            template.content.cloneNode = () => ++calls === 2 ? {querySelector: () => null} : clone();
        }
    ]) {
        const {rows, originals, changes} = await generate('reset', resetPlan, change);
        assert.equal(changes, 0);
        assert.deepEqual(rows, originals);
    }
});
