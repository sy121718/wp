const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const puppeteer = require('/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

// 公共控件属主在 pkg/view/ui；这里让真实 Chrome 执行仓内 原生抽屉与表单。
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');

// URL 协议与历史分流必须由真实 history/popstate 验证：vm 桩无法证明浏览器行为。
test('抽屉 URL 与历史：本地/远程、直达恢复、后退前进、失效记录与迟到响应', async t => {
    const received = [];
    const server = http.createServer(async (req, res) => {
        const url = new URL(req.url, 'http://localhost');
        received.push({ path: url.pathname, search: url.search, method:req.method });
        if (url.pathname === '/workflow') {
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            if (received.filter(r => r.path === '/workflow').length === 1) {
                res.statusCode = 503;
                res.end('<div data-ui-error role="alert">稍后重试</div>');
            } else {
                res.end('<div data-drawer-fragment data-drawer-readonly><button type="button" id="choose" data-drawer-src="/choose?project=p1">选择</button></div>');
            }
            return;
        }
        if (url.pathname === '/choose') {
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end(`<form data-drawer-fragment data-drawer-step method="get" action="/search?category=all">
                <input name="project" type="hidden" value="p1"><input name="csrf_token" type="hidden" value="private">
                <input name="q" id="q"><input name="tag" value="a"><input name="tag" value="b">
                <input name="off" value="ignored" disabled>
                <button type="submit" name="intent" value="find" id="find">查找</button>
            </form>`);
            return;
        }
        if (url.pathname === '/search') {
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            if (received.filter(r => r.path === '/search').length === 1) {
                res.statusCode = 422;
                res.end('<div data-ui-error role="alert">请修改条件</div>');
            } else {
                res.end('<div data-drawer-fragment data-drawer-readonly><p data-found>结果</p></div>');
            }
            return;
        }
        if (url.pathname === '/save') {
            // 写基座只接纳显式声明的单根抽屉片段。
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end('<div data-drawer-fragment data-drawer-readonly><p data-saved>saved</p></div>');
            return;
        }
        if (url.pathname === '/drawer') {
            const id = url.searchParams.get('id') || '0';
            await new Promise(resolve => setTimeout(resolve, Number(url.searchParams.get('delay')) || 0));
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end('<form data-drawer-fragment data-drawer-readonly><p data-detail>' + id + '</p></form>');
            return;
        }
        res.setHeader('Content-Type', 'text/html; charset=utf-8');
        res.end(`<!DOCTYPE html><html><body>
<button id="open-a" type="button" data-drawer-open="#tpl-a" data-drawer-title="A">A</button>
<button id="open-b" type="button" data-drawer-open="#tpl-b" data-drawer-title="B">B</button>
<button id="workflow" type="button" data-drawer-open data-drawer-src="/workflow?project=p1" data-drawer-title="查找">查找</button>
<button id="open-remote" type="button" data-drawer-open data-drawer-src="/drawer?id=1&amp;kind=edit" data-drawer-title="R1">R1</button>
<button id="open-remote-2" type="button" data-drawer-open data-drawer-src="/drawer?id=2&amp;kind=edit" data-drawer-title="R2">R2</button>
<template id="tpl-a"><p data-content="a">A</p><button id="switch-b" type="button" data-drawer-open="#tpl-b">to B</button><button id="local-save" type="button">save</button></template>
<template id="tpl-b"><p data-content="b">B</p><button id="switch-a" type="button" data-drawer-open="#tpl-a">to A</button></template>
<div data-drawer-mask hidden></div>
<aside data-drawer data-write-host hidden aria-hidden="true">
  <header><span data-drawer-title></span><button type="button" data-drawer-close>close</button></header>
  <p data-write-status role="alert" hidden></p>
  <div id="drawer-body" data-drawer-body></div>
</aside>
</body></html>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const origin = `http://127.0.0.1:${server.address().port}`;
    const browser = await puppeteer.launch({ executablePath: '/usr/bin/google-chrome', headless: true,
        args: ['--no-sandbox', '--disable-gpu'] });
    try {
        async function setup(search = '') {
            const p = await browser.newPage();
            await p.setViewport({ width: 1280, height: 900 });
            await p.goto(origin + search, { waitUntil: 'networkidle0' });
            await p.evaluate(() => {
                window.toasts = []; window.invalids = 0; window.ready = true;
                window.WBUI = { toast: (text, options) => window.toasts.push({ text, type: options.type }) };
                document.addEventListener('wbui:drawer-invalid', () => window.invalids++);
            });
            const bundle = ['_util.js', 'request.js', 'native-form.js', 'drawer.js', 'index.js']
                .map(name => fs.readFileSync(path.join(UI_SRC, name), 'utf8')).join('\n');
            await p.addScriptTag({ content: bundle });
            assert.equal(await p.evaluate(() => typeof window.htmx), 'undefined');
            p.setDefaultTimeout(4000);
            return p;
        }
        const isOpen = p => p.$eval('[data-drawer]', node => !node.hidden);
        const content = p => p.$eval('[data-drawer-body]', node => {
            var local = node.querySelector('[data-content]');
            return (local ? local.textContent : node.textContent).trim();
        });
        const query = p => p.evaluate(() => location.search);
        async function waitOpen(p) {
            await p.waitForFunction(() => !document.querySelector('[data-drawer]').hidden);
        }
        async function waitClosed(p) {
            await p.waitForFunction(() => document.querySelector('[data-drawer]').hidden);
        }

        await t.test('首载失败可重试，步骤按 GET 提交并保留抽屉身份和失败输入', async () => {
            const p = await setup('?tab=active');
            try {
                // 同一个入口被连续触发，只允许发起一次首载。
                await p.evaluate(() => {
                    const opener = document.getElementById('workflow');
                    opener.click();
                    opener.click();
                });
                await p.waitForSelector('[data-drawer-retry]', { visible:true });
                assert.match(await p.$eval('[data-write-status]', el => el.textContent), /稍后重试/);
                const initial = await query(p);
                assert.equal(new URLSearchParams(initial).get('drawer-url'), '/workflow?project=p1');
                await p.click('[data-drawer-retry]');
                await p.waitForSelector('#choose');
                assert.equal(received.filter(r => r.path === '/workflow').length, 2);
                await p.click('#choose');
                await p.waitForSelector('#q');
                assert.deepEqual(received.filter(r => r.path === '/choose').map(r => r.search), ['?project=p1']);
                assert.equal(await query(p), initial);
                const value = '中文 + &';
                await p.type('#q', value);
                await p.click('#find');
                await p.waitForFunction(() => document.querySelector('[data-write-status]').textContent.includes('请修改条件'));
                assert.equal(await p.$eval('#q', el => el.value), value);
                assert.equal(await query(p), initial);
                await p.type('#q', '修正');
                await p.click('[data-drawer-retry]');
                await p.waitForSelector('[data-found]');
                const searches = received.filter(r => r.path === '/search');
                assert.equal(searches.length, 2);
                for (const [index, request] of searches.entries()) {
                    assert.equal(request.method, 'GET');
                    assert.deepEqual([...new URLSearchParams(request.search)], [
                        ['category','all'], ['project','p1'], ['q', index === 0 ? value : value + '修正'], ['tag','a'], ['tag','b'], ['intent','find']
                    ]);
                }
                assert.equal(await p.$eval('[data-write-status]', el => el.hidden), true);
                assert.equal(await p.$eval('[data-drawer] [data-drawer-title]', el => el.textContent), '查找');
                assert.equal(await query(p), initial);
                await p.goBack(); await waitClosed(p);
                assert.equal(await query(p), '?tab=active');
                await p.goForward();
                await p.waitForSelector('#choose');
                assert.equal(received.filter(r => r.path === '/workflow').length, 3);
                assert.equal(await query(p), initial);
            } finally { await p.close(); }
        });

        await t.test('开关和切换抽屉保留其他控件的历史状态', async () => {
            const p = await setup();
            try {
                await p.evaluate(() => history.replaceState({filters:{page:3}}, '', location.href));
                await p.click('#open-a'); await waitOpen(p);
                assert.deepEqual(await p.evaluate(() => history.state.filters), {page:3});
                await p.click('#switch-b');
                assert.deepEqual(await p.evaluate(() => history.state.filters), {page:3});
                await p.goBack(); await waitClosed(p);
                assert.deepEqual(await p.evaluate(() => history.state.filters), {page:3});
            } finally { await p.close(); }
        });

        await t.test('历史恢复时禁用的入口不再发起远程请求', async () => {
            const p = await setup();
            try {
                await p.click('#open-remote');
                await p.waitForSelector('[data-detail]');
                await p.goBack(); await waitClosed(p);
                await p.$eval('#open-remote', el => { el.disabled = true; });
                const count = received.filter(r => r.path === '/drawer').length;
                await p.goForward();
                await p.waitForFunction(() => window.invalids || !document.querySelector('[data-drawer]').hidden);
                assert.equal(await isOpen(p), false);
                assert.equal(await p.evaluate(() => window.invalids), 1);
                assert.equal(new URLSearchParams(await query(p)).get('drawer-url'), null);
                assert.equal(received.filter(r => r.path === '/drawer').length, count);
            } finally { await p.close(); }
        });

        await t.test('本页打开：本地与远程都带足身份，关闭回退自建条目', async () => {
            const p = await setup();
            await p.click('#open-a'); await waitOpen(p);
            assert.equal(new URLSearchParams(await query(p)).get('drawer'), '#tpl-a');
            assert.equal(await content(p), 'A');
            await p.click('[data-drawer-close]'); await waitClosed(p);
            assert.equal(new URLSearchParams(await query(p)).get('drawer'), null);
            assert.equal(await p.evaluate(() => location.pathname), '/');

            const started = p.waitForResponse(response => response.url().includes('/drawer?id=1'));
            await p.click('#open-remote');
            assert.equal((await started).status(), 200);
            await p.waitForFunction(() => document.querySelector('[data-detail]')?.textContent === '1');
            // 远程条目保留 opener 的完整 path+query，刷新后才能恢复同一条记录。
            assert.equal(new URLSearchParams(await query(p)).get('drawer-url'), '/drawer?id=1&kind=edit');
            await p.click('[data-drawer-close]'); await waitClosed(p);
            assert.equal(new URLSearchParams(await query(p)).get('drawer-url'), null);
            assert.equal(await p.evaluate(() => location.pathname), '/');
            await p.close();
        });

        await t.test('首次访问带抽屉 URL 自动恢复：本地选择器与远程 data-drawer-src 匹配', async () => {
            const local = await setup('?drawer=%23tpl-b');
            await waitOpen(local);
            assert.equal(await content(local), 'B');
            // 直达恢复不写历史：关闭时禁止用 back 离开页面。
            await local.evaluate(() => { window.sameDocument = true; });
            await local.click('[data-drawer-close]');
            await waitClosed(local);
            assert.equal(await local.evaluate(() => window.sameDocument), true);
            await local.close();

            const remote = await setup('?drawer-url=' + encodeURIComponent('/drawer?id=1&kind=edit'));
            await remote.waitForFunction(() => document.querySelector('[data-detail]')?.textContent === '1');
            assert.equal(await isOpen(remote), true);
            // 直达恢复不得再写一条历史：关闭时原地清除参数且不离站。
            await remote.evaluate(() => { window.sameDocument = true; });
            await remote.click('[data-drawer-close]'); await waitClosed(remote);
            assert.equal(await remote.evaluate(() => window.sameDocument), true);
            assert.equal(await remote.evaluate(() => location.pathname), '/');
            assert.equal(new URLSearchParams(await query(remote)).get('drawer-url'), null);
            await remote.close();
        });

        await t.test('后退关闭、前进重开，抽屉内连续切换不串内容', async () => {
            const p = await setup();
            await p.click('#open-a'); await waitOpen(p);
            await p.goBack(); await waitClosed(p);
            assert.equal(new URLSearchParams(await query(p)).get('drawer'), null);
            await p.goForward(); await waitOpen(p);
            assert.equal(await content(p), 'A');

            // 抽屉已开时切换内容原地替换：后退回到打开抽屉之前，而不是上一个抽屉。
            await p.click('#switch-b');
            assert.equal(await content(p), 'B');
            assert.equal(new URLSearchParams(await query(p)).get('drawer'), '#tpl-b');
            await p.goBack(); await waitClosed(p);
            await p.goForward(); await waitOpen(p);
            assert.equal(await content(p), 'B');
            await p.close();
        });

        await t.test('直达 URL 的条目在切换内容后关闭仍只原地清理，离开页面不会发生', async () => {
            const p = await setup('?drawer=%23tpl-a');
            await waitOpen(p);
            await p.evaluate(() => { window.sameDocument = true; });
            await p.click('#switch-b');
            assert.equal(await content(p), 'B');
            assert.equal(await p.evaluate(() => history.state?.wbDrawer?.pushed), false);
            await p.click('[data-drawer-close]'); await waitClosed(p);
            assert.equal(await p.evaluate(() => window.sameDocument), true);
            assert.equal(await p.evaluate(() => location.pathname), '/');
            assert.equal(new URLSearchParams(await query(p)).get('drawer'), null);
            await p.close();
        });

        await t.test('失效记录提示并恢复列表，URL 参数被清除', async () => {
            const p = await setup('?drawer=%23gone');
            await p.waitForFunction(() => window.invalids === 1);
            assert.equal(await isOpen(p), false);
            assert.equal(new URLSearchParams(await query(p)).get('drawer'), null);
            assert.match(await p.evaluate(() => window.toasts[0]?.text || ''), /失效/);
            // 列表仍可用：随后打开一个真实抽屉。
            await p.click('#open-a'); await waitOpen(p);
            assert.equal(await content(p), 'A');
            await p.close();
        });

        await t.test('写成功关闭抽屉：URL 参数在可能的 reload 之前已清除', async () => {
            const p = await setup();
            await p.click('#open-a'); await waitOpen(p);
            assert.equal(new URLSearchParams(await query(p)).get('drawer'), '#tpl-a');
            await p.evaluate(() => {
                window.sameDocument = true;
                const form = document.createElement('form');
                form.setAttribute('data-write', '');
                form.setAttribute('data-write-close', '[data-drawer]');
                form.method = 'post';
                form.action = '/save';
                form.setAttribute('data-write-target', '#drawer-body');
                form.setAttribute('data-write-swap', 'innerHTML');
                form.innerHTML = '<input name="csrf_token" value="tok">';
                document.querySelector('[data-drawer-body]').appendChild(form);
                form.requestSubmit();
            });
            await waitClosed(p);
            // 同步收尾：不依赖异步 back()，关闭后立刻就不带抽屉参数。
            assert.equal(await p.evaluate(() => window.sameDocument), true);
            assert.equal(new URLSearchParams(await query(p)).get('drawer'), null);
            assert.equal(await p.evaluate(() => location.pathname), '/');
            await p.close();
        });

        await t.test('关闭后立即重开：历史回退不得关掉新抽屉', async () => {
            const p = await setup();
            for (let i = 0; i < 5; i++) {
                await p.click('#open-a');
                await waitOpen(p);
                // 同一任务里先触发 close 的 history.back()，再点 B；回退事件稍后才到。
                const trace = await p.evaluate(() => {
                    const state = () => ({
                        hidden: document.querySelector('[data-drawer]').hidden,
                        content: document.querySelector('[data-drawer-body] [data-content]')?.textContent || '',
                        title: document.querySelector('[data-drawer] [data-drawer-title]')?.textContent || '',
                        search: location.search,
                        state: history.state,
                    });
                    const before = state();
                    document.querySelector('[data-drawer-close]').click();
                    const afterClose = state();
                    // 抽屉内的切换入口不在 inert 背景内；关闭回退尚未收尾时切到 B。
                    document.querySelector('#switch-b').click();
                    return { before, afterClose, afterB: state(), hasSwitch: !!document.querySelector('#switch-b') };
                });
                try {
                    await p.waitForFunction(() => {
                        const content = document.querySelector('[data-drawer-body] [data-content]');
                        return !document.querySelector('[data-drawer]').hidden && content?.textContent === 'B';
                    }, { timeout: 3000 });
                } catch (e) {
                    const state = await p.evaluate(() => {
                        const drawer = document.querySelector('[data-drawer]');
                        const content = document.querySelector('[data-drawer-body] [data-content]');
                        return {
                            hidden: drawer?.hidden,
                            content: content?.textContent,
                            title: document.querySelector('[data-drawer] [data-drawer-title]')?.textContent,
                            search: location.search,
                            state: history.state,
                        };
                    });
                    throw new Error('立即重开未稳定：' + JSON.stringify({ state, trace })
                        + '；toast=' + JSON.stringify(await p.evaluate(() => window.toasts)));
                }
                await new Promise(resolve => setTimeout(resolve, 250));
                assert.equal(await isOpen(p), true, `第 ${i + 1} 次：回退事件关掉了新抽屉`);
                assert.equal(await content(p), 'B', `第 ${i + 1} 次：回退事件恢复了旧内容`);
                assert.equal(new URLSearchParams(await query(p)).get('drawer'), '#tpl-b');
                await p.click('[data-drawer-close]');
                await waitClosed(p);
            }
            await p.close();
        });

        await t.test('关闭抽屉后远程迟到响应不重开旧抽屉', async () => {
            // 关闭后没有新开抽屉：迟到的旧响应既不能落地内容，也不能重开外壳。
            const idle = await setup();
            const slow = idle.waitForRequest(request => request.url().includes('delay=250'));
            await idle.evaluate(() => document.querySelector('#open-remote').setAttribute('data-drawer-src', '/drawer?id=old&kind=edit&delay=250'));
            await idle.click('#open-remote'); await slow;
            await idle.keyboard.press('Escape'); await waitClosed(idle);
            await new Promise(resolve => setTimeout(resolve, 400));
            assert.equal(await isOpen(idle), false);
            assert.equal(await idle.$eval('[data-drawer-body]', node => node.children.length), 0);
            assert.equal(new URLSearchParams(await query(idle)).get('drawer-url'), null);
            await idle.close();

            // 关闭后立刻打开另一个抽屉：旧响应的参数不得覆盖新内容。
            const p = await setup();
            const older = p.waitForRequest(request => request.url().includes('delay=250'));
            await p.evaluate(() => document.querySelector('#open-remote').setAttribute('data-drawer-src', '/drawer?id=old&kind=edit&delay=250'));
            await p.click('#open-remote'); await older;
            await p.keyboard.press('Escape'); await waitClosed(p);
            await p.click('#open-remote-2');
            await p.waitForFunction(() => document.querySelector('[data-detail]')?.textContent === '2');
            await new Promise(resolve => setTimeout(resolve, 400));
            assert.equal(await isOpen(p), true);
            assert.equal(await content(p), '2');
            assert.equal(new URLSearchParams(await query(p)).get('drawer-url'), '/drawer?id=2&kind=edit');
            await p.close();
        });
    } finally {
        await browser.close();
        await new Promise(resolve => server.close(resolve));
    }
});
