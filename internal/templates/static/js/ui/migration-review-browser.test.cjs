const { test } = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const http = require('node:http');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(os.homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const REPO_ROOT = path.resolve(__dirname, '../../../../..');
const BUNDLE_JS = path.join(__dirname, 'admin-ui.bundle.min.js');
const THEME_BOOT_JS = path.join(__dirname, 'theme-boot.js');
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

function sha256(filePath) {
    return crypto.createHash('sha256').update(fs.readFileSync(filePath)).digest('hex');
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
    const themeBootJs = fs.readFileSync(THEME_BOOT_JS, 'utf8');

    const calls = [];
    const pageGets = {};
    let cartShouldFail = false;

    const server = http.createServer(async (req, res) => {
        const url = new URL(req.url, 'http://127.0.0.1');
        if (['/static/js/ui/list-view.js', '/static/js/ui/table-labels.js'].includes(url.pathname)) {
            res.writeHead(200, { 'Content-Type': 'application/javascript; charset=utf-8' });
            return res.end(fs.readFileSync(path.join(UI_JS_DIR, path.basename(url.pathname))));
        }
        if (url.pathname === '/assets/theme.min.css') {
            res.writeHead(200, { 'Content-Type': 'text/css; charset=utf-8' });
            return res.end(themeCss);
        }
        if (url.pathname === '/assets/ui.min.css') {
            res.writeHead(200, { 'Content-Type': 'text/css; charset=utf-8' });
            return res.end(uiCss);
        }
        if (url.pathname === '/assets/theme-boot.js') {
            res.writeHead(200, { 'Content-Type': 'application/javascript; charset=utf-8' });
            return res.end(themeBootJs);
        }
        if (url.pathname === '/blank') {
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            return res.end('<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"></head><body></body></html>');
        }
        if (url.pathname === '/assets/admin-ui.bundle.min.js') {
            res.writeHead(200, { 'Content-Type': 'application/javascript; charset=utf-8' });
            return res.end(bundleJs);
        }
        if (url.pathname.startsWith('/page/')) {
            const key = url.pathname.slice('/page/'.length);
            pageGets[key] = (pageGets[key] || 0) + 1;
            const raw = fixtures[key] || '';
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            const clean = stripScripts(raw)
                .replace(/<link[^>]+href=["']\/static\/css\/[^"']+["'][^>]*>/gi, '');
            const injected = clean
                .replace(
                    '</head>',
                    '<script src="/assets/theme-boot.js" data-list-view-boot></script>'
                    + '<link rel="stylesheet" href="/assets/theme.min.css">'
                    + '<link rel="stylesheet" href="/assets/ui.min.css">'
                    + '</head>',
                )
                .replace(
                    '</body>',
                    '<script src="/assets/admin-ui.bundle.min.js"></script>'
                    + '</body>',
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
        await p.goto(`${base}${pagePath}`, { waitUntil: 'networkidle0' });
        assert.equal(await p.evaluate(() => typeof window.htmx), 'undefined');
        return p;
    }

    await t.test('D01-Action：保留 data-write-reload，取消零刷新/双击单 POST/真实主文档刷新一次（Node 桩消费头）', async () => {
        calls.length = 0;
        pageGets.discounts = 0;
        const p = await openPage('/page/discounts');
        assert.equal(pageGets.discounts, 1, '初始主文档 GET 应为 1');
        assert.equal(await p.$eval('form[action="/admin/discounts/delete"]', el => el.hasAttribute('data-write-reload')), true, '必须保留原始 data-write-reload');

        const netResponses = [];
        p.on('response', resp => {
            if (new URL(resp.url()).pathname === '/admin/discounts/delete') {
                netResponses.push({ status: resp.status(), xUiAction: resp.headers()['x-ui-action'] || '' });
            }
        });

        const delBtn = 'form[action="/admin/discounts/delete"] button[type="submit"]';
        await p.waitForSelector(delBtn);

        // 1. 取消确认：零 POST、零刷新
        await p.click(delBtn);
        await p.waitForSelector('.wb-confirm-cancel');
        await p.click('.wb-confirm-cancel');
        await p.waitForSelector('dialog:not([open])');
        await new Promise(r => setTimeout(r, 120));
        assert.equal(calls.filter(c => c.path === '/admin/discounts/delete').length, 0, '取消确认必须零请求');
        assert.equal(pageGets.discounts, 1, '取消确认必须零主文档刷新');

        // 2. 确认并在途重复触发：只发 1 次 POST、HTTP 200 + X-UI-Action: 1、真实导航刷新恰好 1 次
        const navPromise = p.waitForNavigation({ waitUntil: 'networkidle0' });
        await p.click(delBtn);
        await p.waitForSelector('.wb-confirm-ok');
        await p.evaluate(() => {
            const ok = document.querySelector('.wb-confirm-ok');
            ok.click();
            document.querySelector('form[action="/admin/discounts/delete"]')?.requestSubmit();
        });
        await navPromise;
        await new Promise(r => setTimeout(r, 120));
        const delCalls = calls.filter(c => c.path === '/admin/discounts/delete');
        assert.equal(delCalls.length, 1, `在途重复触发应只发 1 次 POST，实际 ${delCalls.length}`);
        assert.equal(netResponses.length, 1);
        assert.equal(netResponses[0].status, 200);
        assert.equal(netResponses[0].xUiAction, '1', '客户端应收到 X-UI-Action: 1');
        assert.match(delCalls[0].body, /projectId=p1/);
        assert.match(delCalls[0].body, /id=rule-101/);
        assert.equal(pageGets.discounts, 2, '扣除初始 GET=1 后，成功主文档刷新必须恰好 1 次');
    });

    await t.test('D01-Fragment：保留 data-write-reload，弃购券/邮件成功各真实刷新一次、422 零刷新、无权裁剪', async () => {
        calls.length = 0;
        pageGets.cartAllow = 0;
        cartShouldFail = false;
        const pAllow = await openPage('/page/cartAllow');
        assert.equal(pageGets.cartAllow, 1, '初始主文档 GET 应为 1');
        assert.equal(await pAllow.$eval('form[action="/admin/cart/abandoned/coupon"]', el => el.hasAttribute('data-write-reload')), true);
        assert.equal(await pAllow.$eval('form[action="/admin/cart/abandoned/email"]', el => el.hasAttribute('data-write-reload')), true);

        // 1. 弃购券成功 → 真实主文档刷新 +1
        let nav = pAllow.waitForNavigation({ waitUntil: 'networkidle0' });
        await pAllow.click('form[action="/admin/cart/abandoned/coupon"] button[type="submit"]');
        await nav;
        const couponCalls = calls.filter(c => c.path === '/admin/cart/abandoned/coupon');
        assert.equal(couponCalls.length, 1);
        assert.match(couponCalls[0].body, /projectId=p1/);
        assert.match(couponCalls[0].body, /snapshotId=snap-42/);
        assert.equal(pageGets.cartAllow, 2, '弃购券成功后主文档 GET 应恰好 +1');

        // 2. 挽回邮件成功 → 真实主文档刷新 +1
        nav = pAllow.waitForNavigation({ waitUntil: 'networkidle0' });
        await pAllow.click('form[action="/admin/cart/abandoned/email"] button[type="submit"]');
        await nav;
        const emailCalls = calls.filter(c => c.path === '/admin/cart/abandoned/email');
        assert.equal(emailCalls.length, 1);
        assert.match(emailCalls[0].body, /projectId=p1/);
        assert.match(emailCalls[0].body, /snapshotId=snap-42/);
        assert.equal(pageGets.cartAllow, 3, '挽回邮件成功后主文档 GET 应恰好 +1');

        // 3. 422 失败 → 错误提示可见、零刷新
        cartShouldFail = true;
        await pAllow.click('form[action="/admin/cart/abandoned/coupon"] button[type="submit"]');
        await pAllow.waitForFunction(() => document.body.innerText.includes('无法执行挽回操作'));
        await new Promise(r => setTimeout(r, 200));
        assert.equal(pageGets.cartAllow, 3, '422 失败必须零主文档刷新');

        // 4. 无权限裁剪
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
        await p.goto(`${base}/blank`, { waitUntil: 'domcontentloaded' });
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
        const fdEntries = await p.evaluate(() => Array.from(new FormData(document.getElementById('c02-form')).entries()));
        assert.deepEqual(fdEntries, [['amount', '128.50']]);
        await p.click('#c02-clear');
        assert.equal(await p.$eval('#c02-amt', el => el.value), '');
        assert.equal(calls.filter(c => c.path === '/echo-submit').length, 0, '清除按钮不得误提交');
        await p.type('#c02-amt', '45.00');
        await p.keyboard.press('Enter');
        await p.waitForFunction(() => window.__c02Done === 1, { timeout: 6000 });
        assert.equal(calls.filter(c => c.path === '/echo-submit').length, 1);
        assert.match(calls[0].body, /amount=45\.00/);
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

            d1.open();
            d1.pop.querySelector('[data-preset="today"]')?.click();
            const now = new Date();
            const pad = n => String(n).padStart(2, '0');
            const localToday = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
            const presetOk = form.elements.from1.value === localToday && form.elements.to1.value === localToday;
            const isolatedOk = form.elements.from2.value === '2026-04-01' && form.elements.to2.value === '2026-04-05' && commits2 === 0;

            form.elements.from2.value = '2026-05-20';
            form.elements.to2.value = '2026-05-10';
            form.elements.from2.dispatchEvent(new Event('change', { bubbles: true }));
            form.elements.to2.dispatchEvent(new Event('change', { bubbles: true }));
            const invalidPreserved = form.elements.from2.value === '2026-05-20' && form.elements.to2.value === '2026-05-10';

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

    await t.test('F02：方向键切页签、Tab 可见焦点顺序、Esc 回焦与 IME 合成事件级检查（真机 IME 未测）', async () => {
        const p = await browser.newPage();
        openPages.push(p);
        await p.goto(`${base}/blank`, { waitUntil: 'domcontentloaded' });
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

        // 1. 打开 provider_create 抽屉，方向键切换至 custom 页签
        await p.click('#open-prov');
        await p.waitForSelector('aside[data-drawer]:not([hidden]) #ai-panel-preset-tab', { timeout: 6000 });
        await p.focus('aside[data-drawer] #ai-panel-preset-tab');
        await p.keyboard.press('ArrowRight');
        await p.waitForFunction(() => document.getElementById('ai-panel-custom-tab')?.getAttribute('aria-selected') === 'true', { timeout: 6000 });

        // 2. 连续 Tab，断言焦点逐一落在可见、可操作、非隐藏祖先内的预期控件
        const visited = [];
        for (let i = 0; i < 3; i++) {
            await p.keyboard.press('Tab');
            const info = await p.evaluate(() => {
                const el = document.activeElement;
                if (!el) return null;
                const rect = el.getBoundingClientRect();
                const cs = getComputedStyle(el);
                const hiddenAncestor = Boolean(el.closest('[hidden]'));
                const inDrawer = Boolean(el.closest('aside[data-drawer]'));
                return {
                    id: el.id || '',
                    tag: el.tagName,
                    width: rect.width,
                    height: rect.height,
                    display: cs.display,
                    visibility: cs.visibility,
                    hiddenAncestor,
                    inDrawer,
                };
            });
            assert.ok(info, `第 ${i + 1} 次 Tab 焦点元素不能为空`);
            assert.notEqual(info.tag, 'BODY', `第 ${i + 1} 次 Tab 不得落回 BODY`);
            assert.notEqual(info.tag, 'HTML', `第 ${i + 1} 次 Tab 不得落回 HTML`);
            assert.equal(info.hiddenAncestor, false, `第 ${i + 1} 次 Tab (${info.id}) 不得位于 [hidden] 祖先内`);
            assert.equal(info.inDrawer, true, `第 ${i + 1} 次 Tab (${info.id}) 应留在打开的抽屉内`);
            assert.notEqual(info.display, 'none');
            assert.notEqual(info.visibility, 'hidden');
            assert.ok(info.width > 0 && info.height > 0, `第 ${i + 1} 次 Tab (${info.id}) 必须具备可见尺寸`);
            visited.push(info.id);
        }
        assert.deepEqual(visited, ['ai-custom-key', 'ai-custom-name', 'ai-custom-url'], `预期可见焦点顺序，实际 ${JSON.stringify(visited)}`);

        // 3. 合成事件级 IME 检查（仅验证监听逻辑，不代表真机输入法默认提交行为）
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
        assert.equal(await p.evaluate(() => window.__imeSubmitted), 0, '合成组合态 Enter 不得触发提交事件');

        // 4. 本地与远程抽屉 Esc 关闭并精确回焦
        await p.keyboard.press('Escape');
        await p.waitForSelector('aside[data-drawer][hidden]', { timeout: 6000 });
        assert.equal(await p.evaluate(() => document.activeElement?.id), 'open-prov', 'Esc 关闭本地抽屉后焦点必须回到 #open-prov');

        await p.click('#open-sku');
        await p.waitForSelector('aside[data-drawer]:not([hidden]) #stock-sku-new-form', { timeout: 6000 });
        await p.keyboard.press('Escape');
        await p.waitForSelector('aside[data-drawer][hidden]', { timeout: 6000 });
        assert.equal(await p.evaluate(() => document.activeElement?.id), 'open-sku', 'Esc 关闭远程抽屉后焦点必须回到 #open-sku');
    });

    await t.test('F03/F04：多视口与等效 720x450@2x 模拟 + 真实主题开关/紧凑密度/减少动画 + 对照截图 SHA256', async () => {
        const viewports = [
            { name: '320x800', width: 320, height: 800, deviceScaleFactor: 1 },
            { name: '768x1024', width: 768, height: 1024, deviceScaleFactor: 1 },
            { name: '1440x900', width: 1440, height: 900, deviceScaleFactor: 1 },
            // 注：720x450@2x 仅为等效视口模拟，非浏览器原生 200% 缩放。
            { name: 'equiv-720x450-2x', width: 720, height: 450, deviceScaleFactor: 2 },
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
                if (SHOT_DIR && (vp.name === '320x800' || vp.name === 'equiv-720x450-2x')) {
                    await p.screenshot({ path: path.join(SHOT_DIR, `${pageKey}-${vp.name}.png`), fullPage: false });
                }
            }

            if (pageKey === 'menus') {
                await p.setViewport({ width: 1440, height: 900, deviceScaleFactor: 1 });
                await p.evaluate(() => window.scrollTo(0, 0));
                await new Promise(r => setTimeout(r, 60));

                // 1. 浅色基线
                const light = await p.evaluate(() => ({
                    theme: document.documentElement.getAttribute('data-theme'),
                    pressed: document.querySelector('[data-theme-toggle]')?.getAttribute('aria-pressed'),
                    bg: getComputedStyle(document.body).backgroundColor,
                    color: getComputedStyle(document.body).color,
                    cellPadY: (() => {
                        const td = document.querySelector('table.data-table tbody td');
                        if (!td) return 0;
                        const cs = getComputedStyle(td);
                        return parseFloat(cs.paddingTop) + parseFloat(cs.paddingBottom);
                    })(),
                    headTransition: (() => {
                        const h = document.querySelector('.list-card > .list-card-head');
                        return h ? getComputedStyle(h).transitionDuration : '';
                    })(),
                }));
                assert.equal(light.theme, 'light', '初始主题应为 light');
                const lightShot = SHOT_DIR ? path.join(SHOT_DIR, 'menus-1440x900-light.png') : '';
                if (lightShot) await p.screenshot({ path: lightShot, fullPage: false });

                // 2. 真实点击主题开关切暗色
                await p.click('[data-theme-toggle]');
                await p.waitForFunction(() => document.documentElement.getAttribute('data-theme') === 'dark', { timeout: 3000 });
                await new Promise(r => setTimeout(r, 80));
                const dark = await p.evaluate(() => ({
                    theme: document.documentElement.getAttribute('data-theme'),
                    pressed: document.querySelector('[data-theme-toggle]')?.getAttribute('aria-pressed'),
                    bg: getComputedStyle(document.body).backgroundColor,
                    color: getComputedStyle(document.body).color,
                }));
                assert.equal(dark.theme, 'dark');
                assert.equal(dark.pressed, 'true');
                assert.notEqual(dark.bg, light.bg, `暗色背景必须与浅色不同：light=${light.bg} dark=${dark.bg}`);
                assert.notEqual(dark.color, light.color, `暗色文字颜色必须与浅色不同：light=${light.color} dark=${dark.color}`);
                const darkShot = SHOT_DIR ? path.join(SHOT_DIR, 'menus-1440x900-dark.png') : '';
                if (darkShot) {
                    await p.screenshot({ path: darkShot, fullPage: false });
                    assert.notEqual(sha256(darkShot), sha256(lightShot), '明暗对照截图 SHA256 必须严格不同');
                }

                // 3. 切回浅色，真实切换到紧凑密度
                await p.click('[data-theme-toggle]');
                await p.waitForFunction(() => document.documentElement.getAttribute('data-theme') === 'light', { timeout: 3000 });
                await p.waitForSelector('[data-list-view-ready] [data-list-columns-toggle]', { timeout: 3000 });
                await p.click('[data-list-columns-toggle]');
                await p.waitForSelector('[data-table-density-opt="compact"]', { timeout: 3000 });
                await p.click('[data-table-density-opt="compact"]');
                await p.click('[data-list-columns-toggle]');
                await new Promise(r => setTimeout(r, 80));
                const compact = await p.evaluate(() => {
                    const tbl = document.querySelector('table.data-table');
                    const td = tbl?.querySelector('tbody td');
                    const cs = td ? getComputedStyle(td) : null;
                    return {
                        density: tbl?.getAttribute('data-table-density'),
                        cellPadY: cs ? parseFloat(cs.paddingTop) + parseFloat(cs.paddingBottom) : 0,
                    };
                });
                assert.equal(compact.density, 'compact', '表格应切换至 compact 密度');
                assert.ok(compact.cellPadY < light.cellPadY, `紧凑模式行内垂直 padding (${compact.cellPadY}) 必须小于舒适模式 (${light.cellPadY})`);
                const compactShot = SHOT_DIR ? path.join(SHOT_DIR, 'menus-1440x900-compact.png') : '';
                if (compactShot) {
                    await p.screenshot({ path: compactShot, fullPage: false });
                    assert.notEqual(sha256(compactShot), sha256(lightShot), '紧凑与舒适对照截图 SHA256 必须严格不同');
                }

                // 4. 减少动画：真实断言 .list-card > .list-card-head 的 transitionDuration 归零
                await p.emulateMediaFeatures([{ name: 'prefers-reduced-motion', value: 'reduce' }]);
                const reduced = await p.evaluate(() => {
                    const h = document.querySelector('.list-card > .list-card-head');
                    return {
                        matches: window.matchMedia('(prefers-reduced-motion: reduce)').matches,
                        headTransition: h ? getComputedStyle(h).transitionDuration : '',
                    };
                });
                assert.equal(reduced.matches, true);
                const baseSec = parseFloat(light.headTransition);
                const reducedSec = parseFloat(reduced.headTransition);
                assert.ok(
                    reducedSec <= 0.001 && reducedSec < baseSec,
                    `prefers-reduced-motion 下过渡时长应显著归零（<=0.001s 且小于基线），实际 ${reduced.headTransition}（基线 ${light.headTransition}）`,
                );
            }
        }
    });
});
