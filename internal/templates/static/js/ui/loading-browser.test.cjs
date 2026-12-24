const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const puppeteer = require('/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

// 公共控件属主在 pkg/view/ui；进度由 request-progress.js 维护，失败提示由 request.js 处理，
// 后台与工作台共用这一份，不再从 admin.js 加载第二套实现。
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');

// 四套忙碌实现收敛后的真实收尾矩阵：正常、4xx、5xx、超时、断开、并发、控件移除。
test('加载态：进度条、aria-busy 与按钮在全部出口收尾', async t => {
    const received = [];
    const server = http.createServer(async (req, res) => {
        let body = '';
        for await (const chunk of req) body += chunk;
        const url = new URL(req.url, 'http://localhost');
        received.push({ path: url.pathname, url: req.url });
        if (url.pathname === '/') { res.setHeader('Content-Type', 'text/html'); res.end('<html><body></body></html>'); return; }
        if (url.pathname === '/network') { req.socket.destroy(); return; }
        await new Promise(resolve => setTimeout(resolve, Number(url.searchParams.get('delay')) || 0));
        const status = url.pathname.match(/^\/status\/(\d+)$/);
        res.statusCode = status ? Number(status[1]) : 200;
        res.setHeader('Content-Type', 'text/html; charset=utf-8');
        if (url.pathname === '/status/503') res.end('<p>private</p>');
        else if (status) res.end('<div role="alert" data-ui-error>rejected</div>');
        else if (url.pathname === '/read') res.end('<p id="thing">read</p>');
        else res.end('<p id="thing">saved</p>');
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const origin = `http://127.0.0.1:${server.address().port}`;
    const browser = await puppeteer.launch({ executablePath: '/usr/bin/google-chrome', headless: true,
        args: ['--no-sandbox', '--disable-gpu'] });
    try {
        async function setup({ progress = true, form = true } = {}) {
            const p = await browser.newPage();
            await p.setViewport({ width: 1280, height: 900 });
            await p.goto(origin);
            await p.setContent(`<meta name="csrf-token" content="tok">${progress ? '<div data-request-progress data-msg-error="Failed" data-msg-network="Offline" data-msg-timeout="Timed out" hidden></div>' : ''}
<section data-write-host>${form ? '<form id="f" method="post" action="/save" data-write-target="#result" data-write-swap="innerHTML" data-write><input name="title" value="keep"><input name="csrf_token" value="tok"><div data-write-status hidden></div><button type="submit" id="save">save</button></form>' : ''}<div id="result">original</div></section>
<button id="read" type="button" data-read-src="/read" data-read-target="#result" data-read-swap="innerHTML">read</button>`);
            await p.evaluate(() => {
                window.toasts = []; window.finals = 0;
                window.WBUI = { toast: (text, options) => window.toasts.push({ text, type: options.type }) };
                document.addEventListener('wb:request-end', () => window.finals++);
            });
            for (const name of ['_util','primitives','request','native-form','request-progress','tabs','read','index']) {
                await p.addScriptTag({ content: fs.readFileSync(path.join(UI_SRC, name+'.js'), 'utf8') });
            }
            return p;
        }
        const snapshot = p => p.evaluate(() => ({
            busy: Array.from(document.querySelectorAll('[aria-busy]')).map(node => node.id || node.tagName),
            progress: !!(document.querySelector('[data-request-progress]') && !document.querySelector('[data-request-progress]').hidden),
            save: document.querySelector('#save') ? document.querySelector('#save').disabled : null,
            result: document.querySelector('#result')?.textContent,
        }));
        async function settle(p, finals = 1) {
            await p.waitForFunction(n => window.finals >= n, { timeout: 4000 }, finals);
            await p.waitForFunction(() => !document.querySelector('[data-request-progress]') ||
                document.querySelector('[data-request-progress]').hidden, { timeout: 4000 });
            // 收尾是 finally 后的微任务与样式类移除，再等一轮宏任务。
            await p.evaluate(() => new Promise(resolve => setTimeout(resolve, 20)));
        }

        await t.test('正常、4xx、5xx、断开、超时：忙碌态全部解除，进度条隐藏，按钮恢复', async () => {
            for (const [target, expect] of [['/save', 'saved'], ['/status/422', 'original'], ['/status/500', 'original'], ['/status/503', 'original'], ['/network', 'original']]) {
                const p = await setup();
                await p.evaluate(target => {
                    document.querySelector('#f').setAttribute('action', target);
                    document.querySelector('#f').requestSubmit();
                }, target);
                await settle(p);
                const s = await snapshot(p);
                assert.deepEqual(s.busy, [], target);
                assert.equal(s.progress, false, target);
                assert.equal(s.save, false, target);
                assert.equal(s.result, expect, target);
                const expected = target === '/save' ? '' : target === '/network' ? 'Offline'
                    : target === '/status/503' ? 'Failed' : 'rejected';
                assert.equal(await p.$eval('[data-write-status]', el => el.textContent), expected, target);
                await p.close();
            }
            const timeout = await setup();
            await timeout.evaluate(() => {
                const timer = window.setTimeout;
                window.setTimeout = (fn, ms, ...args) => timer(fn, ms === 30000 ? 30 : ms, ...args);
                document.querySelector('#f').setAttribute('action', '/save?delay=200');
                document.querySelector('#f').requestSubmit();
            });
            await settle(timeout);
            const s = await snapshot(timeout);
            assert.deepEqual(s.busy, []);
            assert.equal(s.progress, false);
            assert.equal(s.save, false);
            assert.equal(await timeout.$eval('[data-write-status]', el => el.textContent), 'Timed out');
            await timeout.close();
        });

        await t.test('页面离开取消与控件移除后仍收尾，无残留 aria-busy', async () => {
            const p = await setup();
            await p.evaluate(() => {
                document.querySelector('#f').setAttribute('action', '/save?delay=200');
                document.querySelector('#f').requestSubmit();
            });
            await p.waitForFunction(() => document.querySelector('#f').getAttribute('aria-busy') === 'true');
            await p.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pagehide')));
            await settle(p);
            assert.deepEqual((await snapshot(p)).busy, []);

            // 移除整块宿主：在途请求的 finally 仍在文档级监听器上执行。
            const removed = await setup();
            await removed.evaluate(() => {
                document.querySelector('#f').setAttribute('action', '/save?delay=150');
                document.querySelector('#f').requestSubmit();
                document.querySelector('#f').remove();
            });
            await settle(removed);
            const s = await snapshot(removed);
            assert.deepEqual(s.busy, []);
            assert.equal(s.progress, false);
            assert.equal(s.result, 'original');
            await p.close(); await removed.close();
        });

        await t.test('并发请求只显示一条进度，最后一个收尾才隐藏', async () => {
            const p = await setup();
            await p.evaluate(() => {
                document.querySelector('#f').setAttribute('action', '/save?delay=200');
                document.body.insertAdjacentHTML('beforeend', '<button id="slow" type="button" data-read-src="/read?delay=300" data-read-target="#result" data-read-swap="innerHTML">slow</button>');
                document.querySelector('#f').requestSubmit();
                document.querySelector('#slow').click();
            });
            await p.waitForFunction(() => window.finals === 1);
            assert.equal((await snapshot(p)).progress, true);
            assert.equal(await p.evaluate(() => document.querySelector('#f').getAttribute('aria-busy')), null);
            await settle(p, 2);
            const s = await snapshot(p);
            assert.equal(s.progress, false);
            assert.deepEqual(s.busy, []);
            await p.close();
        });

        await t.test('没有进度节点的外壳：进度更新 no-op 且不报错', async () => {
            const p = await setup({ progress: false });
            const errors = [];
            p.on('pageerror', error => errors.push(error.message));
            await p.click('#read');
            await settle(p);
            assert.deepEqual(await snapshot(p).then(s => s.busy), []);
            assert.equal(await p.evaluate(() => document.querySelector('#result').textContent), 'read');
            assert.deepEqual(errors, []);
            await p.close();
        });
    } finally {
        await browser.close();
        await new Promise(resolve => server.close(resolve));
    }
});
