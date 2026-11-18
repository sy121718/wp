const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const puppeteer = require('/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

// 公共控件属主在 pkg/view/ui；进度与失败提示的属主是公共控件 htmx-progress.js，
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
        if (status) res.end('<div role="alert" data-ui-error>rejected</div>');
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
            await p.setContent(`<meta name="csrf-token" content="tok">${progress ? '<div data-hx-progress hidden></div>' : ''}
<section data-write-host>${form ? '<form id="f" hx-post="/save" hx-target="#result" hx-swap="innerHTML" hx-sync="this:drop" hx-disable="findAll button:not(:disabled)" data-write><input name="title" value="keep"><input name="csrf_token" value="tok"><div data-write-status hidden></div><button type="submit" id="save">save</button></form>' : ''}<div id="result">original</div></section>
<button id="read" type="button" hx-get="/read" hx-target="#result" hx-swap="innerHTML">read</button>`);
            await p.addScriptTag({ content: fs.readFileSync(path.join(UI_SRC, 'htmx.min.js'), 'utf8') });
            await p.evaluate(() => {
                window.toasts = []; window.finals = 0;
                window.WBUI = { toast: (text, options) => window.toasts.push({ text, type: options.type }) };
                document.addEventListener('htmx:finally:request', () => window.finals++);
            });
            for (const file of [path.join(UI_SRC, 'write-base.js'), path.join(UI_SRC, 'htmx-bridge.js'), path.join(UI_SRC, 'htmx-progress.js')]) {
                await p.addScriptTag({ content: fs.readFileSync(file, 'utf8') });
            }
            await p.evaluate(() => htmx.process(document.body));
            return p;
        }
        const snapshot = p => p.evaluate(() => ({
            busy: Array.from(document.querySelectorAll('[aria-busy]')).map(node => node.id || node.tagName),
            progress: !!(document.querySelector('[data-hx-progress]') && !document.querySelector('[data-hx-progress]').hidden),
            save: document.querySelector('#save') ? document.querySelector('#save').disabled : null,
            result: document.querySelector('#result')?.textContent,
        }));
        async function settle(p, finals = 1) {
            await p.waitForFunction(n => window.finals >= n, { timeout: 4000 }, finals);
            await p.waitForFunction(() => !document.querySelector('[data-hx-progress]') ||
                document.querySelector('[data-hx-progress]').hidden, { timeout: 4000 });
            // 收尾是 finally 后的微任务与样式类移除，再等一轮宏任务。
            await p.evaluate(() => new Promise(resolve => setTimeout(resolve, 20)));
        }

        await t.test('正常、4xx、5xx、断开、超时：忙碌态全部解除，进度条隐藏，按钮恢复', async () => {
            for (const [target, expect] of [['/save', 'saved'], ['/status/422', 'original'], ['/status/500', 'original'], ['/network', 'original']]) {
                const p = await setup();
                await p.evaluate(target => {
                    document.querySelector('#f').setAttribute('hx-post', target);
                    htmx.process(document.querySelector('#f'));
                    document.querySelector('#f').requestSubmit();
                }, target);
                await settle(p);
                const s = await snapshot(p);
                assert.deepEqual(s.busy, [], target);
                assert.equal(s.progress, false, target);
                assert.equal(s.save, false, target);
                assert.equal(s.result, expect, target);
                await p.close();
            }
            const timeout = await setup();
            await timeout.evaluate(() => {
                htmx.config.defaultTimeout = 30;
                document.querySelector('#f').setAttribute('hx-post', '/save?delay=200');
                htmx.process(document.querySelector('#f'));
                document.querySelector('#f').requestSubmit();
            });
            await settle(timeout);
            const s = await snapshot(timeout);
            assert.deepEqual(s.busy, []);
            assert.equal(s.progress, false);
            assert.equal(s.save, false);
            await timeout.close();
        });

        await t.test('取消（htmx:abort）与控件移除后仍收尾，无残留 aria-busy', async () => {
            const p = await setup();
            await p.evaluate(() => {
                document.querySelector('#f').setAttribute('hx-post', '/save?delay=200');
                htmx.process(document.querySelector('#f'));
                document.querySelector('#f').requestSubmit();
            });
            await p.waitForFunction(() => document.querySelector('#f').getAttribute('aria-busy') === 'true');
            await p.evaluate(() => document.querySelector('#f').dispatchEvent(new CustomEvent('htmx:abort')));
            await settle(p);
            assert.deepEqual((await snapshot(p)).busy, []);

            // 移除整块宿主：在途请求的 finally 仍在文档级监听器上执行。
            const removed = await setup();
            await removed.evaluate(() => {
                document.querySelector('#f').setAttribute('hx-post', '/save?delay=150');
                htmx.process(document.querySelector('#f'));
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
                document.querySelector('#f').setAttribute('hx-post', '/save?delay=200');
                htmx.process(document.querySelector('#f'));
                document.body.insertAdjacentHTML('beforeend', '<button id="slow" type="button" hx-get="/read?delay=300" hx-target="#result" hx-swap="innerHTML">slow</button>');
                htmx.process(document.querySelector('#slow'));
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
