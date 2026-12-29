const assert = require('node:assert/strict');
const { pathToFileURL } = require('node:url');
const path = require('node:path');
const os = require('node:os');
const puppeteer = require(
    process.env.GOWP_PUPPETEER_MODULE || path.join(os.homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'),
);

(async () => {
    const hardware = process.env.GOWP_HARDWARE_GPU === '1';
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: !hardware,
        args: hardware ? ['--ozone-platform=x11', '--enable-gpu', '--disable-software-rasterizer', '--use-gl=angle', '--use-angle=gl'] : ['--enable-unsafe-swiftshader', '--use-gl=angle', '--use-angle=swiftshader'],
    });
    try {
        const page = await browser.newPage();
        await page.evaluateOnNewDocument(() => {
            window.waveDraws = 0;
            const draw = WebGLRenderingContext.prototype.drawElements;
            WebGLRenderingContext.prototype.drawElements = function(...args) {
                window.waveDraws++;
                return draw.apply(this, args);
            };
        });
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
        await page.setViewport({ width: 375, height: 700, deviceScaleFactor: 3, hasTouch: true, isMobile: true });
        await motion('reduce');
        await page.goto(target);
        await page.waitForSelector(button + ':disabled svg', { visible: true });
        assert.equal(await page.$(button + ' canvas'), null);
        await motion('no-preference');
        await page.waitForSelector(ready, { visible: true });
        const surface = await page.$(button);
        const renderer = await page.$eval(ready, c => {
            const gl = c.getContext('webgl');
            return gl.getParameter(gl.getExtension('WEBGL_debug_renderer_info').UNMASKED_RENDERER_WEBGL);
        });
        console.log(await browser.version(), renderer);
        if (hardware) {
            assert.ok(renderer);
            assert.doesNotMatch(renderer, /swiftshader|llvmpipe|softpipe|software|warp/i);
        }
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
        await page.touchscreen.touchStart(170, 120);
        const reads = await surface.evaluate(async el => {
            const pointerId = Array.from({length:64}, (_,i)=>i).find(i => el.hasPointerCapture(i));
            if (pointerId == null) throw Error('触控未捕获');
            let calls = 0;
            const get = el.getBoundingClientRect;
            el.getBoundingClientRect = () => { calls++; return get.call(el); };
            for (let i=0; i<240; i++) {
                el.dispatchEvent(new PointerEvent('pointermove', { pointerId, pointerType:'touch',
                    isPrimary:true, buttons:1, clientX:i+50, clientY:100 }));
            }
            const draws = window.waveDraws;
            const deadline = performance.now() + 3000;
            while (window.waveDraws === draws && performance.now() < deadline) await new Promise(requestAnimationFrame);
            delete el.getBoundingClientRect;
            return calls;
        });
        assert.equal(reads, 1, '一帧内的连续拖动应只测量一次');
        await page.touchscreen.touchEnd();
        assert.equal(await surface.evaluate(el => getComputedStyle(el).touchAction),'pan-y pinch-zoom');
        await surface.focus();
        await page.keyboard.press('Enter');
        const count = await page.evaluate(() => window.waveDraws);
        const [rest, idle] = await page.evaluate(async () => {
            await new Promise(resolve => setTimeout(resolve, 4900));
            const rest = window.waveDraws;
            await new Promise(resolve => setTimeout(resolve, 300));
            return [rest,window.waveDraws];
        });
        console.log('单次触发后绘制次数', rest - count, '静置后新增', idle - rest);
        assert.ok(rest > count && rest - count <= 146, '波纹绘制应满足帧率和时间上限');
        assert.equal(idle, rest, '静止时不应继续绘制');
        await page.evaluate(() => document.dispatchEvent(new CustomEvent('wb:content-ready')));
        assert.equal(await page.$$eval('[data-ip-waveglass] canvas', (nodes) => nodes.length), 1);
        await page.$eval(ready, (c) => {
            window._waveLoss = c.getContext('webgl').getExtension('WEBGL_lose_context');
            window._waveLoss.loseContext();
        });
        await page.waitForSelector(button + ':disabled svg', { visible: true });
        await page.evaluate(() => window._waveLoss.restoreContext());
        await page.waitForSelector(ready, { visible: true });
        // 从波面内部起手，纵向手势仍应滚动文档。
        await page.evaluate(() => { document.body.style.paddingBottom = '1600px'; });
        const box = await surface.boundingBox();
        const x = box.x + box.width / 2, y = box.y + box.height * 0.8;
        await page.touchscreen.touchStart(x,y);
        for (let dy = 10; dy <= 90; dy += 10) await page.touchscreen.touchMove(x,y-dy);
        await page.touchscreen.touchEnd();
        await page.waitForFunction(() => scrollY > 0);
        await page.evaluate(() => {
            document.body.style.paddingBottom = '';
            window.scrollTo(0,0);
            document.body.style.paddingTop = '1600px';
        });
        await page.waitForFunction(() => !document.querySelector('[data-ip-waveglass] canvas'),{polling:50});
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
        await page.waitForFunction(() => !document.querySelector('[data-ip-waveglass] canvas'),{polling:50});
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
        for (const fail of ['null', 'throw']) {
            const injection = await page.evaluateOnNewDocument(mode => {
                const original = HTMLCanvasElement.prototype.getContext;
                HTMLCanvasElement.prototype.getContext = function (kind, ...args) {
                    if (kind !== 'webgl') return original.call(this, kind, ...args);
                    window.waveAttempt = mode;
                    if (mode === 'throw') throw new Error('渲染器不可用');
                    return null;
                };
            }, fail);
            await page.reload();
            await page.waitForFunction(mode => window.waveAttempt === mode, {}, fail);
            await page.waitForSelector(button + ':disabled svg', { visible: true });
            assert.equal(await page.$(button + ' canvas'), null);
            await page.removeScriptToEvaluateOnNewDocument(injection.identifier);
        }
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
