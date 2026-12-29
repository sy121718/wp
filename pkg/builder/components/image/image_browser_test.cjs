const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const http = require('node:http');
const { execFileSync } = require('node:child_process');
const test = require('node:test');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || require.resolve('puppeteer-core', { paths: [process.cwd(), path.join(os.homedir(), '.dsh/profiles/desktop')] }));
const root = path.resolve(__dirname, '../../../..');
const output = process.env.GOWP_IMAGE_BROWSER_OUTPUT || path.join(os.tmpdir(), 'gowp-image-browser');

// 页面来自生产 Compile 链，脚本为编译产物中的实际增强脚本。
test('真实 image 编译产物三端 Chromium 回归', async (t) => {
  fs.mkdirSync(output, { recursive: true });
  execFileSync('go', ['test', './public/test/builder/unit', '-run', '^TestImageBrowserFixture$', '-count=1'], {
    cwd: root, env: { ...process.env, GOWP_IMAGE_FIXTURE_DIR: output }, stdio: 'inherit',
  });
  const svg = '<svg xmlns="http://www.w3.org/2000/svg" width="600" height="400"><rect width="600" height="400" fill="#19395a"/><circle cx="300" cy="200" r="130" fill="#f9b054"/><text x="200" y="210" font-size="40">IMAGE</text></svg>';
  const server = http.createServer((req, res) => {
    res.setHeader('Content-Type', 'text/html; charset=utf-8');
    res.end(fs.readFileSync(path.join(output, req.url === '/motion' ? 'motion.html' : req.url === '/sizes' ? 'sizes.html' : req.url.startsWith('/none') ? 'none.html' : 'link.html')));
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => { server.closeAllConnections(); server.close(); });
  const origin = 'http://127.0.0.1:' + server.address().port;
  const launch = headless => puppeteer.launch({ executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless, args: ['--no-sandbox', '--disable-gpu'] });
  await t.test('820px 主图缩放不会撑宽页面或缩放灯箱，减少动态效果时还原静态图', async t => {
    const browser = await launch(process.env.GOWP_IMAGE_DISPLAY !== '1');
    t.after(() => browser.close());
    const page = await browser.newPage();
    await page.setViewport({ width: 820, height: 820 });
    await page.setRequestInterception(true);
    page.on('request', req => req.url().startsWith('https://fixture.test/')
      ? req.respond({ status: 200, contentType: 'image/svg+xml', body: svg }) : req.continue());
    await page.mouse.move(20, 790);
    await page.goto(origin + '/motion');
    const checkWidth = async () => assert.deepEqual(await page.evaluate(() => [
      document.documentElement.clientWidth, document.documentElement.scrollWidth,
    ]), [820, 820]);
    const waitForScale = (selector, min) => page.waitForFunction((s, ratio) => {
      const image = document.querySelector(s);
      return image.getBoundingClientRect().width > image.offsetWidth * ratio;
    }, { timeout: 3000 }, selector, min);
    await waitForScale('.sky-c-bare .sky-image-media', 1.08);
    await checkWidth();
    const hasHover = await page.evaluate(() => matchMedia('(hover: hover)').matches);
    if (process.env.GOWP_IMAGE_DISPLAY === '1') assert.equal(hasHover, true);
    // 固定组件根的 :hover 状态，避免虚拟显示器窗口切换焦点时鼠标移出缩放区域。
    const cdp = await page.createCDPSession();
    await cdp.send('DOM.enable');
    await cdp.send('CSS.enable');
    const { root } = await cdp.send('DOM.getDocument');
    const setHover = async (id, on) => {
      const { nodeId } = await cdp.send('DOM.querySelector', { nodeId: root.nodeId, selector: '.sky-c-' + id });
      await cdp.send('CSS.forcePseudoState', { nodeId, forcedPseudoClasses: on ? ['hover'] : [] });
    };
    for (const id of ['scaled', 'framed']) {
      const selector = '.sky-c-' + id + ' .sky-image-media';
      await setHover(id, true);
      if (hasHover) await waitForScale(selector, 1.03);
      else assert.equal(await page.$eval(selector, el => getComputedStyle(el).transform), 'none');
      await checkWidth();
      await setHover(id, false);
    }
    assert.equal(await page.$eval('figcaption', el => el.offsetHeight > 0 && !el.closest('.sky-image-frame') && el.textContent === '山坡上的陶窑'), true);
    await page.click('[data-sky-lightbox-open]');
    await page.waitForSelector('dialog[open]');
    assert.equal(await page.$eval('dialog img', el => getComputedStyle(el).transform), 'none');
    await page.keyboard.press('Escape');
    await page.emulateMediaFeatures([{ name: 'prefers-reduced-motion', value: 'reduce' }]);
    for (const id of ['bare', 'framed', 'scaled']) {
      await setHover(id, true);
      assert.equal(await page.$$eval('.sky-image-media', images => images.every(el => getComputedStyle(el).transform === 'none')), true);
    }
    await checkWidth();
  });
  const browser = await launch(true);
  t.after(() => browser.close());
  for (const [width, name, height] of [[1440, 'wide', 150], [768, 'square', 300], [375, 'tall', 600]]) {
    await t.test('图片延迟返回时的占位和灯箱选图 ' + width, async t => {
      const page = await browser.newPage();
      t.after(() => page.close());
      await page.setViewport({ width, height: 900, deviceScaleFactor: 1 });
      await page.setRequestInterception(true);
      const src = 'https://fixture.test/' + name + '.svg';
      const pending = [];
      page.on('request', req => {
        if (req.url().startsWith('https://fixture.test/')) pending.push(req);
        else req.continue();
      });
      const nextImage = async () => {
        if (!pending.length) await page.waitForRequest(req => req.url().startsWith('https://fixture.test/'));
        return pending.shift();
      };
      const respond = (req, w, h) => req.respond({ status: 200, contentType: 'image/svg+xml',
        body: `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}"></svg>` });
      const main = '.sky-c-slot .sky-image-media';
      const measure = () => page.$eval(main, el => [el.offsetWidth, el.offsetHeight]);
      await page.goto(origin + '/sizes', { waitUntil: 'domcontentloaded' });
      const first = await nextImage();
      assert.equal(first.url(), src + '?w=300');
      assert.deepEqual(await measure(), [300, height]);
      await respond(first, 300, height);
      await page.$eval(main, el => el.decode());
      assert.deepEqual(await measure(), [300, height]);
      await page.click(main);
      const large = await nextImage();
      assert.equal(large.url(), src + '?w=1200');
      await respond(large, 1200, height * 4);
      await page.$eval('#sky-lb-slot img', el => el.decode());
      assert.equal(await page.$eval('#sky-lb-slot img', el => el.currentSrc), large.url());
      assert.equal(pending.length, 0);
    });
  }
  for (const width of [1440, 768, 375]) {
    await t.test('viewport ' + width, async () => {
      const page = await browser.newPage();
      const errors = [];
      const requested = [];
      page.on('pageerror', e => errors.push(e.message));
      await page.setViewport({ width, height: 1000 });
      await page.setRequestInterception(true);
      page.on('request', req => {
        if (req.url().startsWith('https://fixture.test/')) { requested.push(req.url()); req.respond({ status: 200, contentType: 'image/svg+xml', body: svg }); }
        else req.continue();
      });
      await page.goto(origin + '/link?mode=fixture', { waitUntil: 'networkidle0' });
      assert.deepEqual(await page.evaluate(() => ['fill', 'contain', 'cover'].map(id => getComputedStyle(document.querySelector('.sky-c-' + id + ' > a > img, .sky-c-' + id + ' > img')).objectFit)), ['fill', 'contain', 'cover']);
      await page.screenshot({ path: path.join(output, 'image-' + width + '-closed.png'), fullPage: true });
      const expectedSource = width > 1024 ? 'desktop.svg' : width > 767 ? 'tablet.svg' : 'mobile.svg';
      await page.$eval('.sky-c-second', e => e.scrollIntoView());
      await page.waitForFunction(expected => document.querySelector('.sky-c-second > a img').currentSrc.endsWith(expected), {}, expectedSource);
      assert.equal(await page.$eval('.sky-c-second > a img', e => e.loading), 'lazy');
      assert.ok(requested.includes('https://fixture.test/' + expectedSource));
      await page.evaluate(() => { document.body.style.overflow = 'scroll'; window.imageDocumentMarker = 'same-document'; });
      const opener = '.sky-c-fill [data-sky-lightbox-open]';
      const close = '#sky-lb-fill [data-sky-lightbox-close]';
      await page.click(opener);
      assert.equal(await page.evaluate(() => location.hash), '#sky-lb-fill');
      assert.equal(await page.$eval('#sky-lb-fill', e => getComputedStyle(e).display), 'flex');
      assert.equal(await page.$eval(':focus', e => e.hasAttribute('data-sky-lightbox-close')), true);
      await page.screenshot({ path: path.join(output, 'image-' + width + '-open.png'), fullPage: true });
      await page.keyboard.press('Tab');
      assert.equal(await page.$eval(':focus', e => e.hasAttribute('data-sky-lightbox-image')), true);
      await page.keyboard.press('Tab');
      assert.equal(await page.$eval(':focus', e => e.hasAttribute('data-sky-lightbox-close')), true);
      await page.keyboard.down('Shift'); await page.keyboard.press('Tab'); await page.keyboard.up('Shift');
      assert.equal(await page.$eval(':focus', e => e.hasAttribute('data-sky-lightbox-image')), true);
      await page.keyboard.press('Escape');
      assert.deepEqual(await page.evaluate(() => ({ hash: location.hash, focus: document.activeElement.hasAttribute('data-sky-lightbox-open'), display: getComputedStyle(document.querySelector('#sky-lb-fill')).display, query: location.search, overflow: document.body.style.overflow })), { hash: '', focus: true, display: 'none', query: '?mode=fixture', overflow: 'scroll' });
      assert.equal(await page.evaluate(() => window.imageDocumentMarker), 'same-document');
      await page.click(opener); await page.click(close);
      assert.equal(await page.evaluate(() => location.hash), '');
      assert.equal(await page.$eval(':focus', e => e.hasAttribute('data-sky-lightbox-open')), true);
      await page.evaluate(() => history.replaceState({ marker: 'retain-state' }, '', '?mode=fixture#section'));
      await page.evaluate(() => { window.imageDocumentMarker = 'same-document'; });
      await page.click(opener);
      assert.deepEqual(await page.evaluate(() => history.state), { marker: 'retain-state' });
      await page.keyboard.press('Escape');
      assert.equal(await page.evaluate(() => location.hash), '#section');
      assert.deepEqual(await page.evaluate(() => history.state), { marker: 'retain-state' });
      await page.click(opener);
      await page.goBack();
      await page.waitForFunction(() => location.hash === '#section');
      assert.equal(await page.evaluate(() => document.body.style.overflow), 'scroll');
      assert.deepEqual(await page.evaluate(() => history.state), { marker: 'retain-state' });
      assert.equal(await page.evaluate(() => window.imageDocumentMarker), 'same-document');
      assert.equal(await page.$eval(':focus', e => e.hasAttribute('data-sky-lightbox-open')), true);
      await page.goForward();
      await page.waitForFunction(() => location.hash === '#sky-lb-fill');
      assert.equal(await page.evaluate(() => document.body.style.overflow), 'hidden');
      assert.equal(await page.$eval(':focus', e => e.hasAttribute('data-sky-lightbox-close')), true);
      await page.keyboard.press('Escape');
      assert.equal(await page.evaluate(() => location.hash), '#section');
      await Promise.all([
        page.waitForNavigation(),
        page.click('.sky-c-action a'),
      ]);
      assert.equal(new URL(page.url()).pathname, '/linked');
      await page.goto(origin + '/none', { waitUntil: 'networkidle0' });
      assert.equal(await page.$('.sky-c-action a'), null);
      const before = page.url();
      await page.click('.sky-c-action img');
      assert.equal(page.url(), before);
      await page.goto(origin + '/none?direct=1#sky-lb-fill', { waitUntil: 'networkidle0' });
      assert.equal(await page.$eval('#sky-lb-fill', e => getComputedStyle(e).display), 'flex');
      await page.keyboard.press('Escape');
      assert.equal(await page.evaluate(() => location.hash), '');
      assert.equal(await page.$eval('#sky-lb-fill', e => getComputedStyle(e).display), 'none');
      await page.click('.sky-c-fill [data-sky-lightbox-open]');
      await page.evaluate(() => { location.hash = '#sky-lb-second'; });
      await page.waitForFunction(() => document.activeElement.closest('#sky-lb-second'));
      await page.keyboard.press('Escape');
      await page.waitForFunction(() => document.activeElement === document.querySelector('.sky-c-second [data-sky-lightbox-open]'));
      assert.equal(await page.evaluate(() => location.hash), '');
      assert.deepEqual(errors, []);
      console.log(JSON.stringify({ width, computedFit: ['fill','contain','cover'], responsiveSource: expectedSource, requested: [...new Set(requested)], loading: 'lazy', fragment: 'cleared', keyboard: 'Tab/ShiftTab/Escape passed', focus: 'restored', linkToNone: 'no navigation', errors }));
      await page.close();
    });
  }
});
