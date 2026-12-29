const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const UI_DIR = path.join(__dirname);
const CSS_PATH = path.join(__dirname, '../../css/ui.min.css');

test('B 组：上传队列重复/同名不同文件独立身份、XSS 文件名纯文本、不定/可测进度、取消丢弃迟到响应、失败重试与 objectURL 回收', async () => {
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true,
        args: ['--no-sandbox']
    });
    try {
        const page = await browser.newPage();
        await page.setContent(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="csrf-token" content="t-csrf"><style>${fs.readFileSync(CSS_PATH, 'utf8')}</style></head><body>
            <div class="uq" id="uq-host" data-upload-queue data-uq-action="/mock/upload" data-uq-field="file"
                 data-uq-msg-pending="等待中" data-uq-msg-uploading="上传中…" data-uq-msg-success="已完成"
                 data-uq-msg-error="失败" data-uq-msg-cancelled="已取消（服务端可能仍在处理）"
                 data-uq-msg-retry="重试" data-uq-msg-cancel="取消" data-uq-msg-remove="移除">
                <div class="uq-drop" data-uq-drop>
                    <label class="btn btn-sm uq-pick-label" for="uq-file">选择文件</label>
                    <input type="file" id="uq-file" class="uq-input" data-uq-input multiple>
                </div>
                <ul class="uq-list" data-uq-list role="list" aria-live="polite" hidden></ul>
            </div>
        </body></html>`);

        for (const f of ['_util.js', 'upload_queue.js']) {
            await page.addScriptTag({ path: path.join(UI_DIR, f) });
        }

        const res = await page.evaluate(async () => {
            const revoked = [];
            const origCreate = URL.createObjectURL.bind(URL);
            const origRevoke = URL.revokeObjectURL.bind(URL);
            let urlCounter = 0;
            URL.createObjectURL = () => 'blob:mock/' + (++urlCounter);
            URL.revokeObjectURL = (u) => { revoked.push(u); };

            const gates = [];
            WBUI.uploadQueue.setTransport(document.getElementById('uq-host'), (file, ctx) => {
                return new Promise((resolve) => {
                    gates.push({ name: file.name, size: file.size, signal: ctx.signal, action: ctx.action, onProgress: ctx.onProgress, resolve });
                });
            });

            WBUI.scan(document);
            const input = document.getElementById('uq-file');
            const feed = (files) => {
                const dt = new DataTransfer();
                files.forEach(f => dt.items.add(f));
                input.files = dt.files;
                input.dispatchEvent(new Event('change', { bubbles: true }));
            };

            const dup = new File(['abc'], 'dup.txt', { type: 'text/plain' });
            const sameNameOther = new File(['different-content'], 'dup.txt', { type: 'text/plain' });
            const xssFile = new File(['png'], '<img src=x onerror=alert(1)>.png', { type: 'image/png' });
            feed([dup, dup, sameNameOther, xssFile]);
            await new Promise(r => setTimeout(r, 20));

            const rows = Array.from(document.querySelectorAll('[data-uq-uid]'));
            const uids = rows.map(r => r.getAttribute('data-uq-uid'));
            const uniqueUIDs = new Set(uids).size === 4;
            const orderOk = gates.length === 4 && gates[0].size === 3 && gates[1].size === 3 && gates[2].size === 17;
            const xssSafe = !document.querySelector('img[onerror]') && rows[3].querySelector('.uq-name').textContent === '<img src=x onerror=alert(1)>.png';
            const indeterminateOk = !rows[0].querySelector('progress').hasAttribute('value');

            // 可测进度上报。
            gates[0].onProgress(50, 100);
            const detProg = rows[0].querySelector('progress');
            const determinateOk = detProg.value === 50 && detProg.max === 100;

            // 在途时切换 data-uq-action，不篡改已发起尝试；重试才使用新 action。
            const host = document.getElementById('uq-host');
            host.setAttribute('data-uq-action', '/mock/upload?mode=next');

            // 第 1 项成功；第 2 项失败后重试使用新 action 并成功；第 3 项取消后迟到成功被忽略；第 4 项移除并回收 objectURL。
            gates[0].resolve({ ok: true });
            gates[1].resolve({ ok: false, message: '服务端拒绝' });
            await new Promise(r => setTimeout(r, 20));
            const s0 = rows[0].getAttribute('data-uq-status');
            const s1Err = rows[1].getAttribute('data-uq-status') === 'error' && rows[1].querySelector('.uq-status').textContent.includes('服务端拒绝');
            const inflightUnchanged = gates[0].action === '/mock/upload' && gates[2].action === '/mock/upload';

            rows[1].querySelector('[data-uq-retry]').click();
            await new Promise(r => setTimeout(r, 20));
            const retryUsedNewAction = gates[4].action === '/mock/upload?mode=next';
            gates[4].resolve({ ok: true });
            await new Promise(r => setTimeout(r, 20));
            const s1RetryOk = rows[1].getAttribute('data-uq-status') === 'success';

            rows[2].querySelector('[data-uq-cancel]').click();
            const aborted = gates[2].signal.aborted === true;
            gates[2].resolve({ ok: true });
            await new Promise(r => setTimeout(r, 20));
            const s2StillCancelled = rows[2].getAttribute('data-uq-status') === 'cancelled';

            rows[3].querySelector('[data-uq-remove]').click();
            const removedCount = document.querySelectorAll('[data-uq-uid]').length;
            const revokedImg = revoked.includes('blob:mock/1');

            URL.createObjectURL = origCreate;
            URL.revokeObjectURL = origRevoke;
            return {
                uniqueUIDs, orderOk, xssSafe, indeterminateOk, determinateOk,
                inflightUnchanged, retryUsedNewAction,
                s0, s1Err, s1RetryOk, aborted, s2StillCancelled, removedCount, revokedImg
            };
        });

        assert.deepEqual(res, {
            uniqueUIDs: true,
            orderOk: true,
            xssSafe: true,
            indeterminateOk: true,
            determinateOk: true,
            inflightUnchanged: true,
            retryUsedNewAction: true,
            s0: 'success',
            s1Err: true,
            s1RetryOk: true,
            aborted: true,
            s2StillCancelled: true,
            removedCount: 3,
            revokedImg: true
        });
    } finally {
        await browser.close();
    }
});

test('B 组：默认传输严格校验响应协议（拒 HTML/空体/畸形 JSON/缺 code/缺 data/状态冲突/X-UI-Action/重定向/超限零请求无重试）', async () => {
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true,
        args: ['--no-sandbox']
    });
    try {
        const page = await browser.newPage();
        const hits = [];
        await page.setRequestInterception(true);
        page.on('request', (req) => {
            const url = req.url();
            if (!url.includes('http://127.0.0.1:19999/upload')) { return req.continue(); }
            hits.push(url);
            const caseName = new URL(url).searchParams.get('case');
            switch (caseName) {
                case 'html':
                    return req.respond({ status: 200, contentType: 'text/html', body: '<html>Login</html>' });
                case 'empty':
                    return req.respond({ status: 200, contentType: 'application/json', body: '' });
                case 'malformed':
                    return req.respond({ status: 200, contentType: 'application/json', body: '{bad' });
                case 'nocode':
                    return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ message: 'ok', data: { name: 'a' } }) });
                case 'mismatch':
                    return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 201, message: 'ok', data: { name: 'a' } }) });
                case 'nodata':
                    return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 200, message: 'ok' }) });
                case 'noid':
                    return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 200, message: 'ok', data: { name: 'a' } }) });
                case 'action':
                    return req.respond({ status: 200, contentType: 'application/json', headers: { 'X-UI-Action': '1' }, body: JSON.stringify({ code: 200, message: 'ok', data: { name: 'a' } }) });
                case 'redirect':
                    return req.respond({ status: 302, headers: { location: 'http://127.0.0.1:19999/login' }, body: '' });
                case 'conflict':
                    return req.respond({ status: 409, contentType: 'application/json', body: JSON.stringify({ code: 409, message: 'conflict' }) });
                default:
                    return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 200, message: 'ok', data: { id: 42, name: 'a.txt' } }) });
            }
        });

        await page.goto('about:blank');
        await page.setRequestInterception(true);
        // 用拦截根文档保证 same-origin 为 http://127.0.0.1:19999。
        page.removeAllListeners('request');
        hits.length = 0;
        page.on('request', (req) => {
            const url = req.url();
            if (url === 'http://127.0.0.1:19999/page') {
                return req.respond({
                    status: 200,
                    contentType: 'text/html; charset=utf-8',
                    body: `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="csrf-token" content="t-csrf"></head><body>
                        <div class="uq" id="uq" data-upload-queue data-uq-action="/upload?case=ok" data-uq-max-bytes="10">
                            <input type="file" id="in" name="doc" data-uq-input multiple>
                            <ul data-uq-list hidden></ul>
                        </div>
                    </body></html>`
                });
            }
            if (url.startsWith('http://127.0.0.1:19999/upload')) {
                hits.push(url);
                const caseName = new URL(url).searchParams.get('case');
                switch (caseName) {
                    case 'html': return req.respond({ status: 200, contentType: 'text/html', body: '<html>Login</html>' });
                    case 'empty': return req.respond({ status: 200, contentType: 'application/json', body: '' });
                    case 'malformed': return req.respond({ status: 200, contentType: 'application/json', body: '{bad' });
                    case 'nocode': return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ message: 'ok', data: { name: 'a' } }) });
                    case 'mismatch': return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 201, message: 'ok', data: { name: 'a' } }) });
                    case 'nodata': return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 200, message: 'ok' }) });
                    case 'noid': return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 200, message: 'ok', data: { name: 'a' } }) });
                    case 'action': return req.respond({ status: 200, contentType: 'application/json', headers: { 'X-UI-Action': '1' }, body: JSON.stringify({ code: 200, message: 'ok', data: { name: 'a' } }) });
                    case 'redirect': return req.respond({ status: 302, headers: { location: 'http://127.0.0.1:19999/login' }, body: '' });
                    case 'conflict': return req.respond({ status: 409, contentType: 'application/json', body: JSON.stringify({ code: 409, message: 'conflict' }) });
                    default: return req.respond({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 200, message: 'ok', data: { id: 42, name: 'a.txt' } }) });
                }
            }
            return req.continue();
        });

        await page.goto('http://127.0.0.1:19999/page', { waitUntil: 'load' });
        for (const f of ['_util.js', 'upload_queue.js']) {
            await page.addScriptTag({ path: path.join(UI_DIR, f) });
        }

        const out = await page.evaluate(async () => {
            WBUI.scan(document);
            const uq = document.getElementById('uq');
            const input = document.getElementById('in');
            const list = uq.querySelector('[data-uq-list]');

            const runCase = async (caseName, size, requireId = false, actionOverride = null) => {
                list.replaceChildren();
                uq.setAttribute('data-uq-action', actionOverride || ('/upload?case=' + caseName));
                if (requireId) uq.setAttribute('data-uq-require-id', '1');
                else uq.removeAttribute('data-uq-require-id');
                const dt = new DataTransfer();
                dt.items.add(new File([new Uint8Array(size)], caseName + '.txt', { type: 'text/plain' }));
                input.files = dt.files;
                input.dispatchEvent(new Event('change', { bubbles: true }));
                // 真实 Chromium 的请求拦截由另一个进程响应，等待队列进入终态。
                const deadline = performance.now() + 5000;
                while (!['success', 'error'].includes(list.lastElementChild?.getAttribute('data-uq-status'))) {
                    if (performance.now() > deadline) throw new Error(caseName + ' 未进入上传终态');
                    await new Promise(requestAnimationFrame);
                }
                const row = list.lastElementChild;
                return {
                    status: row.getAttribute('data-uq-status'),
                    hasRetry: !!row.querySelector('[data-uq-retry]')
                };
            };

            const res = {};
            for (const c of ['html', 'empty', 'malformed', 'nocode', 'mismatch', 'nodata', 'action', 'redirect', 'conflict']) {
                res[c] = await runCase(c, 5);
            }
            res.noid = await runCase('noid', 5, true);
            res.crossOrigin = await runCase('cross', 5, false, 'https://other.example/upload');
            res.exactLimit = await runCase('ok', 10);
            res.overLimit = await runCase('ok', 11);
            return res;
        });

        for (const bad of ['html', 'empty', 'malformed', 'nocode', 'mismatch', 'nodata', 'action', 'redirect', 'conflict', 'noid', 'crossOrigin']) {
            assert.equal(out[bad].status, 'error', bad + ' must fail');
        }
        assert.equal(out.exactLimit.status, 'success', 'exact limit must pass');
        assert.equal(out.overLimit.status, 'error', 'over limit +1B must fail');
        assert.equal(out.overLimit.hasRetry, false, 'over limit must NOT show retry button');
        assert.equal(hits.filter(u => u.includes('other.example')).length, 0, 'cross-origin must not request');
        // 10 个坏协议 + 1 个恰好上限 = 11 次请求（overLimit 与 crossOrigin 均 0 请求）。
        assert.equal(hits.length, 11, 'hits=' + JSON.stringify(hits));
    } finally {
        await browser.close();
    }
});

test('B 组：同一上传宿主初始加十轮重挂双 scan 单次 POST，在途销毁取消旧请求且迟到响应不污染新实例，缺结构不占挂载资格', async () => {
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true,
        args: ['--no-sandbox']
    });
    try {
        const page = await browser.newPage();
        await page.setContent(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="csrf-token" content="t-csrf"></head><body>
            <div class="uq" id="uq-host" data-upload-queue data-uq-action="/upload">
                <input type="file" id="uq-in" name="file" data-uq-input>
                <ul data-uq-list hidden></ul>
            </div>
        </body></html>`);
        for (const f of ['_util.js', 'upload_queue.js']) {
            await page.addScriptTag({ path: path.join(UI_DIR, f) });
        }

        const res = await page.evaluate(async () => {
            const revoked = [];
            const origCreate = URL.createObjectURL.bind(URL);
            const origRevoke = URL.revokeObjectURL.bind(URL);
            let urlSeq = 0;
            URL.createObjectURL = () => 'blob:remount/' + (++urlSeq);
            URL.revokeObjectURL = (u) => revoked.push(u);

            const calls = [];
            WBUI.uploadQueue.setTransport(document.getElementById('uq-host'), (file, ctx) => {
                return new Promise((resolve) => {
                    calls.push({ name: file.name, signal: ctx.signal, resolve });
                });
            });

            // 1. 缺 [data-uq-list] 的初始化失败不得占用挂载资格。
            const partial = document.createElement('div');
            partial.setAttribute('data-upload-queue', '');
            const partialInput = document.createElement('input');
            partialInput.type = 'file';
            partialInput.setAttribute('data-uq-input', '');
            partial.appendChild(partialInput);
            document.body.appendChild(partial);
            WBUI.scan(partial);
            const notEnhancedWhenIncomplete = !partial.hasAttribute('data-uq-enhanced');
            const partialList = document.createElement('ul');
            partialList.setAttribute('data-uq-list', '');
            partial.appendChild(partialList);
            WBUI.scan(partial);
            const enhancedAfterComplete = partial.hasAttribute('data-uq-enhanced');
            WBUI.dispose(partial);
            partial.remove();

            // 2. 初始 + 10 轮同一节点 dispose → 摘除 → 放回 → 双 scan → 选文件，每轮恰发 1 次请求并成功。
            const root = document.getElementById('uq-host');
            WBUI.scan(root);
            const rounds = [];
            for (let i = 0; i <= 10; i++) {
                const before = calls.length;
                if (i > 0) {
                    const parent = root.parentElement;
                    const next = root.nextSibling;
                    WBUI.dispose(root);
                    root.remove();
                    parent.insertBefore(root, next);
                    WBUI.scan(root);
                    WBUI.scan(root);
                }
                const inp = root.querySelector('[data-uq-input]');
                const dt = new DataTransfer();
                dt.items.add(new File(['img'], 'file' + i + '.png', { type: 'image/png' }));
                inp.files = dt.files;
                inp.dispatchEvent(new Event('change', { bubbles: true }));
                await new Promise(r => setTimeout(r, 10));
                const reqs = calls.length - before;
                // 偶数轮在 resolve 前测下一轮? 这里先完整完成，在途销毁单独在下面测。
                calls[calls.length - 1].resolve({ ok: true });
                await new Promise(r => setTimeout(r, 10));
                const ok = Array.from(root.querySelectorAll('[data-uq-status="success"]')).some(el => el.textContent.includes('file' + i + '.png'));
                const rowsCount = root.querySelectorAll('[data-uq-uid]').length;
                rounds.push({ i, reqs, ok, rowsCount });
            }

            // 3. 在途上传销毁后，新实例重挂；释放旧响应不得污染新实例，且旧 objectURL 已回收。
            const inflightStart = calls.length;
            const inp = root.querySelector('[data-uq-input]');
            const dtOld = new DataTransfer();
            dtOld.items.add(new File(['old'], 'stale-old.png', { type: 'image/png' }));
            inp.files = dtOld.files;
            inp.dispatchEvent(new Event('change', { bubbles: true }));
            await new Promise(r => setTimeout(r, 10));
            const oldCall = calls[inflightStart];

            WBUI.dispose(root);
            const oldAborted = oldCall.signal.aborted === true;
            const cleanedAfterDispose = root.querySelectorAll('[data-uq-uid]').length === 0 && !root.hasAttribute('data-uq-enhanced');
            WBUI.scan(root);

            const dtNew = new DataTransfer();
            dtNew.items.add(new File(['new'], 'fresh-new.png', { type: 'image/png' }));
            inp.files = dtNew.files;
            inp.dispatchEvent(new Event('change', { bubbles: true }));
            await new Promise(r => setTimeout(r, 10));
            // 释放旧响应（迟到成功），应被完全忽略。
            oldCall.resolve({ ok: true });
            await new Promise(r => setTimeout(r, 15));
            const staleIgnored = !root.textContent.includes('stale-old.png');
            calls[calls.length - 1].resolve({ ok: true });
            await new Promise(r => setTimeout(r, 15));
            const freshSucceeded = Array.from(root.querySelectorAll('[data-uq-status="success"]')).some(el => el.textContent.includes('fresh-new.png'));

            URL.createObjectURL = origCreate;
            URL.revokeObjectURL = origRevoke;
            return {
                notEnhancedWhenIncomplete,
                enhancedAfterComplete,
                allRoundsOk: rounds.every(r => r.reqs === 1 && r.ok && r.rowsCount === 1),
                oldAborted,
                cleanedAfterDispose,
                staleIgnored,
                freshSucceeded,
                revokedCount: revoked.length
            };
        });

        assert.equal(res.notEnhancedWhenIncomplete, true);
        assert.equal(res.enhancedAfterComplete, true);
        assert.equal(res.allRoundsOk, true);
        assert.equal(res.oldAborted, true);
        assert.equal(res.cleanedAfterDispose, true);
        assert.equal(res.staleIgnored, true);
        assert.equal(res.freshSucceeded, true);
        assert.ok(res.revokedCount >= 11, 'expected objectURLs revoked, got ' + res.revokedCount);
    } finally {
        await browser.close();
    }
});

test('B 组：未含上传队列的页面不会通过 lazy-controls 请求 upload_queue.js', () => {
    const repoRoot = path.join(__dirname, '../../../../../..');
    const lazySrc = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/src/js/ui/lazy-controls.ts'), 'utf8');
    assert.ok(lazySrc.includes("selector: '[data-upload-queue]'"));
    const bundleSrc = fs.readFileSync(path.join(repoRoot, 'internal/templates/src/js/admin-ui-bundle.ts'), 'utf8');
    assert.equal(bundleSrc.includes('upload_queue'), false);
});
