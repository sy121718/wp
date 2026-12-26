const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function collect(overrides = {}, images = [], specs = []) {
    let builder;
    const values = {
        id: ['9007199254740993'], projectId: ['project'], name: ['商品'], subtitle: [''],
        status: ['draft'], unit: ['件'], defaultImage: [''], brandId: [''], primaryCategoryId: [''],
        descriptionHtml: ['<p>真实富文本</p>'], sku: [''], slug: [''],
        attributeIds: [], categoryIds: [], tagIds: [], ...overrides
    };
    const numbers = Object.fromEntries(['defaultPrice', 'weight'].map(name => {
        const value = values[name]?.[0] ?? '';
        return [name, { value, valueAsNumber: value === '' ? NaN : Number(value), validationMessage: '数值无效' }];
    }));
    class FormData {
        get(name) { return values[name]?.[0] ?? null; }
        getAll(name) { return values[name] || []; }
    }
    const form = {
        elements: { namedItem: name => numbers[name] },
        querySelectorAll(selector) {
            if (selector === '[data-custom-specs-row]') {
                return specs.map(([name, value]) => ({
                    querySelector(key) {
                        if (key === '[data-custom-spec-name]') return { value: name };
                        assert.equal(key, '[data-custom-spec-value]');
                        return { value };
                    }
                }));
            }
            assert.equal(selector, '[data-media-gallery] [data-gallery-url]');
            return images.map(([url, alt]) => ({
                getAttribute(name) { assert.equal(name, 'data-gallery-url'); return url; },
                querySelector(name) { assert.equal(name, '[data-gallery-alt]'); return { value: alt }; }
            }));
        }
    };
    const document = Object.assign(new EventTarget(), {
        readyState: 'loading',
        querySelector(selector) {
            assert.equal(selector, '[data-custom-specs]');
            return null;
        }
    });
    vm.runInNewContext(fs.readFileSync(__dirname + '/product-edit.js', 'utf8'), {
        document, window: { document, WBUI: { registerControl() {}, writeBase: { registerPayloadBuilder(name, fn) {
            // 同一脚本还注册标签与批量改价的对象提供器；编辑用例只取自己的。
            if (name === 'product-edit') builder = fn;
        } } } }, FormData
    });
    document.readyState = 'interactive';
    document.dispatchEvent(new Event('DOMContentLoaded'));
    return JSON.parse(JSON.stringify(builder(form)));
}

test('主体对象保留字符串ID、真实富文本、空关联与全取消集合', () => {
    const p = collect();
    assert.equal(p.id, '9007199254740993');
    assert.deepEqual(p.description, { html: '<p>真实富文本</p>' });
    assert.deepEqual([p.attributeIds, p.categoryIds, p.tagIds, p.images, p.imageAlts], [[], [], [], [], []]);
    assert.equal(p.brandId, '');
    assert.equal(p.primaryCategoryId, '');
    assert.equal(p.clearDefaultPrice, true);
    assert.equal(p.clearWeight, true);
    for (const key of ['sku', 'slug', 'defaultPrice', 'weight', 'operatorId', 'metadata']) assert.equal(Object.hasOwn(p, key), false, key);
});

test('原生数值零不变成清空，非零值仅编码不做业务计算', () => {
    const p = collect({ defaultPrice: ['0'], weight: ['12.50'], sku: ['主体SKU'], slug: ['product-slug'] });
    assert.equal(p.defaultPrice, 0);
    assert.equal(p.weight, 12.5);
    assert.equal(p.sku, '主体SKU');
    assert.equal(p.slug, 'product-slug');
    assert.equal(Object.hasOwn(p, 'clearDefaultPrice'), false);
    assert.equal(Object.hasOwn(p, 'clearWeight'), false);
});

test('图片与空alt严格按当前图项位置对应，复选框保持多值', () => {
    const p = collect({ attributeIds: ['a', 'b'], categoryIds: ['c'], tagIds: ['t'] }, [['/one.png', ''], ['/two.png', '第二张']]);
    assert.deepEqual(p.images, ['/one.png', '/two.png']);
    assert.deepEqual(p.imageAlts, ['', '第二张']);
    assert.deepEqual(p.attributeIds, ['a', 'b']);
    assert.deepEqual(p.categoryIds, ['c']);
    assert.deepEqual(p.tagIds, ['t']);
});

test('无法编码的数值拒绝发送而不是JSON.stringify静默写为null', () => {
    assert.throws(() => collect({ defaultPrice: ['not-a-number'] }), /数值无效/);
});

test('规格过滤全空行，未展示站点控件与全部取消分别编码', () => {
    const absent = collect({ targetSiteIds: ['untrusted'] });
    assert.equal(Object.hasOwn(absent, 'targetSitesPresent'), false);
    assert.equal(Object.hasOwn(absent, 'targetSiteIds'), false);
    const enabled = collect({ targetSitesPresent: ['1'], targetSiteIds: [] }, [], [
        [' 材质 ', ' 棉 '], [' ', ''], ['尺寸', ''],
    ]);
    assert.deepEqual(enabled.customAttributes, [{ name: '材质', value: '棉' }, { name: '尺寸', value: '' }]);
    assert.equal(enabled.targetSitesPresent, '1');
    assert.deepEqual(enabled.targetSiteIds, []);
});

test('仓库 SKU 多组筛选相互隔离，重挂后点击行只选中一次且尊重禁用', async t => {
    const path = require('node:path');
    const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));
    const browser = await puppeteer.launch({ executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless: true });
    t.after(() => browser.close());
    const page = await browser.newPage();
    const group = id => `<div id="${id}" data-sku-picker data-filter-group>
        <input data-filter-input>
        <div data-sku-picker-row data-filter-text="X01 红色"><input type="radio" name="${id}"><span>红</span></div>
        <div data-sku-picker-row data-filter-text="X02 蓝色"><input type="radio" name="${id}" disabled><span>蓝</span></div>
    </div>`;
    await page.setContent(`<form data-write-builder="product-edit">${group('a')}${group('b')}
        <div data-filter-group id="empty"><input data-filter-input></div></form>`);
    const ui = path.join(__dirname, '../../../../../pkg/view/ui/assets/js/ui');
    for (const file of ['_util.js', 'request.js']) await page.addScriptTag({ path: path.join(ui, file) });
    for (const file of ['../admin.js', 'product-edit.js']) await page.addScriptTag({ path: path.join(__dirname, file) });
    await page.evaluate(() => {
        WBUI.scan(document);
        const box = document.querySelector('#a');
        WBUI.dispose(box);
        WBUI.scan(box);
        WBUI.scan(box);
        window.hits = 0;
        box.addEventListener('click', e => { if (e.target.type === 'radio') window.hits++; });
    });
    await page.type('#empty input', '无结果');
    await page.type('#a [data-filter-input]', '红 x01');
    assert.deepEqual(await page.$$eval('[data-filter-text]', rows => rows.map(row => row.hidden)), [false,true,false,false]);
    await page.click('#b [data-filter-text^="X02"] span');
    await page.click('#a span');
    assert.deepEqual(await page.evaluate(() => [window.hits, ...Array.from(document.querySelectorAll('input:checked'), el => el.name)]), [1,'a']);
});
