const assert = require('node:assert/strict');
const { pathToFileURL } = require('node:url');
const path = require('node:path');
const os = require('node:os');
const puppeteer = require(
    process.env.GOWP_PUPPETEER_MODULE || path.join(os.homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'),
);

(async () => {
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true,
        args: ['--enable-unsafe-swiftshader', '--use-gl=angle', '--use-angle=swiftshader'],
    });
    try {
        const page = await browser.newPage();
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        page.on('console', (msg) => {
            if (msg.type() === 'error') errors.push(msg.text());
        });
        page.setDefaultTimeout(6000);
        const target = pathToFileURL(process.argv[2]).href;
        const button = '[data-ip-waveglass]';
        const ready = button + ':enabled canvas';
        const motion = (value) => page.emulateMediaFeatures([{ name: 'prefers-reduced-motion', value }]);
        await page.setViewport({ width: 375, height: 700, deviceScaleFactor: 2, hasTouch: true });
        await motion('reduce');
        await page.goto(target);
        await page.waitForSelector(button + ':disabled svg', { visible: true });
        assert.equal(await page.$(button + ' canvas'), null);
        await motion('no-preference');
        await page.waitForSelector(ready, { visible: true });
        const surface = await page.$(button);
        const before = await surface.screenshot();
        const evidence = process.env.GOWP_TEST_EVIDENCE;
        if (evidence) {
            require('node:fs').mkdirSync(evidence, { recursive: true });
            require('node:fs').writeFileSync(path.join(evidence, 'waveglass-before.png'), before);
        }
        const dimensions = await page.$eval(ready, (c) => [c.width, c.height]);
        assert.ok(dimensions[0] > 0 && dimensions[0] <= 840 && dimensions[1] > 0 && dimensions[1] <= 420);
        await surface.click();
        await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
        const after = await surface.screenshot();
        if (evidence) require('node:fs').writeFileSync(path.join(evidence, 'waveglass-after.png'), after);
        assert.ok(!after.equals(before), '点击应产生波面位移');
        await page.touchscreen.tap(170, 120);
        await surface.focus();
        await page.keyboard.press('Enter');
        await page.evaluate(() => document.dispatchEvent(new CustomEvent('wb:content-ready')));
        assert.equal(await page.$$eval('[data-ip-waveglass] canvas', (nodes) => nodes.length), 1);
        await page.$eval(ready, (c) => {
            window._waveLoss = c.getContext('webgl').getExtension('WEBGL_lose_context');
            window._waveLoss.loseContext();
        });
        await page.waitForSelector(button + ':disabled svg', { visible: true });
        await page.evaluate(() => window._waveLoss.restoreContext());
        await page.waitForSelector(ready, { visible: true });
        await page.evaluate(() => {
            document.body.style.paddingTop = '1600px';
        });
        await page.waitForSelector(button + ' canvas', { hidden: true });
        await page.evaluate(() => {
            document.body.style.paddingTop = '';
        });
        await page.waitForSelector(ready, { visible: true });
        await page.$eval(button, (el) => {
            window._waveTest = el;
            el.remove();
        });
        await page.waitForFunction(() => window._waveTest.disabled && !window._waveTest.querySelector('canvas'));
        await page.evaluate(() => {
            document.body.append(window._waveTest);
            document.dispatchEvent(new CustomEvent('wb:content-ready'));
        });
        await page.waitForSelector(ready, { visible: true });
        await motion('reduce');
        await page.waitForSelector(button + ' canvas', { hidden: true });
        await page.setViewport({ width: 1280, height: 820 });
        await motion('no-preference');
        await page.waitForSelector(ready, { visible: true });
        if (evidence) await page.screenshot({ path: path.join(evidence, 'waveglass-wide.png') });
        await page.evaluate(() => {
            const host = document.querySelector('.sky-interactivepad');
            document.body.style.display = 'grid';
            document.body.style.gridTemplateColumns = 'repeat(4,minmax(0,1fr))';
            for (let i = 0; i < 3; i++) {
                const copy = host.cloneNode(true);
                copy.querySelector('button').disabled = true;
                copy.querySelector('canvas').remove();
                document.body.append(copy);
            }
            document.dispatchEvent(new CustomEvent('wb:content-ready'));
        });
        await page.waitForFunction(() => document.querySelectorAll('[data-ip-waveglass]:enabled canvas').length === 3);
        await page.evaluate(() => document.querySelector('[data-ip-waveglass]:enabled').remove());
        await page.waitForFunction(() => document.querySelectorAll('[data-ip-waveglass]:enabled canvas').length === 3);
        await page.evaluateOnNewDocument(() => {
            const original = HTMLCanvasElement.prototype.getContext;
            HTMLCanvasElement.prototype.getContext = function (kind, ...args) {
                return kind === 'webgl' ? null : original.call(this, kind, ...args);
            };
        });
        await page.reload();
        await page.waitForSelector(button + ':disabled svg', { visible: true });
        assert.equal(await page.$(button + ' canvas'), null);
        await page.setJavaScriptEnabled(false);
        await page.reload();
        await page.waitForSelector(button + ':disabled svg', { visible: true });
        assert.equal(await page.$(button + ' canvas'), null);
        assert.deepEqual(errors, []);
        console.log('三维波面触控、按键、限幅、降动效、离屏、上下文恢复与重挂通过');
    } finally {
        await browser.close();
    }
})().catch((err) => {
    console.error(err);
    process.exitCode = 1;
});
