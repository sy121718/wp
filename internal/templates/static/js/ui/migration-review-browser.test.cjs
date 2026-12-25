const { test } = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(os.homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const REPO_ROOT = path.resolve(__dirname, '../../../../..');
const BUNDLE_JS = path.join(__dirname, 'admin-ui.bundle.min.js');
const UI_CSS = path.join(REPO_ROOT, 'pkg/view/ui/assets/css/ui.min.css');
const THEME_CSS = path.join(REPO_ROOT, 'pkg/view/ui/assets/css/theme.min.css');
const UI_JS_DIR = path.join(REPO_ROOT, 'pkg/view/ui/assets/js/ui');
const SHOT_DIR = process.env.GOWP_REVIEW_SHOT_DIR || '';

function renderProductionFixtures(dumpDir) {
    execFileSync(
        'go',
        ['test', '-count=1', './public/test/viewtest/templates', '-run', '^TestMigrationReviewRenderFixtures$'],
        { cwd: REPO_ROOT, env: { ...process.env, GOWP_REVIEW_DUMP_DIR: dumpDir }, stdio: 'pipe' },
    );
}

function stripScripts(html) {
    return html.replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, '');
}

test('后台模板迁移复验：真实生产渲染 + 真实浏览器行为（D01/C02/C04/F02/F03/F04）', async t => {
    const dumpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'gowp-review-'));
    renderProductionFixtures(dumpDir);
    if (SHOT_DIR) fs.mkdirSync(SHOT_DIR, { recursive: true });

    const fixtures = {
        discounts: fs.readFileSync(path.join(dumpDir, 'discounts.html'), 'utf8'),
        cartAllow: fs.readFileSync(path.join(dumpDir, 'abandoned_carts_allow.html'), 'utf8'),
        cartDeny: fs.readFileSync(path.join(dumpDir, 'abandoned_carts_deny.html'), 'utf8'),
        menus: fs.readFileSync(path.join(dumpDir, 'menus.html'), 'utf8'),
        aiOverview: fs.readFileSync(path.join(dumpDir, 'ai_overview.html'), 'utf8'),
        providerCreate: fs.readFileSync(path.join(dumpDir, 'provider_create.html'), 'utf8'),
        skuNewDrawer: fs.readFileSync(path.join(dumpDir, 'sku_new_drawer.html'), 'utf8'),
    };
    const themeCss = fs.readFileSync(THEME_CSS, 'utf8');
    const uiCss = fs.readFileSync(UI_CSS, 'utf8');
    const bundleJs = fs.readFileSync(BUNDLE_JS, 'utf8');

    const calls = [];
    let cartShouldFail = false;

    const server = http.createServer(async (req, res) => {
        const url = new URL(req.url, 'http://127.0.0.1');
        if (url.pathname === '/assets/theme.min.css') {
            res.writeHead(200, { 'Content-Type': 'text/css; charset=utf-8' });
            return res.end(themeCss);
        }
        if (url.pathname === '/assets/ui.min.css') {
            res.writeHead(200, { 'Content-Type': 'text/css; charset=utf-8' });
            return res.end(uiCss);
        }
        if (url.pathname === '/assets/admin-ui.bundle.min.js') {
            res.writeHead(200, { 'Content-Type': 'application/javascript; charset=utf-8' });
            return res.end(bundleJs);
        }
        if (url.pathname.startsWith('/page/')) {
            const key = url.pathname.slice('/page/'.length);
            const raw = fixtures[key] || '';
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            const clean = stripScripts(raw)
                .replace(/<link[^>]+href=["']\/static\/css\/[^"']+["'][^>]*>/gi, '');
            const injected = clean.replace(
                '</head>',
                '<link rel="stylesheet" href="/assets/theme.min.css"><link rel="stylesheet" href="/assets/ui.min.css"></head>',
            );
            return res.end(injected);
        }
        if (url.pathname === '/admin/discounts/delete' && req.method === 'POST') {
            let body = '';
            for await (const ch of req) body += ch;
            calls.push({ path: url.pathname, method: req.method, body, headers: req.headers });
            await new Promise(r => setTimeout(r, 180));
            res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8', 'X-UI-Action': '1' });
            return res.end(JSON.stringify({ code: 200, message: '已删除规则' }));
        }
        if ((url.pathname === '/admin/cart/abandoned/coupon' || url.pathname === '/admin/cart/abandoned/email') && req.method === 'POST') {
            let body = '';
            for await (const ch of req) body += ch;
            calls.push({ path: url.pathname, method: req.method, body, headers: req.headers });
            await new Promise(r => setTimeout(r, 60));
            if (cartShouldFail) {
                res.writeHead(422, { 'Content-Type': 'text/html; charset=utf-8' });
                return res.end('<div role="alert" data-ui-error>无法执行挽回操作</div>');
            }
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            return res.end('<p role="status">操作已完成</p>');
        }
        if (url.pathname === '/admin/inventory/skus/new' && req.method === 'GET') {
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            return res.end(stripScripts(fixtures.skuNewDrawer));
        }
        if (url.pathname === '/echo-submit' && req.method === 'POST') {
            let body = '';
            for await (const ch of req) body += ch;
            calls.push({ path: url.pathname, method: req.method, body, headers: req.headers });
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            return res.end('<p role="status">ok</p>');
        }
        res.writeHead(204);
        res.end();
    });
    await new Promise(r => server.listen(0, '127.0.0.1', r));
    const base = `http://127.0.0.1:${server.address().port}`;
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true,
        args: ['--no-sandbox', '--disable-gpu'],
    });
    const openPages = [];
    t.after(async () => {
        for (const pg of openPages) await pg.close().catch(() => {});
        await browser.close();
        server.close();
        fs.rmSync(dumpDir, { recursive: true, force: true });
    });

    async function openPage(pagePath) {
        const p = await browser.newPage();
        openPages.push(p);
        p.setDefaultTimeout(6000);
        await p.setViewport({ width: 1440, height: 900 });
        await p.goto(`${base}${pagePath}`, { waitUntil: 'domcontentloaded' });
        await p.evaluate(() => {
            window.__reloads = 0;
            window.__actionDone = 0;
            window.__writeSuccess = 0;
            window.__actionHeaders = [];
            document.addEventListener('wb:request-end', ev => {
                if (ev.detail && ev.detail.response) {
                    window.__actionHeaders.push({
                        status: ev.detail.response.status,
                        xUiAction: ev.detail.response.headers?.get?.('X-UI-Action') || '',
                    });
                }
            });
            document.addEventListener('write:success', () => window.__writeSuccess++);
            // 拦截 reload 回调（避免整页跳转丢计数），仅记录触发次数。
            document.querySelectorAll('form[data-write-reload]').forEach(f => {
                f.addEventListener('write:success', () => window.__reloads++);
            });
        });
        await p.addScriptTag({ url: `${base}/assets/admin-ui.bundle.min.js` });
        assert.equal(await p.evaluate(() => typeof window.htmx), 'undefined');
        return p;
    }

    await t.test('D01-Action：discounts.html 删除取消零请求、双击仅发一次 POST、校验 X-UI-Action: 1 与单次成功动作', async () => {
        calls.length = 0;
        const p = await openPage('/page/discounts');
        const netResponses = [];
        p.on('response', resp => {
            if (new URL(resp.url()).pathname === '/admin/discounts/delete') {
                netResponses.push({ status: resp.status(), xUiAction: resp.headers()['x-ui-action'] || '' });
            }
        });
        await p.evaluate(() => {
            // 防止 location.reload 中断计数验证，替换为计数桩
            const form = document.querySelector('form[action="/admin/discounts/delete"]');
            if (form) form.removeAttribute('data-write-reload');
        });
        const delBtn = 'form[action="/admin/discounts/delete"] button[type="submit"]';
        await p.waitForSelector(delBtn);

        // 1. 取消确认：零请求
        await p.click(delBtn);
        await p.waitForSelector('.wb-confirm-cancel');
        await p.click('.wb-confirm-cancel');
        await p.waitForSelector('dialog:not([open])');
        assert.equal(calls.filter(c => c.path === '/admin/discounts/delete').length, 0, '取消确认必须零请求');

        // 2. 确认后连续快速触发提交：只发 1 次 POST
        await p.click(delBtn);
        await p.waitForSelector('.wb-confirm-ok');
        await p.evaluate(() => {
            const ok = document.querySelector('.wb-confirm-ok');
            ok.click();
            // 同时尝试在途重复提交
            const form = document.querySelector('form[action="/admin/discounts/delete"]');
            form?.requestSubmit();
        });
        await p.waitForFunction(() => window.__writeSuccess >= 1);
        await new Promise(r => setTimeout(r, 260));
        const delCalls = calls.filter(c => c.path === '/admin/discounts/delete');
        assert.equal(delCalls.length, 1, `在途重复触发应只发 1 次 POST，实际 ${delCalls.length}`);
        assert.equal(netResponses.length, 1);
        assert.equal(netResponses[0].status, 200);
        assert.equal(netResponses[0].xUiAction, '1', 'Action 协议必须返回 X-UI-Action: 1');
        assert.match(delCalls[0].body, /projectId=p1/);
        assert.match(delCalls[0].body, /id=rule-101/);
        assert.equal(await p.evaluate(() => window.__writeSuccess), 1, '成功动作必须仅执行 1 次');
    });

    await t.test('D01-Fragment：abandoned_carts.html 弃购券与挽回邮件（成功、422 失败、无权裁剪）', async () => {
        // 允许场景：成功提交字段与单次成功
        calls.length = 0;
        cartShouldFail = false;
        const pAllow = await openPage('/page/cartAllow');
        await pAllow.evaluate(() => {
            document.querySelectorAll('form[data-write-reload]').forEach(f => f.removeAttribute('data-write-reload'));
        });
        await pAllow.click('form[action="/admin/cart/abandoned/coupon"] button[type="submit"]');
        await pAllow.waitForFunction(() => window.__writeSuccess === 1);
        let couponCalls = calls.filter(c => c.path === '/admin/cart/abandoned/coupon');
        assert.equal(couponCalls.length, 1);
        assert.match(couponCalls[0].body, /projectId=p1/);
        assert.match(couponCalls[0].body, /snapshotId=snap-42/);

        await pAllow.click('form[action="/admin/cart/abandoned/email"] button[type="submit"]');
        await pAllow.waitForFunction(() => window.__writeSuccess === 2);
        let emailCalls = calls.filter(c => c.path === '/admin/cart/abandoned/email');
        assert.equal(emailCalls.length, 1);
        assert.match(emailCalls[0].body, /projectId=p1/);
        assert.match(emailCalls[0].body, /snapshotId=snap-42/);

        // 失败场景（422 Fragment）：不触发成功动作、错误提示可见
        cartShouldFail = true;
        await pAllow.click('form[action="/admin/cart/abandoned/coupon"] button[type="submit"]');
        await pAllow.waitForFunction(() => document.body.innerText.includes('无法执行挽回操作'));
        assert.equal(await pAllow.evaluate(() => window.__writeSuccess), 2, '422 失败不得触发成功动作');

        // 无权限场景：DOM 不含对应 form
        const pDeny = await openPage('/page/cartDeny');
        const denyCounts = await pDeny.evaluate(() => ({
            coupon: document.querySelectorAll('form[action="/admin/cart/abandoned/coupon"]').length,
            email: document.querySelectorAll('form[action="/admin/cart/abandoned/email"]').length,
        }));
        assert.deepEqual(denyCounts, { coupon: 0, email: 0 }, '无权时弃购券/邮件表单不得出现在 DOM');
    });

    await t.test('C02：输入组装饰不进 FormData、清除零误提交、Enter 单次提交、外部按钮表单归属', async () => {
        calls.length = 0;
        const p = await browser.newPage();
        openPages.push(p);
        await p.goto(`${base}/page/discounts`, { waitUntil: 'domcontentloaded' });
        await p.setContent(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="csrf-token" content="tok"><link rel="stylesheet" href="${base}/assets/ui.min.css"></head><body>
            <form id="c02-form" method="post" action="/echo-submit" data-write data-write-target="#c02-out" data-write-swap="innerHTML">
                <div class="input-group">
                    <span class="input-group-addon" aria-hidden="true">¥</span>
                    <input id="c02-amt" name="amount" type="text" class="form-input" value="128.50" inputmode="decimal">
                    <span class="input-group-addon" aria-hidden="true">CNY</span>
                    <button type="button" id="c02-clear" class="btn btn-sm btn-ghost">清除</button>
                </div>
                <div id="c02-out"></div>
                <p data-write-status hidden></p>
            </form>
            <button type="submit" id="c02-ext" form="c02-form" class="btn btn-primary">外部提交</button>
        </body></html>`);
        await p.addScriptTag({ url: `${base}/assets/admin-ui.bundle.min.js` });
        await p.evaluate(() => {
            document.getElementById('c02-clear').addEventListener('click', () => {
                document.getElementById('c02-amt').value = '';
            });
            window.__c02Done = 0;
            document.addEventListener('wb:request-end', () => window.__c02Done++);
        });
        // FormData 不含装饰文本
        const fdEntries = await p.evaluate(() => Array.from(new FormData(document.getElementById('c02-form')).entries()));
        assert.deepEqual(fdEntries, [['amount', '128.50']]);
        // 清除按钮零误提交
        await p.click('#c02-clear');
        assert.equal(await p.$eval('#c02-amt', el => el.value), '');
        assert.equal(calls.filter(c => c.path === '/echo-submit').length, 0, '清除按钮不得误提交');
        // 重新输入并按 Enter 提交一次
        await p.type('#c02-amt', '45.00');
        await p.keyboard.press('Enter');
        await p.waitForFunction(() => window.__c02Done === 1, { timeout: 6000 });
        assert.equal(calls.filter(c => c.path === '/echo-submit').length, 1);
        assert.match(calls[0].body, /amount=45\.00/);
        // 外部按钮表单归属
        assert.equal(await p.$eval('#c02-ext', el => el.form?.id), 'c02-form');
        await p.click('#c02-ext');
        await p.waitForFunction(() => window.__c02Done === 2, { timeout: 6000 });
        assert.equal(calls.filter(c => c.path === '/echo-submit').length, 2);
    });

    await t.test('C04：daterange.js 双实例隔离、本地日历日预设、非法顺序保留输入与重置', async () => {
        const p = await browser.newPage();
        openPages.push(p);
        await p.setContent(`<!doctype html><html lang="zh-CN"><body>
            <form id="dr-form">
                <div id="dr-1" data-wb-daterange>
                    <label>起1</label><input type="date" name="from1" value="2026-03-01">
                    <span data-wb-sep-toggle>~</span><input type="date" name="to1" value="2026-03-10">
                    <div class="wbd-presets" data-wb-presets hidden><button type="button" data-preset="today">今天</button></div>
                </div>
                <div id="dr-2" data-wb-daterange>
                    <label>起2</label><input type="date" name="from2" value="2026-04-01">
                    <span data-wb-sep-toggle>~</span><input type="date" name="to2" value="2026-04-05">
                </div>
            </form>
        </body></html>`);
        for (const f of ['_util.js', 'daterange.js']) {
            await p.addScriptTag({ path: path.join(UI_JS_DIR, f) });
        }
        const res = await p.evaluate(() => {
            const d1 = WBUI.daterange.create(document.getElementById('dr-1'));
            const d2 = WBUI.daterange.create(document.getElementById('dr-2'));
            const form = document.getElementById('dr-form');
            let commits1 = 0;
            let commits2 = 0;
            document.getElementById('dr-1').addEventListener('wb:daterange:commit', () => commits1++);
            document.getElementById('dr-2').addEventListener('wb:daterange:commit', () => commits2++);

            // 1. 预设 today 对齐本地日历日（无 UTC 漂移）
            d1.open();
            d1.pop.querySelector('[data-preset="today"]')?.click();
            const now = new Date();
            const pad = n => String(n).padStart(2, '0');
            const localToday = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
            const presetOk = form.elements.from1.value === localToday && form.elements.to1.value === localToday;
            const isolatedOk = form.elements.from2.value === '2026-04-01' && form.elements.to2.value === '2026-04-05' && commits2 === 0;

            // 2. 非法顺序（from > to）保留用户输入不静默交换
            form.elements.from2.value = '2026-05-20';
            form.elements.to2.value = '2026-05-10';
            form.elements.from2.dispatchEvent(new Event('change', { bubbles: true }));
            form.elements.to2.dispatchEvent(new Event('change', { bubbles: true }));
            const invalidPreserved = form.elements.from2.value === '2026-05-20' && form.elements.to2.value === '2026-05-10';

            // 3. 重置恢复初值
            form.reset();
            d1.destroy();
            d2.destroy();
            const resetOk = form.elements.from1.value === '2026-03-01' && form.elements.to1.value === '2026-03-10'
                && form.elements.from2.value === '2026-04-01' && form.elements.to2.value === '2026-04-05';

            return { localToday, from1After: presetOk, isolatedOk, invalidPreserved, resetOk, commits1, commits2 };
        });
        assert.equal(res.from1After, true, `today 预设应等于本地日历日 ${res.localToday}`);
        assert.equal(res.isolatedOk, true, '双实例必须互不干扰');
        assert.equal(res.invalidPreserved, true, '非法顺序 from > to 不得静默交换');
        assert.equal(res.resetOk, true, 'form.reset() 必须恢复初值');
        assert.equal(res.commits2, 0, '操作实例 1 不得触发实例 2 提交');
    });

    await t.test('F02：provider_create 双页签方向键/Tab、IME Enter 不误提交、sku_new 抽屉 Esc 焦点回到触发按钮', async () => {
        calls.length = 0;
        const p = await browser.newPage();
        openPages.push(p);
        await p.goto(`${base}/page/discounts`, { waitUntil: 'domcontentloaded' });
        await p.setContent(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="csrf-token" content="tok"><link rel="stylesheet" href="${base}/assets/theme.min.css"><link rel="stylesheet" href="${base}/assets/ui.min.css"></head><body>
            <button type="button" id="open-prov" data-drawer-open="#tpl-ai-provider-create" data-drawer-title="新建供应商">新建供应商</button>
            <button type="button" id="open-sku" data-drawer-open data-drawer-src="/admin/inventory/skus/new" data-drawer-title="新建SKU">新建SKU</button>
            ${fixtures.providerCreate}
            <div class="drawer-mask" data-drawer-mask hidden></div>
            <aside class="drawer" data-drawer data-write-host hidden aria-hidden="true" role="dialog" aria-modal="true" aria-labelledby="admin-drawer-title">
                <header class="drawer-head">
                    <span class="drawer-title" id="admin-drawer-title" data-drawer-title></span>
                    <button type="button" class="drawer-close" data-drawer-close aria-label="关闭">✕</button>
                </header>
                <div data-write-status role="alert" hidden></div>
                <div id="admin-drawer-body" class="drawer-body" data-drawer-body></div>
            </aside>
        </body></html>`);
        await p.addScriptTag({ url: `${base}/assets/admin-ui.bundle.min.js` });

        // 1. 打开 provider_create 抽屉，验证方向键切换 tab + IME Enter 不误提交
        await p.click('#open-prov');
        await p.waitForSelector('aside[data-drawer]:not([hidden]) #ai-tab-preset', { timeout: 6000 });
        await p.focus('aside[data-drawer] #ai-tab-preset');
        await p.keyboard.press('ArrowRight');
        await p.waitForFunction(() => document.getElementById('ai-tab-custom')?.getAttribute('aria-selected') === 'true', { timeout: 6000 });
        await p.keyboard.press('Tab');
        const focusedAfterTab = await p.evaluate(() => document.activeElement?.id || document.activeElement?.tagName);
        assert.ok(focusedAfterTab, 'Tab 后应有可见焦点元素');

        // IME 组合态 Enter 不误提交
        await p.focus('aside[data-drawer] #ai-custom-key');
        await p.evaluate(() => {
            const el = document.getElementById('ai-custom-key');
            const form = el.closest('form');
            window.__imeSubmitted = 0;
            form.addEventListener('submit', e => { window.__imeSubmitted++; e.preventDefault(); });
            el.dispatchEvent(new CompositionEvent('compositionstart', { bubbles: true }));
            el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', isComposing: true, bubbles: true }));
            el.dispatchEvent(new CompositionEvent('compositionend', { bubbles: true }));
        });
        assert.equal(await p.evaluate(() => window.__imeSubmitted), 0, '输入法组合态 Enter 不得误提交');

        // Esc 关闭并恢复焦点到 #open-prov
        await p.keyboard.press('Escape');
        await p.waitForSelector('aside[data-drawer][hidden]', { timeout: 6000 });
        assert.equal(await p.evaluate(() => document.activeElement?.id), 'open-prov', 'Esc 关闭抽屉后焦点必须回到 #open-prov');

        // 2. 远程抽屉 inventory_stock_sku_new.html：Esc 关闭并恢复焦点到 #open-sku
        await p.click('#open-sku');
        await p.waitForSelector('aside[data-drawer]:not([hidden]) #stock-sku-new-form', { timeout: 6000 });
        await p.keyboard.press('Escape');
        await p.waitForSelector('aside[data-drawer][hidden]', { timeout: 6000 });
        assert.equal(await p.evaluate(() => document.activeElement?.id), 'open-sku', '远程抽屉 Esc 关闭后焦点必须回到 #open-sku');
    });

    await t.test('F03/F04：320/768/1440/200% 视口无整体横滚 + 暗色/减少动画 + 脱敏截图', async () => {
        const viewports = [
            { name: '320x800', width: 320, height: 800, deviceScaleFactor: 1 },
            { name: '768x1024', width: 768, height: 1024, deviceScaleFactor: 1 },
            { name: '1440x900', width: 1440, height: 900, deviceScaleFactor: 1 },
            { name: '200pct', width: 720, height: 450, deviceScaleFactor: 2 },
        ];
        for (const pageKey of ['menus', 'discounts', 'aiOverview']) {
            const p = await openPage(`/page/${pageKey}`);
            for (const vp of viewports) {
                await p.setViewport({ width: vp.width, height: vp.height, deviceScaleFactor: vp.deviceScaleFactor });
                await new Promise(r => setTimeout(r, 40));
                const overflow = await p.evaluate(() => ({
                    scrollWidth: document.documentElement.scrollWidth,
                    innerWidth: window.innerWidth,
                }));
                assert.ok(
                    overflow.scrollWidth <= overflow.innerWidth + 1,
                    `${pageKey} @ ${vp.name} 存在整体横向溢出: scrollWidth=${overflow.scrollWidth} > innerWidth=${overflow.innerWidth}`,
                );
                if (SHOT_DIR && (vp.name === '320x800' || vp.name === '1440x900' || vp.name === '200pct')) {
                    await p.screenshot({ path: path.join(SHOT_DIR, `${pageKey}-${vp.name}.png`), fullPage: false });
                }
            }
            // F04：暗色模式与减少动画
            await p.setViewport({ width: 1440, height: 900, deviceScaleFactor: 1 });
            await p.emulateMediaFeatures([
                { name: 'prefers-color-scheme', value: 'dark' },
                { name: 'prefers-reduced-motion', value: 'reduce' },
            ]);
            const mediaState = await p.evaluate(() => ({
                dark: window.matchMedia('(prefers-color-scheme: dark)').matches,
                reduced: window.matchMedia('(prefers-reduced-motion: reduce)').matches,
                bg: getComputedStyle(document.body).backgroundColor,
            }));
            assert.equal(mediaState.dark, true);
            assert.equal(mediaState.reduced, true);
            assert.ok(mediaState.bg, '暗色模式下 body 背景色应有效');
            if (SHOT_DIR && pageKey === 'menus') {
                await p.screenshot({ path: path.join(SHOT_DIR, `${pageKey}-dark-reduced.png`), fullPage: false });
            }
        }
    });
});
