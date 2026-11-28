// 社交图标组验收：真实工作台 + 三端设备 + 真实发布回读。
//
// 重点四条（都是"静态看不出来、只有在浏览器里量才暴露"的）：
//   1) 品牌色钩子是 data-platform 而不是 aria-label —— 改可访问名称不该让整套品牌色消失；
//   2) 没有 SVG 的平台用首字母兜底，不再在构建期被判非法；
//   3) 空链接渲染成 span，页面上不允许出现 a[href=""]（点了会跳回当前页、丢掉未保存草稿）；
//   4) 窄容器里按钮要换行，不能横向溢出。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

(async () => {
  // 失败路径也必须关浏览器：Chrome 子进程会继承 stdout，不关的话
  // 上层的 CombinedOutput 永远等不到 EOF，测试会一直挂着而不报错。
  let browser;
  try {
  browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
  const page = await browser.newPage();
  const base = process.argv[2];
  const out = process.env.GOWP_SOCIAL_SCREENSHOTS || '/home/sky/project/go/wp/tmp/polish-social-20261128/shots';
  fs.mkdirSync(out, {recursive: true});
  page.setDefaultTimeout(25000);

  const errors = [];
  const network = [];
  const records = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('requestfailed', (r) => network.push(r.url() + ': ' + ((r.failure() && r.failure().errorText) || '')));
  page.on('response', (r) => { if (r.status() >= 400) network.push(r.status() + ' ' + r.url()); });

  const DEVICE_WIDTH = {desktop: 1096, tablet: 768, mobile: 375};
  const FRAME = '#wb-canvas';
  // 40px 按钮 + 8px 间距：4 个图标需要 184px。桌面/平板给得下，手机只给 120px 必须换行。
  const DEVICE_BOX = {desktop: 480, tablet: 240, mobile: 120};
  let activeDevice = 'desktop';

  await page.setViewport({width: 1440, height: 1000});

  const settled = async () => {
    try {
      await page.waitForFunction(() => {
        const frame = document.querySelector('#wb-canvas');
        const doc = frame && frame.contentDocument;
        return !!doc && !!doc.querySelector('.sky-c-social.sky-social') && !frame.dataset.geometryValidating && !window.__wb._geometryPendingPatch;
      });
    } catch (e) {
      // 画布没就绪时把现场打出来：缺的是根节点、还是设备壳没切、还是补丁没停。
      const diag = await page.evaluate(() => {
        const frame = document.querySelector('#wb-canvas');
        const doc = frame && frame.contentDocument;
        return {
          hasFrame: !!frame,
          bodyLen: doc ? doc.body.innerHTML.length : 0,
          classes: doc ? [...doc.querySelectorAll('[class*="sky-c-"]')].slice(0, 6).map((el) => el.className) : [],
          hasWb: !!window.__wb,
          device: window.__wb && window.__wb.device,
          pending: !!(window.__wb && window.__wb._geometryPendingPatch),
          innerWidth: frame && frame.contentWindow && frame.contentWindow.innerWidth,
        };
      });
      console.error('SETTLE-FAIL ' + JSON.stringify(diag));
      throw e;
    }
    // 画布补丁是持续请求，网络永远可能不"安静"：这一步只是给补丁一个
    // 收敛窗口，等不到就继续（真正的事实由后面的 DOM 断言校验）。
    await page.waitForNetworkIdle({idleTime: 180, timeout: 3000}).catch(() => {});
  };

  async function checkDevice(label) {
    const width = DEVICE_WIDTH[activeDevice];
    await page.waitForFunction(
      (device, w) => window.__wb && window.__wb.device === device && document.querySelector('#wb-canvas').contentWindow.innerWidth === w,
      {}, activeDevice, width,
    );
    const actual = await page.evaluate(() => ({
      device: window.__wb.device,
      width: document.querySelector('#wb-canvas').contentWindow.innerWidth,
      shell: innerWidth,
    }));
    assert.deepEqual(actual, {device: activeDevice, width, shell: 1440}, label + ' 真实设备与外壳');
    records.push({label, actual});
  }

  async function switchDevice(device, label) {
    activeDevice = device;
    await page.click('#wb-device-' + device);
    await settled();
    await checkDevice(label);
  }

  const state = () => page.evaluate(() => {
    const node = window.__wb.findNode('social');
    return {node: structuredClone(node), undo: window.__wb.undoStack.length};
  });

  async function openTab(tab) {
    await page.evaluate((t) => {
      window.__wb.select('social');
      window.__wb.tab = t;
      window.__wb.syncInspector();
    }, tab);
    await settled();
    await checkDevice('tab-' + tab + '-' + activeDevice);
    await page.waitForSelector('#wb-inspector .wb-field');
  }

  async function fieldHandle(label) {
    const handle = await page.evaluateHandle((text) => {
      const rows = [...document.querySelectorAll('#wb-inspector .wb-field')];
      const row = rows.find((r) => [...r.querySelectorAll('label')].some((l) => l.textContent.trim() === text));
      if (!row) return null;
      return row.querySelector('.wb-size-value')
        || row.querySelector('input:not([type=hidden]):not([type=range]):not([type=checkbox]), textarea');
    }, label);
    const el = handle.asElement();
    assert.ok(el, '真实字段 ' + label + '，现有标签 ' + JSON.stringify(await page.$$eval('#wb-inspector .wb-field label', (a) => a.map((e) => e.textContent.trim()))));
    return el;
  }

  async function editField(label, value, tab) {
    await openTab(tab);
    const before = await state();
    const el = await fieldHandle(label);
    await el.click();
    await page.keyboard.down('Control'); await page.keyboard.press('A'); await page.keyboard.up('Control');
    await page.keyboard.sendCharacter(String(value));
    await page.keyboard.press('Tab');
    await settled();
    const after = await state();
    assert.notDeepEqual(after.node, before.node, label + ' 修改未落到文档 ' + JSON.stringify({want: value, before: before.node.props, after: after.node.props}).slice(0, 400));
    assert.equal(after.undo, before.undo + 1, label + ' 一次动作必须恰好一条历史');
    await page.click('#wb-undo'); await settled();
    assert.deepEqual((await state()).node, before.node, label + ' undo 未还原');
    await page.click('#wb-redo'); await settled();
    assert.deepEqual((await state()).node, after.node, label + ' redo 未重放');
    records.push({field: label, device: activeDevice, before, after});
    console.log('HISTORY-OK ' + activeDevice + ' ' + label + ' delta=1');
    return after.node.props;
  }

  // 画布内实测：盒、品牌色、兜底首字母、空链接、换行行数。
  async function measure(label) {
    const frame = await (await page.$(FRAME)).contentFrame();
    const m = await frame.evaluate(() => {
      const root = document.querySelector('.sky-c-social.sky-social');
      if (!root) return null;
      const buttons = [...root.querySelectorAll('.sky-social-btn')];
      const rect = root.getBoundingClientRect();
      const tops = [...new Set(buttons.map((b) => Math.round(b.getBoundingClientRect().top)))];
      const btn = (platform) => {
        const el = root.querySelector('[data-platform="' + platform + '"]');
        if (!el) return null;
        const cs = getComputedStyle(el);
        const box = el.getBoundingClientRect();
        return {
          tag: el.tagName.toLowerCase(),
          href: el.getAttribute('href'),
          color: cs.backgroundColor,
          radius: cs.borderTopLeftRadius,
          width: Math.round(box.width),
          height: Math.round(box.height),
          text: (el.textContent || '').trim(),
          hasSvg: !!el.querySelector('svg'),
        };
      };
      return {
        wrap: getComputedStyle(root).flexWrap,
        count: buttons.length,
        rows: tops.length,
        rootWidth: Math.round(rect.width),
        emptyLinks: root.querySelectorAll('a[href=""]').length,
        anchors: root.querySelectorAll('a').length,
        spans: root.querySelectorAll('span.sky-social-btn').length,
        facebook: btn('facebook'),
        github: btn('github'),
        spotify: btn('spotify'),
        page: document.documentElement.scrollWidth,
        width: innerWidth,
      };
    });
    records.push({label, ...m});
    return m;
  }

  // 每轮测试都是新的内存草稿（Go 侧 saved 重新初始化），不需要重置端点；
  // page.goto 也没有 method 选项，写 {method:'POST'} 只会发一个 GET 打回 404。
  await page.goto(base + '/editor');
  await settled();

  // 默认桌面：品牌色命中、无图标平台走首字母、空链接是 span、圆角跟令牌。
  await switchDevice('desktop', 'open-desktop');
  let m = await measure('editor-desktop-default');
  assert.equal(m.wrap, 'wrap', '容器必须允许换行');
  assert.equal(m.count, 4, '图标数不对: ' + m.count);
  assert.equal(m.anchors, 3, '有链接的三条应渲染成 a: ' + m.anchors);
  assert.equal(m.spans, 1, '空链接应渲染成 span: ' + m.spans);
  assert.equal(m.emptyLinks, 0, '页面上不允许出现 a[href=""]');
  assert.equal(m.facebook.tag, 'a', 'facebook 应是链接');
  assert.equal(m.facebook.color, 'rgb(24, 119, 242)', '品牌色没命中 facebook: ' + m.facebook.color);
  assert.equal(m.facebook.radius, '10px', 'rounded 形状应跟站点圆角令牌: ' + m.facebook.radius);
  assert.equal(m.github.hasSvg, false, 'github 没有 SVG，不该凭空出现图标');
  assert.equal(m.github.text, 'G', '无图标平台应用首字母兜底: ' + JSON.stringify(m.github.text));
  assert.equal(m.github.color, 'rgb(24, 23, 23)', 'github 的品牌色也要生效: ' + m.github.color);
  assert.equal(m.spotify.tag, 'span', '空链接必须是 span');
  assert.equal(m.spotify.href, null, '空链接不能带 href');
  console.log('SOCIAL-RENDER-OK fallback=' + m.github.text + ' emptyLink=' + m.spotify.tag);
  await page.screenshot({path: out + '/editor-desktop.png'});

  // 三端各自设置宽度：手机给 120px，四个图标必须换行。
  for (const device of ['desktop', 'tablet', 'mobile']) {
    await switchDevice(device, 'before-edit-' + device);
    await editField('宽度', DEVICE_BOX[device], 'layout');
    m = await measure('editor-width-' + device);
    assert.ok(Math.abs(m.rootWidth - DEVICE_BOX[device]) <= 1, device + ' 根宽度没跟着字段走: ' + m.rootWidth);
    assert.ok(m.page <= m.width + 1, device + ' 出现横向滚动: ' + m.page + ' > ' + m.width);
    if (device === 'mobile') {
      assert.ok(m.rows > 1, '120px 窄容器里图标没有换行: rows=' + m.rows);
    } else {
      assert.equal(m.rows, 1, device + ' 宽容器不该换行: rows=' + m.rows);
    }
    console.log('SOCIAL-WRAP-OK ' + device + ' width=' + m.rootWidth + ' rows=' + m.rows);

    // 保存重开：文档逐字一致。
    const saved = await page.evaluate(() => JSON.stringify(window.__wb.doc));
    const response = page.waitForResponse((r) => r.url().endsWith('/api/page/draft/save'));
    await page.click('#wb-save-draft');
    assert.equal((await response).status(), 200, '保存草稿未返回 200');
    await page.reload();
    await settled();
    assert.equal(await page.evaluate(() => JSON.stringify(window.__wb.doc)), saved, device + ' 保存重开后文档不一致');
    await switchDevice(device, 'reopened-' + device);
    console.log('SAVE-REOPEN-OK ' + device);
  }

  // 发布：真实编译 → LocalStore → LocalPublicationStore → ActiveArtifact 静态回读。
  assert.equal(await page.evaluate(async () => {
    const r = await fetch('/fixture/publish', {method: 'POST'});
    await r.text();
    return r.status;
  }), 204, '发布失败');

  for (const [device, width] of [['desktop', 1440], ['tablet', 768], ['mobile', 375]]) {
    await page.setViewport({width, height: 1000, isMobile: width === 375, hasTouch: width === 375});
    const r = await page.goto(base + '/published');
    assert.equal(r.status(), 200);
    assert.equal(r.headers()['x-compile-delta'], '0', device + ' 静态回读触发了重新编译');
    const view = await (await page.$('body')).evaluate(() => {
      const root = document.querySelector('.sky-c-social.sky-social');
      const buttons = [...root.querySelectorAll('.sky-social-btn')];
      const tops = [...new Set(buttons.map((b) => Math.round(b.getBoundingClientRect().top)))];
      const facebook = root.querySelector('[data-platform="facebook"]');
      const github = root.querySelector('[data-platform="github"]');
      const spotify = root.querySelector('[data-platform="spotify"]');
      return {
        rootWidth: Math.round(root.getBoundingClientRect().width),
        rows: tops.length,
        emptyLinks: root.querySelectorAll('a[href=""]').length,
        hasBridge: document.querySelectorAll('[data-wb-field],[data-wb-bridge],#wb-inspector').length,
        facebookColor: getComputedStyle(facebook).backgroundColor,
        githubText: (github.textContent || '').trim(),
        spotifyTag: spotify.tagName.toLowerCase(),
        spotifyHref: spotify.getAttribute('href'),
        page: document.documentElement.scrollWidth,
        width: innerWidth,
      };
    });
    records.push({label: 'published-' + width, ...view});
    assert.equal(view.hasBridge, 0, device + ' 发布页残留编辑器桥');
    assert.ok(view.page <= view.width + 1, device + ' 发布页横向滚动');
    assert.equal(view.emptyLinks, 0, device + ' 发布页出现 a[href=""]');
    assert.equal(view.facebookColor, 'rgb(24, 119, 242)', device + ' 发布页品牌色丢失: ' + view.facebookColor);
    assert.equal(view.githubText, 'G', device + ' 发布页首字母兜底丢失: ' + view.githubText);
    assert.equal(view.spotifyTag, 'span', device + ' 发布页空链接应渲染成 span');
    assert.equal(view.spotifyHref, null, device + ' 发布页空链接带上了 href');
    assert.ok(Math.abs(view.rootWidth - DEVICE_BOX[device]) <= 1, device + ' 发布页根宽度不对: ' + view.rootWidth);
    assert.equal(view.rows, device === 'mobile' ? view.rows : 1, device + ' 发布页换行行数异常');
    if (device === 'mobile') assert.ok(view.rows > 1, '手机端发布页没有换行');
    console.log('PUBLISH-OK ' + device + ' width=' + view.rootWidth + ' rows=' + view.rows);
    await page.screenshot({path: out + '/published-' + width + '.png'});
  }

  assert.deepEqual(network, [], '网络错误');
  assert.deepEqual(errors, [], '控制台错误（网络记录：' + JSON.stringify(network) + '）');
  console.log('NETWORK-ERRORS []');
  console.log('SOCIAL-POLISH2-OK');
  fs.writeFileSync(out + '/records.json', JSON.stringify({records, errors, network}, null, 2));
  } finally {
    if (browser) await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});