// 真实编辑器与独立四宿主夹具。拒绝、延迟响应用请求拦截，不访问业务库。
const assert = require('node:assert/strict');
const { launch } = require('./puppeteer.cjs');
const origin = process.env.GOWP_EDITOR_BASE_URL;
const targets = {
    page: '/api/page/draft/save', block: '/admin/blocks/save-content',
    template: '/api/contenttemplate/update', instance: '/workbench/instance/save',
};
const link = '.wb-exit';
const modal = '#wb-exit-dialog[open]';
const choice = value => modal + ' [value="' + value + '"]';

(async () => {
    const browser = await launch();
    const page = await browser.newPage();
    const writes = [], dialogs = [], errors = [];
    let intercept;
    page.setDefaultTimeout(6000);
    page.on('dialog', async dialog => { dialogs.push(dialog.type()); await dialog.dismiss(); });
    page.on('pageerror', err => errors.push(err.message));
    await page.setRequestInterception(true);
    page.on('request', req => {
        const path = new URL(req.url()).pathname;
        if (Object.values(targets).includes(path) || /^\/api\/page\/(build|publish)/.test(path)) {
            writes.push(path);
            if (intercept) return intercept(req);
        }
        req.continue();
    });
    async function open(mode, width = 1440) {
        if (page.url() === origin + "/admin") await page.waitForFunction(() => document.readyState === "complete");
        await page.setViewport({width, height:900});
        await page.goto(origin + '/' + mode);
        await page.waitForFunction(() => !!window.__wb?.doc);
        assert.equal(await page.$eval(link, a => a.pathname), '/admin');
        assert.ok(await page.$eval(link, a => a.offsetWidth >= 36 && a.querySelector('svg') && a.getAttribute('aria-label') === '返回管理后台'));
        assert.ok(!/go_wp/.test(await page.title()));
        writes.length = 0;
    }
    async function edit() {
        await page.evaluate(() => window.__wb.select('n1'));
        const input = '#inspector-panel [data-wb-path="text"]';
        await page.waitForSelector(input);
        await page.focus(input);
        await page.keyboard.type('改');
        await page.keyboard.press('Tab');
        await page.waitForFunction(() => window.__wb.saveState === 'dirty');
    }
    async function prompt() {
        await page.click(link);
        await page.waitForSelector(modal);
        assert.ok(await page.$eval(modal, d => d.scrollWidth <= d.clientWidth && d.offsetWidth <= innerWidth));
    }
    async function back(selector) {
        await Promise.all([page.waitForNavigation({waitUntil:'domcontentloaded'}), page.click(selector)]);
        assert.equal(page.url(), origin + '/admin');
        assert.equal(await page.title(), '后台首页');
    }
    try {
        await open('page', 375);
        await back(link);
        assert.deepEqual(writes, []);
        await open('page');
        await edit();
        await prompt();
        // 等过空闲自动保存期，退出决定不能被计时器抢先执行。
        await new Promise(resolve => setTimeout(resolve, 5200));
        await page.keyboard.press('Escape');
        await page.waitForFunction(() => !window.__wb._exitPending);
        assert.deepEqual(writes, []);
        assert.equal(await page.evaluate(() => window.__wb.saveState), 'dirty');
        await page.click('.wb-document-menu summary');
        await page.click('.wb-document-options [data-wb-exit]');
        await page.waitForSelector(modal);
        await page.click(choice('cancel'));
        await prompt();
        await back(choice('discard'));
        assert.deepEqual(writes, []);
        assert.deepEqual(dialogs, []);

        await open('page');
        await edit();
        intercept = req => req.respond({status:422, contentType:'application/json', body: JSON.stringify({code:422,message:'保存失败'})});
        await prompt();
        await page.click(choice('save'));
        await page.waitForFunction(() => window.__wb.saveState === 'error');
        assert.equal(page.url(), origin + '/page');
        assert.deepEqual(writes, [targets.page]);
        await page.evaluate(() => location.reload());
        await page.waitForFunction(() => !!window.__wb);
        assert.deepEqual(dialogs, ['beforeunload']);
        let release;
        intercept = req => { release = () => req.respond({status:200, contentType:'application/json', body:'{"code":200,"message":"","data":{"draftVersion":2}}'}); };
        await prompt();
        const started = page.waitForRequest(req => req.url() === origin + targets.page);
        await page.click(choice('save'));
        await started;
        await page.focus('#inspector-panel [data-wb-path="text"]');
        await page.keyboard.type('新');
        await page.keyboard.press('Tab');
        await release();
        await page.waitForFunction(() => !window.__wb.busy && window.__wb.saveState === 'dirty');
        assert.equal(page.url(), origin + '/page');
        await prompt();
        await back(choice('discard'));
        assert.deepEqual(writes, [targets.page, targets.page]);
        // 正在保存时再点两次返回，只接收已发送的请求，不重发、不弹两次、不走区块默认回跳。
        await open('block');
        await edit();
        intercept = req => { release = () => req.respond({status:200,contentType:'text/html',body:'<p role="status">已保存</p>'}); };
        const blockSaving = page.waitForRequest(req => req.url() === origin + targets.block);
        await page.click('#wb-save-draft');
        await blockSaving;
        await page.click(link);
        await page.click(link);
        const landed = page.waitForNavigation({waitUntil:'domcontentloaded'});
        await release();
        await landed;
        assert.equal(page.url(),origin+'/admin');
        assert.deepEqual(writes,[targets.block]);
        intercept = undefined;
        for (const [mode, path] of Object.entries(targets)) {
            await open(mode, mode === 'template' ? 768 : 1440);
            await edit();
            await prompt();
            await page.click(choice('save'));
            if (mode === 'page') {
                // 宿主桩第一次保存返回冲突。保留原业务确认并测试再次保存。
                await page.waitForSelector('dialog.wb-conflict-dialog[open]');
                await page.keyboard.press('Escape');
                await page.waitForFunction(() => !window.__wb.busy);
                await prompt();
                await back(choice('save'));
            } else if (mode === 'instance') {
                await page.waitForSelector('dialog.wb-confirm[open]');
                await back('.wb-confirm-ok');
            } else {
                await page.waitForFunction(() => location.pathname === '/admin');
            }
            assert.deepEqual(writes, mode === 'instance' || mode === 'page' ? [path,path] : [path], mode);
            assert.equal(page.url(), origin + '/admin');
        }
        assert.deepEqual(dialogs, ['beforeunload']);
        assert.deepEqual(errors, []);
        console.log('EDITOR-EXIT-OK');
    } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
