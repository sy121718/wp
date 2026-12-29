const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');

// 公共控件属主就在本目录；真实 Chrome 只执行仓内源，不复制一份到别处。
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

// 原生 <dialog> 的模态语义、Esc 的 default action、焦点回归与滚动恢复
// 都只能由真实浏览器验证 —— vm 桩证明不了。
test('预览放大：原生 dialog 模态、Esc/背景关闭、焦点与滚动恢复', { skip: skipReason }, async t => {
    const server = http.createServer((req, res) => {
        const url = new URL(req.url, 'http://localhost');
        if (url.pathname === '/ui/_util.js' || url.pathname === '/ui/preview-zoom.js' || url.pathname === '/ui/preview-thumb.js') {
            const name = path.basename(url.pathname);
            res.setHeader('Content-Type', 'text/javascript; charset=utf-8');
            res.end(fs.readFileSync(path.join(UI_SRC, name), 'utf8'));
            return;
        }
        if (url.pathname === '/css/theme.css') {
            // 直接服务仓内真实主题：占位比例与覆盖层布局都按真实规则验证。
            res.setHeader('Content-Type', 'text/css; charset=utf-8');
            res.end(fs.readFileSync(path.join(UI_SRC, '../../css/theme.css')));
            return;
        }
        res.setHeader('Content-Type', 'text/html; charset=utf-8');
        res.end(`<!DOCTYPE html><html><head>
        <link rel="stylesheet" href="/css/theme.css">
        <style>
            body { margin: 0; height: 3000px; }
            #top { margin-top: 40px; }
            .preview-thumb { width: 360px; }
        </style></head><body>
        ${fs.readFileSync(path.join(UI_SRC, '../../../templates/partials/preview_zoom.html'), 'utf8')}
        <div id="top">
            <div class="preview-thumb" id="thumb" data-preview-thumb data-preview-height="900"
                 data-preview-zoom="详情预览" role="button" tabindex="0">
                <iframe sandbox="allow-scripts" srcdoc="<h1 id='inside'>preview</h1>" title="详情预览"></iframe>
            </div>
        </div>
        <button id="after" type="button">after</button>
        <script src="/ui/_util.js"></script>
        <script src="/ui/preview-thumb.js"></script>
        <script src="/ui/preview-zoom.js"></script>
        <script>WBUI.scan(document);</script>
        </body></html>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const origin = `http://127.0.0.1:${server.address().port}`;
    const browser = await puppeteer.launch({ executablePath: CHROME, headless: true,
        args: ['--no-sandbox', '--disable-gpu'] });
    try {
        async function setup(reducedMotion) {
            const p = await browser.newPage();
            await p.setViewport({ width: 1280, height: 900 });
            if (reducedMotion) {
                await p.emulateMediaFeatures([{ name: 'prefers-reduced-motion', value: 'reduce' }]);
            }
            await p.goto(origin, { waitUntil: 'networkidle0' });
            await p.evaluate(() => window.scrollTo(0, 600));
            return p;
        }
        const dialogState = p => p.evaluate(() => {
            const dlg = document.querySelector('dialog.preview-zoom');
            return dlg ? {
                open: dlg.open,
                modal: dlg.matches(':modal'),
                backdrop: getComputedStyle(dlg, '::backdrop').backgroundColor,
                sandbox: dlg.querySelector('iframe').getAttribute('sandbox'),
                srcdoc: dlg.querySelector('iframe').getAttribute('srcdoc'),
                overflow: document.body.style.overflow,
            } : null;
        });

        // 缩略容器里铺满的是 sandbox iframe；真实点击落在 iframe 文档上，
        // 父文档收不到冒泡（这是预览的固有形态，不是本控件引入的）。
        // 用合成 click 验证容器监听，键盘路径单独覆盖。
        await t.test('点击进入：原生模态、iframe 沙箱保留、滚动锁定', async () => {
            const p = await setup(false);
            // 缩略框在脚本算 scale 之前就已有比例占位（aspect-ratio 来自 CSS + 视口比例）。
            const thumb = await p.$eval('#thumb', node => {
                const rect = node.getBoundingClientRect();
                return { w: rect.width, h: rect.height, ratio: node.style.getPropertyValue('--preview-aspect') };
            });
            assert.ok(Math.abs(thumb.w / thumb.h - 1440 / 900) < 0.02, `缩略占位应为 1440:900，实际 ${thumb.w}x${thumb.h}`);
            assert.match(thumb.ratio, /1440 \/ 900/);
            await p.evaluate(() => document.getElementById('thumb').click());
            await p.waitForSelector('dialog.preview-zoom[open]');
            const state = await dialogState(p);
            assert.equal(state.open, true);
            assert.equal(state.modal, true, 'showModal() 应让 dialog 进入 :modal 模态态');
            assert.notEqual(state.backdrop, 'rgba(0, 0, 0, 0)', '::backdrop 应由 CSS 着色');
            assert.equal(state.sandbox, 'allow-scripts');
            assert.match(state.srcdoc, /preview/);
            assert.equal(state.overflow, 'hidden');
            // 缩放比写在容器上，由 iframe 的 transform 继承（与右栏缩略同一模型）。
            const scale = await p.$eval('.preview-zoom-box', node => parseFloat(node.style.getPropertyValue('--preview-scale')));
            assert.ok(scale > 0 && scale <= 1, `缩放比应在 (0,1] 内，实际 ${scale}`);
            await p.close();
        });

        await t.test('键盘进入，Esc 关闭并把焦点与滚动还给发起处', async () => {
            const p = await setup(false);
            // 先聚焦再滚走：聚焦本身会把元素滚进视口，滚动恢复验证的是 dialog 开闭前后。
            await p.focus('#thumb');
            await p.evaluate(() => window.scrollTo(0, 600));
            await p.keyboard.press('Enter');
            await p.waitForSelector('dialog.preview-zoom[open]');
            assert.equal(await p.evaluate(() => document.activeElement.textContent), '关闭（Esc）');
            await p.keyboard.press('Escape');
            await p.waitForFunction(() => !document.querySelector('dialog.preview-zoom'));
            assert.equal(await p.evaluate(() => document.activeElement.id), 'thumb');
            assert.equal(await p.evaluate(() => document.body.style.overflow), '');
            assert.equal(await p.evaluate(() => window.scrollY), 600);
            await p.close();
        });

        await t.test('点背景关闭，点内容不关闭', async () => {
            const p = await setup(false);
            await p.evaluate(() => document.getElementById('thumb').click());
            await p.waitForSelector('dialog.preview-zoom[open]');
            await p.click('.preview-zoom-box');
            assert.equal(await p.$('dialog.preview-zoom') !== null, true, '点内容不应关闭');
            // 对话框铺满视口，四角落在 backdrop 上（内容盒居中，不覆盖角落）。
            await p.mouse.click(4, 4);
            await p.waitForFunction(() => !document.querySelector('dialog.preview-zoom'));
            assert.equal(await p.evaluate(() => document.activeElement.id), 'thumb');
            await p.close();
        });

        await t.test('原地替换缩略图后仅打开一次当前 URL，保留沙箱和新标签入口', async () => {
            const p = await setup(false);
            const actual = await p.evaluate(() => {
                const thumb = document.querySelector('#thumb');
                const next = document.createElement('iframe');
                next.src = '/current';
                next.sandbox = 'allow-same-origin';
                thumb.replaceChildren(next);
                WBUI.scan(document);
                let opens = 0;
                const show = HTMLDialogElement.prototype.showModal;
                HTMLDialogElement.prototype.showModal = function () { opens++; show.call(this); };
                thumb.click();
                const dlg = document.querySelector('dialog.preview-zoom');
                return [opens, dlg.querySelector('iframe').src, dlg.querySelector('iframe').sandbox.value, dlg.querySelector('a').href];
            });
            assert.deepEqual(actual, [1, origin+'/current', 'allow-same-origin', origin+'/current']);
            await p.close();
        });

        await t.test('减少动效偏好下开闭与焦点回归立即完成', async () => {
            const p = await setup(true);
            // 不等待任何过渡：减少动效偏好下开关本身就是同步的。
            await p.focus('#thumb');
            await p.keyboard.press('Enter');
            assert.equal(await p.$eval('dialog.preview-zoom', node => node.open && node.matches(':modal')), true);
            await p.keyboard.press('Escape');
            assert.equal(await p.$('dialog.preview-zoom'), null);
            assert.equal(await p.evaluate(() => document.activeElement.id), 'thumb');
            await p.close();
        });
    } finally { await browser.close(); await new Promise(resolve => server.close(resolve)); }
});

test('预览缩略图移除时释放尺寸监听，同一节点重挂后仍按实际宽度缩放', {skip:skipReason}, async t => {
    const browser = await puppeteer.launch({executablePath:CHROME, headless:true, args:['--no-sandbox','--disable-gpu']});
    t.after(() => browser.close());
    const p = await browser.newPage();
    await p.setContent('<div data-preview-thumb style="width:360px"></div>');
    await p.evaluate(() => {
        window.observers = new Set();
        window.ResizeObserver = class extends ResizeObserver {
            observe(node) { observers.add(this); super.observe(node); }
            disconnect() { observers.delete(this); super.disconnect(); }
        };
        window.thumb = document.querySelector('[data-preview-thumb]');
        window.scale = () => thumb.style.getPropertyValue('--preview-scale');
    });
    for (const file of ['_util', 'preview-thumb', 'index']) {
        await p.addScriptTag({path:path.join(UI_SRC, file + '.js')});
    }
    assert.deepEqual(await p.evaluate(() => {
        WBUI.scan();
        return [observers.size, scale()];
    }), [1, '0.25']);
    await p.evaluate(() => thumb.remove());
    assert.equal(await p.evaluate(() => observers.size), 0);
    await p.evaluate(() => document.body.append(thumb));
    assert.equal(await p.evaluate(() => observers.size), 1);
    await p.evaluate(() => { thumb.style.width = '720px'; });
    await p.waitForFunction(() => scale() === '0.5', {timeout:3000});
});
