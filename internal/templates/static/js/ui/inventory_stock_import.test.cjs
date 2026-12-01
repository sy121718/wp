/**
 * inventory_stock_import.js 的 builder 契约测试。
 *
 * 守的是「核对表 DOM → rows[]」这条组装路径的行边界正确性。
 * 曾经的实现用 fields.getAll('stockId')、getAll('skuCode')、getAll('createNew')
 * 三个独立游标去配对 targetQuantity —— 匹配行不输出 skuCode/createNew、
 * 未匹配行不输出 stockId，于是：
 *   1. 第 1 行未匹配 + 第 2 行已匹配时，第 2 行的 stockId 错配到第 1 行；
 *   2. 取消任意 createNew，后续行整体错位。
 * 本测试覆盖这两种混合顺序，确保行边界只认 <tr data-import-row>。
 *
 * 手法与 product_variant_write.test.cjs 一致：node:test + vm + 极简 DOM 桩。
 */
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const builders = {};

// —— 极简 DOM 桩：只实现 querySelectorAll / querySelector / checked / value ——
function input(value, checked) {
    return {value: value === undefined ? '' : value, checked: !!checked};
}

/**
 * importRow 造一行核对表。
 *
 * 结构与 inventory_stock_import_preview.html 对齐：
 *   - 匹配行：<input name="stockId"> + <input name="targetQuantity">
 *   - 未匹配行：<input name="skuCode"> + <input name="name">
 *               + <input type="checkbox" name="createNew"> + <input name="targetQuantity">
 */
function importRow({stockId, skuCode, name, target, createNew}) {
    const fields = {targetQuantity: input(String(target))};
    if (stockId !== undefined) {
        fields.stockId = input(stockId);
    } else {
        fields.skuCode = input(skuCode || '');
        fields.name = input(name || '');
        fields.createNew = input('1', createNew);
    }
    return {
        querySelector(sel) {
            const m = /^\[name="(.+)"\]$/.exec(sel);
            if (!m) { return null; }
            return fields[m[1]] === undefined ? null : fields[m[1]];
        }
    };
}

function install(rows) {
    const form = {
        querySelectorAll(sel) {
            return sel === '[data-import-row]' ? rows : [];
        },
        // remark 等标量字段仍走 FormData。
        _fields: {projectId: 'p-1', warehouseId: 'w-1', remark: '盘点'},
    };
    const FD = class {
        constructor() {}
        get(name) { return form._fields[name] === undefined ? null : form._fields[name]; }
    };
    const win = {
        FormData: FD,
        WBUI: {writeBase: {
            registerPayloadBuilder(name, fn) { builders[name] = fn; },
        }},
    };
    // 脚本用裸 FormData（浏览器全局），沙箱要同时提供顶层 FormData 与 window 上的。
    vm.runInNewContext(
        fs.readFileSync(__dirname + '/inventory_stock_import.js', 'utf8'),
        {window: win, FormData: FD}
    );
    return form;
}

function builder() {
    const fn = builders['inventory-stock-import'];
    assert.ok(fn, 'inventory-stock-import 必须注册到写基座（否则 rows 根本发不出去）');
    return fn;
}

function plain(value) {
    return JSON.parse(JSON.stringify(value));
}

test('空表提交空数组而不是缺键', () => {
    const form = install([]);
    const payload = builder()(form);
    assert.deepEqual(plain(payload.rows), []);
    assert.ok(Object.hasOwn(payload, 'rows'), 'rows 必须在载荷里');
});

test('单行匹配：只带 stockId 与目标量，不夹带 skuCode/createNew', () => {
    const form = install([importRow({stockId: 's-1', target: 8})]);
    const payload = builder()(form);
    assert.deepEqual(plain(payload.rows), [
        {stockId: 's-1', skuCode: '', name: '', targetQuantity: 8, createNew: false}
    ]);
});

test('单行未匹配且勾选新建：带 skuCode/name 与 createNew=true', () => {
    const form = install([importRow({skuCode: 'NEW-1', name: '红茶', target: 3, createNew: true})]);
    const payload = builder()(form);
    assert.deepEqual(plain(payload.rows), [
        {stockId: '', skuCode: 'NEW-1', name: '红茶', targetQuantity: 3, createNew: true}
    ]);
});

// 回归：第 1 行未匹配 + 第 2 行已匹配（旧游标实现会把第 2 行的 stockId 错配到第 1 行）。
test('混合顺序：未匹配行在前、匹配行在后不得错行', () => {
    const form = install([
        importRow({skuCode: 'GHOST-1', name: '没有这行', target: 5, createNew: true}),
        importRow({stockId: 's-2', target: 12}),
    ]);
    const payload = builder()(form);
    assert.deepEqual(plain(payload.rows), [
        {stockId: '', skuCode: 'GHOST-1', name: '没有这行', targetQuantity: 5, createNew: true},
        {stockId: 's-2', skuCode: '', name: '', targetQuantity: 12, createNew: false},
    ]);
});

// 回归：取消第 1 行 createNew，旧实现会让后续行整体错位。
test('混合顺序：取消首行 createNew 不影响后续行', () => {
    const form = install([
        importRow({skuCode: 'GHOST-1', name: 'A', target: 1, createNew: false}),
        importRow({stockId: 's-3', target: 6}),
        importRow({skuCode: 'NEW-3', name: 'C', target: 2, createNew: true}),
    ]);
    const payload = builder()(form);
    assert.deepEqual(plain(payload.rows), [
        {stockId: '', skuCode: 'GHOST-1', name: 'A', targetQuantity: 1, createNew: false},
        {stockId: 's-3', skuCode: '', name: '', targetQuantity: 6, createNew: false},
        {stockId: '', skuCode: 'NEW-3', name: 'C', targetQuantity: 2, createNew: true},
    ]);
});

test('目标量空或非法时落 0，不丢行', () => {
    const form = install([
        importRow({stockId: 's-1', target: ''}),
        importRow({stockId: 's-2', target: 'abc'}),
    ]);
    const payload = builder()(form);
    assert.equal(payload.rows.length, 2);
    assert.equal(payload.rows[0].targetQuantity, 0);
    assert.equal(payload.rows[1].targetQuantity, 0);
});

test('顶层字段（project/warehouse/remark）来自 FormData', () => {
    const form = install([]);
    const payload = builder()(form);
    assert.equal(payload.projectId, 'p-1');
    assert.equal(payload.warehouseId, 'w-1');
    assert.equal(payload.remark, '盘点');
});
