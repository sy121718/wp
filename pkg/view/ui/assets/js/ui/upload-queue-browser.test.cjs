const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const UI_DIR = path.join(__dirname);
const CSS_PATH = path.join(__dirname, '../../css/ui.min.css');

test('B 组：上传队列重复/同名不同文件独立身份、XSS 文件名纯文本、不定进度、取消丢弃迟到响应、失败重试与 objectURL 回收', async () => {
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
            WBUI.uploadQueue.setTransport((file, ctx) => {
                return new Promise((resolve) => {
                    gates.push({ name: file.name, size: file.size, signal: ctx.signal, resolve });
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

            // 1. 第 1 项成功；第 2 项失败后重试成功；第 3 项取消后迟到成功被忽略；第 4 项移除并回收 objectURL。
            gates[0].resolve({ ok: true });
            gates[1].resolve({ ok: false, message: '服务端拒绝' });
            await new Promise(r => setTimeout(r, 20));
            const s0 = rows[0].getAttribute('data-uq-status');
            const s1Err = rows[1].getAttribute('data-uq-status') === 'error' && rows[1].querySelector('.uq-status').textContent.includes('服务端拒绝');

            // 重试第 2 项。
            rows[1].querySelector('[data-uq-retry]').click();
            await new Promise(r => setTimeout(r, 20));
            gates[4].resolve({ ok: true });
            await new Promise(r => setTimeout(r, 20));
            const s1RetryOk = rows[1].getAttribute('data-uq-status') === 'success';

            // 取消第 3 项并放行迟到成功响应（应仍保持 cancelled）。
            rows[2].querySelector('[data-uq-cancel]').click();
            const aborted = gates[2].signal.aborted === true;
            gates[2].resolve({ ok: true });
            await new Promise(r => setTimeout(r, 20));
            const s2StillCancelled = rows[2].getAttribute('data-uq-status') === 'cancelled';

            // 移除第 4 项，确认 objectURL 已回收。
            rows[3].querySelector('[data-uq-remove]').click();
            const removedCount = document.querySelectorAll('[data-uq-uid]').length;
            const revokedImg = revoked.includes('blob:mock/1');

            URL.createObjectURL = origCreate;
            URL.revokeObjectURL = origRevoke;
            return { uniqueUIDs, orderOk, xssSafe, indeterminateOk, s0, s1Err, s1RetryOk, aborted, s2StillCancelled, removedCount, revokedImg };
        });

        assert.deepEqual(res, {
            uniqueUIDs: true,
            orderOk: true,
            xssSafe: true,
            indeterminateOk: true,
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

test('B 组：未含上传队列的页面不会通过 lazy-controls 请求 upload_queue.js', () => {
    const repoRoot = path.join(__dirname, '../../../../../..');
    const lazySrc = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/src/js/ui/lazy-controls.ts'), 'utf8');
    assert.ok(lazySrc.includes("selector: '[data-upload-queue]'"));
    const bundleSrc = fs.readFileSync(path.join(repoRoot, 'internal/templates/src/js/admin-ui-bundle.ts'), 'utf8');
    assert.equal(bundleSrc.includes('upload_queue'), false);
});
