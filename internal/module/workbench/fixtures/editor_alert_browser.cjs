// 使用真实编辑器、跨源画布桥、三端几何校验与草稿接口。故障只注入本机夹具。
const assert = require('node:assert/strict');
const { launch } = require('./puppeteer.cjs');
const { canvasReady } = require('./canvas-frame.cjs');

(async () => {
    const browser = await launch();
    const page = await browser.newPage();
    page.setDefaultTimeout(8500);
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    let saveError = '', previewFailure = false;
    await page.setRequestInterception(true);
    page.on('request', r => {
        const path = new URL(r.url()).pathname;
        if (path === '/api/page/draft/save' && saveError)
            return r.respond({status:422, contentType:'application/json', body:JSON.stringify({ code:422, message:saveError })});
        if (path === '/workbench/preview' && previewFailure)
            return r.respond({status:503, contentType:'text/html', body:'internal diagnostic'});
        return r.continue();
    });
    const widthInput = '#inspector-panel input.wb-size-value[aria-label^="宽度"]';
    const width = async value => {
        await page.waitForSelector(widthInput, {visible:true});
        await page.click(widthInput, {clickCount:3});
        await page.keyboard.down('Control');
        await page.keyboard.press('a');
        await page.keyboard.up('Control');
        await page.keyboard.type(String(value));
        await page.keyboard.press('Tab');
    };
    const frameSize = () => page.$eval('#wb-canvas', f => [f.clientWidth, f.clientHeight]);
    const alert = async scope => {
        const selector = '#wb-alert[data-scope="' + scope + '"]:not([hidden]) [role=alert][aria-atomic=true]';
        await page.waitForSelector(selector, { visible:true });
        assert.equal((await page.$$('#wb-alert')).length, 1);
        return page.$eval(selector, e => e.innerText);
    };
    const clear = () => page.waitForSelector('#wb-alert[hidden]');
    const ready = () => page.waitForFunction(() => window.__wb?._canvasBridgeAlive && !window.__wb.busy &&
        !document.querySelector('#wb-canvas').dataset.geometryValidating);
    try {
        await page.setViewport({width:1366, height:852});
        await page.goto(process.env.GOWP_EDITOR_BASE_URL + '/geometry?case=fixed', { waitUntil:'networkidle0' });
        await ready();
        const frame = await canvasReady(page, '.sky-c-a');
        await frame.click('.sky-c-a');
        await page.click('[data-tab=layout]');
        await page.waitForSelector(widthInput);
        const initial = await frameSize();
        await clear();
        await page.evaluate(() => window.__wb.setNotice('普通提示'));
        const saved = page.waitForResponse(r => r.url().endsWith('/api/page/draft/save') && r.ok());
        await width(1900);
        assert.match(await alert('geometry'), /撤销.*超出.*画布/s);
        await saved;
        await page.waitForFunction(() => window.__wb.saveState === 'saved' && !window.__wb.notice);
        assert.match(await alert('geometry'), /减小尺寸/);
        assert.deepEqual(await frameSize(), initial);
        assert.equal(await page.evaluate(() => window.__wb.findNode('a').props.advanced.width.desktop), '180px');
        await width(165);
        await clear();
        await ready();
        assert.equal(await page.evaluate(() => window.__wb.findNode('a').props.advanced.width.desktop), '165px');
        await page.click('[data-theme-toggle]');
        await width(1800);
        await alert('geometry');
        await ready();
        assert.equal(await page.evaluate(() => window.__wb.findNode('a').props.advanced.width.desktop), '165px');
        assert.equal(await page.evaluate(() => window.__wb.saveDraft()), true);
        await alert('geometry');
        console.log('回退、自动保存、合法修正、深色再次回退通过');
        saveError = '请补齐商品信息。'.repeat(30) + '<b>SKU</b>' + 'A'.repeat(200);
        await page.focus(widthInput);
        assert.equal(await page.evaluate(() => window.__wb.saveDraft()), false);
        assert.match(await alert('save'), /<b>SKU<\/b>/);
        assert.equal(await page.evaluate(sel => document.activeElement === document.querySelector(sel), widthInput), true);
        assert.equal(await page.$('#wb-alert b'), null);
        for (const [width, height] of [[740,370], [375,705], [320,620]]) {
            await page.setViewport({width, height});
            await page.waitForNetworkIdle({idleTime:150});
            await alert('save');
            const visible = await page.evaluate(() => {
                const box = document.querySelector('#wb-alert'), reason = document.querySelector('#wb-alert-reason');
                const close = document.querySelector('#wb-alert-close'), r = close.getBoundingClientRect();
                const b = box.getBoundingClientRect();
                reason.scrollTop = reason.scrollHeight;
                return b.left >= 0 && b.right <= innerWidth && b.bottom <= innerHeight &&
                    reason.scrollTop > 0 && reason.scrollWidth <= reason.clientWidth + 1 &&
                    close.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
            });
            assert.ok(visible, '长提示能滚动，关闭始终可点击 ' + width);
        }
        await page.click('#wb-alert-close');
        await alert('geometry');
        await page.click('#wb-alert-close');
        await clear();
        console.log('长原因、焦点、不同错误独立关闭通过');
        saveError = '';
        await page.setViewport({width:1366, height:852});
        assert.equal(await page.evaluate(() => window.__wb.saveDraft()), true);
        await page.evaluate(() => window.__wb.toggleLocked('a'));
        await frame.waitForSelector('.sky-c-a[data-wb-locked=true]');
        await frame.click('.sky-c-a');
        assert.match(await alert('locked'), /解锁/);
        await page.evaluate(() => window.__wb.toggleLocked('a'));
        await clear();
        previewFailure = true;
        await page.evaluate(() => window.__wb.submitCanvas());
        assert.doesNotMatch(await alert('preview'), /internal diagnostic/);
        previewFailure = false;
        await page.evaluate(() => window.__wb.submitCanvas());
        await ready();
        await clear();
        assert.deepEqual(errors, []);
        console.log('EDITOR-ALERT-OK');
    } catch (e) {
        console.log('告警状态', await page.evaluate(() => ({
            alert:document.querySelector('#wb-alert')?.innerText,
            width:window.__wb?.findNode('a')?.props.advanced.width, state:window.__wb?.saveState,
            status:window.__wb?.notice, active:document.activeElement.className,
        })), errors);
        throw e;
    } finally {
        await browser.close();
    }
})().catch(e => { console.error(e); process.exitCode = 1; });
