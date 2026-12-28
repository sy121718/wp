const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE ||
    path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

test('销售占比取自服务，批次确认拒绝手工改动、缺货、失败及迟到响应', async t => {
    const browser = await puppeteer.launch({ headless: true, executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome' });
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(4000);
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    await page.setContent(`<div data-wb-donut><svg class="wb-donut-svg"></svg>
        <span class="wb-donut-center-val">100</span>
        <span data-donut-item data-share-pct="37.53" data-label="销售"></span></div>
        <form data-outbound-ship-form data-msg-plan="预填" data-msg-manual="手动"
            data-msg-failed="失败" data-msg-low="不足" data-msg-short="可用 {available}，缺口 {shortfall}" data-msg-done="确认">
        <button type="button" data-outbound-fifo-confirm></button><span data-outbound-fifo-status hidden></span>
        <table><tr data-outbound-item-id="1" data-sku-code="A"><td>
            <input type="number" name="itemShipQty" value="3">
            <select name="itemWarehouse"><option value="W">W</option></select>
            <input data-outbound-batch-input type="hidden">
            <span data-outbound-batch-summary></span><span data-outbound-batch-warn></span><div data-outbound-batch-list></div>
        </td></tr></table></form>`);
    await page.evaluate(() => {
        window.WBUI = {
            register: fn => fn(document),
            registerControl: (selector, name, fn) => fn(document.querySelector(selector), new AbortController().signal),
            markOnce: () => true,
            eachInScope: (root, selector, fn) => root.querySelectorAll(selector).forEach(fn),
        };
        window.mode = 'ok';
        window.fetch = async () => {
            if (window.mode === 'failed') throw new Error('network');
            if (window.mode === 'invalid') return Response.json({code:200, data:{}});
            if (window.mode === 'slow') await new Promise(resolve => { window.release = resolve; });
            return Response.json({code:200, data:{
                batches:[{id:'a', batchNo:'A1', remainingQuantity:window.mode === 'low' ? 2 : 150, baseUnitCost:1}],
                totalAvailable:window.mode === 'low' ? 2 : 150, shortfall:window.mode === 'low' ? 1 : 0,
                hasEnough:window.mode !== 'low', picks:[{batchId:'a',quantity:window.mode === 'low' ? 2 : 3}],
            }});
        };
    });
    await page.addScriptTag({path:path.resolve(__dirname,'../../../../../pkg/view/ui/assets/js/ui/micro_charts.js')});
    await page.$eval('.wb-donut-seg', el => el.focus());
    assert.equal(await page.$eval('.wb-donut-center-val', el => el.textContent), '37.5%');
    await page.addScriptTag({path:path.resolve(__dirname,'inventory_outbound_ship.js')});
    const read = () => page.evaluate(() => {
        const get = name => document.querySelector('[data-outbound-' + name + ']');
        return [get('batch-summary').textContent, get('batch-warn').textContent, !get('fifo-status').hidden, get('batch-input').value];
    });
    const confirm = mode => page.evaluate(async mode => {
        window.mode = mode;
        document.querySelector('[data-outbound-fifo-confirm]').click();
        await new Promise(resolve => setTimeout(resolve, 0));
    },mode);
    const picks = '[{"batchId":"a","quantity":3}]';
    await page.waitForSelector('[data-batch-pick-qty]');
    assert.deepEqual(await read(), ['预填','',false,picks]);
    await confirm('ok');
    assert.deepEqual(await read(), ['预填','',true,picks]);
    await page.$eval('[data-batch-pick-qty]', input => {
        input.value = '1e2';
        input.dispatchEvent(new Event('input',{bubbles:true}));
    });
    assert.deepEqual(await read(), ['手动','',false,'[{"batchId":"a","quantity":100}]']);
    await confirm('low');
    assert.deepEqual(await read(), ['可用 2，缺口 1', '不足', false, '']);
    for (const mode of ['invalid','failed']) {
        await confirm(mode);
        assert.deepEqual(await read(), ['', '失败', false, '']);
    }
    await confirm('slow');
    await confirm('failed');
    await page.evaluate(async () => { window.release(); await new Promise(resolve => setTimeout(resolve,0)); });
    assert.deepEqual(await read(), ['', '失败', false, '']);
    assert.deepEqual(errors, []);
});
