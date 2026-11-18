const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');

// 公共控件属主就在本目录。
const UI_SRC = __dirname;
const PUPPETEER_MODULE = process.env.GOWP_PUPPETEER_MODULE
    || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core';
const CHROME = process.env.GOWP_CHROME || '/usr/bin/google-chrome';

let puppeteer = null;
try {
    puppeteer = require(PUPPETEER_MODULE);
} catch (e) {
    puppeteer = null;
}
const skipReason = !puppeteer
    ? `缺少 puppeteer 模块（${PUPPETEER_MODULE}）`
    : (!fs.existsSync(CHROME) ? `缺少 Chrome（${CHROME}）` : false);

// 减少动效偏好下：抽屉开闭与焦点回归必须立即完成，不能依赖 transitionend。
test('减少动效偏好：抽屉开闭与焦点回归不依赖动画结束', { skip: skipReason }, async t => {
    const server = http.createServer((req, res) => {
        const url = new URL(req.url, 'http://localhost');
        if (url.pathname.startsWith('/ui/')) {
            res.setHeader('Content-Type', 'text/javascript; charset=utf-8');
            res.end(fs.readFileSync(path.join(UI_SRC, path.basename(url.pathname)), 'utf8'));
            return;
        }
        res.setHeader('Content-Type', 'text/html; charset=utf-8');
        res.end(`<!DOCTYPE html><html><head><style>
            /* 抽出该偏好的真实基准样式：位移过渡在减少动效下被关掉。 */
            .drawer { position: fixed; top: 0; right: 0; bottom: 0; width: 320px; background: #fff;
                      transform: translateX(100%); transition: transform 220ms ease; }
            .drawer[hidden], .drawer-mask[hidden] { display: none; }
            body.drawer-open .drawer { transform: translateX(0); }
            .drawer-mask { position: fixed; inset: 0; opacity: 0; transition: opacity 200ms ease; }
            body.drawer-open .drawer-mask { opacity: 1; }
            .drawer-close:focus-visible, .btn:focus-visible { outline: 2px solid #3d444f; outline-offset: 2px; }
            @media (prefers-reduced-motion: reduce) {
                .drawer, .drawer-mask { transition: none; }
            }
        </style></head><body>
        <button id="open" type="button" data-drawer-open="#tpl">打开抽屉</button>
        <template id="tpl"><p>抽屉内容</p><button id="inner" type="button">内层</button></template>
        <div class="drawer-mask" data-drawer-mask hidden></div>
        <aside class="drawer" data-drawer aria-hidden="true" hidden>
            <header><span data-drawer-title></span><button type="button" class="drawer-close" data-drawer-close>关闭</button></header>
            <div data-drawer-body></div>
        </aside>
        <script src="/ui/_util.js"></script>
        <script src="/ui/drawer.js"></script>
        <script>WBUI.scan(document);</script>
        </body></html>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const origin = `http://127.0.0.1:${server.address().port}`;
    const browser = await puppeteer.launch({ executablePath: CHROME, headless: true,
        args: ['--no-sandbox', '--disable-gpu'] });
    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 1280, height: 900 });
        await page.emulateMediaFeatures([{ name: 'prefers-reduced-motion', value: 'reduce' }]);
        await page.goto(origin, { waitUntil: 'networkidle0' });

        // 偏好生效且过渡被关掉：transitionDuration 应为 0s。
        assert.equal(await page.$eval('.drawer', node => getComputedStyle(node).transitionDuration), '0s');
        assert.equal(await page.$eval('.drawer-mask', node => getComputedStyle(node).transitionDuration), '0s');

        await page.focus('#open');
        await page.keyboard.press('Enter');
        // 不等待任何过渡：开态在同一帧内生效。
        assert.equal(await page.evaluate(() => document.body.classList.contains('drawer-open')), true);
        assert.equal(await page.$eval('[data-drawer]', node => !node.hidden), true);
        assert.equal(await page.evaluate(() => document.activeElement.id), 'inner');

        await page.focus('[data-drawer-close]');
        await page.keyboard.press('Enter');
        assert.equal(await page.evaluate(() => document.body.classList.contains('drawer-open')), false);
        assert.equal(await page.$eval('[data-drawer]', node => node.hidden), true);
        assert.equal(await page.evaluate(() => document.activeElement.id), 'open');

        // 焦点环仍在：减少动效不削焦点可见性。用键盘重新打开并 Tab 到关闭按钮，
        // 让 :focus-visible 由真实键盘交互触发（programmatic focus 不保证匹配）。
        await page.focus('#open');
        await page.keyboard.press('Enter');
        assert.equal(await page.evaluate(() => document.activeElement.id), 'inner');
        await page.keyboard.press('Tab');
        assert.equal(await page.evaluate(() => document.activeElement.classList.contains('drawer-close')), true);
        assert.equal(await page.$eval('[data-drawer-close]', node => getComputedStyle(node).outlineStyle), 'solid');
        await page.close();
    } finally { await browser.close(); await new Promise(resolve => server.close(resolve)); }
});
