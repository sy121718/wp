// 使用真实工作台控件，分别覆盖浏览器顶层浮层与不支持 Popover API 的降级路径。
const assert = require('node:assert/strict');
const { launch } = require('./puppeteer.cjs');

async function checkOverlay(browser, legacy) {
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.setViewport({ width: 375, height: 660 });
    if (legacy) await page.evaluateOnNewDocument(() => {
        delete HTMLElement.prototype.showPopover;
        delete HTMLElement.prototype.hidePopover;
    });
    await page.goto(process.env.GOWP_EDITOR_BASE_URL + '/page', { waitUntil: 'networkidle0' });
    await page.addStyleTag({content: '#scroller {position:fixed;top:130px;left:15px;width:145px;height:55px;overflow:auto;transform:translateZ(0);z-index:20}'});
    const menu = await page.evaluate(() => {
        const host = document.createElement('div');
        host.id = 'scroller';
        document.body.append(host);
        const choices = Array.from({length:12}, (_,i) => [String(i), 'Choice ' + i]);
        const control = WBUI.select.create(choices, '0', {searchable:false});
        host.append(control.root);
        return '#' + control.trigger.getAttribute('aria-controls');
    });
    const trigger = '#scroller .wbs-trigger';
    await page.click(trigger);
    assert.equal(await page.$eval(menu, el => el.matches(':popover-open')), !legacy);
    await page.click(menu + ' [data-index="4"]');
    assert.equal(await page.$eval('#scroller select', el => el.value), '4');
    const closed = () => page.waitForFunction(selector => {
        const el = document.querySelector(selector);
        return el.hidden && el.closest('#scroller') && document.activeElement.matches('#scroller .wbs-trigger');
    }, {}, menu);
    await closed();
    await page.click(trigger);
    await page.$eval(menu, el => { el.scrollTop = el.scrollHeight; });
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    assert.equal(await page.$eval(trigger, el => el.getAttribute('aria-expanded')), 'true');
    await page.keyboard.press('Escape');
    await closed();
    // 多选面板即使临时移出表单，勾选值仍参与原生提交，关闭后节点和 form 属性均归位。
    await page.evaluate(() => {
        const host = document.querySelector('#scroller');
        const form = document.createElement('form');
        form.innerHTML = `<div class="wbms" data-ui-multiselect data-wb-search="none">
            <button type="button" class="wbms-trigger"><span data-wbms-chips></span></button>
            <div class="wbms-panel" data-wbms-panel hidden>
                <label class="wbms-option" data-wbms-option>
                    <input type="checkbox" name="category" value="bike"><span class="wbms-option-label">自行车</span>
                </label>
            </div>
        </div>`;
        host.replaceChildren(form);
        WBUI.scan(form);
    });
    await page.click('#scroller .wbms-trigger');
    await page.click('[data-wbms-panel]:not([hidden]) [name="category"]');
    assert.equal(await page.$eval('#scroller form', form => new FormData(form).get('category')), 'bike');
    await page.keyboard.press('Escape');
    await page.waitForSelector('#scroller [data-wbms-panel][hidden] input:checked:not([form])');
    assert.equal(await page.$eval('#scroller form', form => form.id), '');
    await page.evaluate(() => {
        const dlg = document.createElement('dialog');
        dlg.id = 'overlay-test';
        dlg.textContent = '测试模态框';
        document.body.append(dlg);
        dlg.showModal();
        WBUI.toast('首条', {duration:0, dismissible:true});
    });
    await page.click('#overlay-test .wb-toast-x');
    await page.waitForSelector('#overlay-test .wb-toast', {hidden:true});
    await page.evaluate(() => {
        WBUI.toast('保留此条', {duration:0, dismissible:true});
        document.querySelector('#overlay-test').close();
    });
    await page.waitForSelector('body > .wb-toasts .wb-toast-x', {visible:true});
    assert.equal(await page.$eval('body > .wb-toasts .wb-toast-text', el => el.textContent), '保留此条');
    await page.click('body > .wb-toasts .wb-toast-x');
    await page.waitForSelector('.wb-toast', {hidden:true});
    assert.deepEqual(errors, []);
    await page.close();
}

(async () => {
    const browser = await launch();
    try {
        for (const legacy of [false, true]) await checkOverlay(browser, legacy);
    } finally {
        await browser.close();
    }
    console.log('EDITOR-OVERLAY-OK');
})().catch(error => { console.error(error); process.exitCode = 1; });
