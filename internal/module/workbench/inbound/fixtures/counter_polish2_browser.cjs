// 计数器验收：真实工作台 + 真实设备切换 + 逐笔历史 + 真实发布 + 动画插值实测。
//
// 整数模式（小数位 0）走 CSS counter：@property --sky-count 注册成 <integer> 后，
// 关键帧里 from/to 的两个值才会插值出中间数字。descriptor 缺分号时整条 @property
// 作废，浏览器把自定义属性当普通 token，中间值只有 0 或终值两个离散状态 ——
// 本夹具用 Web Animations API 把进度定格在 0% / 50% / 100% 逐点读 computed 值，
// 只要中点不是严格介于两端，就说明插值没发生（缺分号 / 时间线错位都会命中）。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

(async () => {
  const browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
  const page = await browser.newPage();
  const base = process.argv[2];
  const out = process.env.GOWP_COUNTER_SCREENSHOTS || '/home/sky/project/go/wp/tmp/polish-counter-20261128/shots';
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
  let activeDevice = 'desktop';

  await page.setViewport({width: 1440, height: 1000});

  // 画布就绪：预览 iframe 里出现计数器根，且几何补丁与 network 都静下来。
  const settled = async () => {
    await page.waitForFunction(() => {
      const frame = document.querySelector('#wb-canvas');
      const doc = frame && frame.contentDocument;
      return !!doc && !!doc.querySelector('.sky-c-editable.sky-counter') && !frame.dataset.geometryValidating && !window.__wb._geometryPendingPatch;
    });
    await page.waitForNetworkIdle({idleTime: 180, timeout: 3000}).catch(()=>{});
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
    const node = window.__wb.findNode('editable');
    return {node: structuredClone(node), undo: window.__wb.undoStack.length};
  });

  async function openTab(tab) {
    await page.evaluate((t) => {
      window.__wb.select('editable');
      window.__wb.tab = t;
      window.__wb.syncInspector();
    }, tab);
    await settled();
    await checkDevice('tab-' + tab + '-' + activeDevice);
    await page.waitForSelector('#wb-inspector .wb-field');
  }

  // 真实字段：按标签文字找到行，再取行内可输入控件。找不到就报出当前全部标签，
  // 避免"选择器静默匹配到别的字段"。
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
    assert.notDeepEqual(after.node, before.node, label + ' 修改未落到文档 ' + JSON.stringify({want: value, before: before.node.props, after: after.node.props}).slice(0, 600));
    assert.equal(after.undo, before.undo + 1, label + ' 一次动作必须恰好一条历史');
    await page.click('#wb-undo'); await settled();
    assert.deepEqual((await state()).node, before.node, label + ' undo 未还原');
    await page.click('#wb-redo'); await settled();
    assert.deepEqual((await state()).node, after.node, label + ' redo 未重放');
    records.push({field: label, device: activeDevice, before, after});
    console.log('HISTORY-OK ' + activeDevice + ' ' + label + ' delta=1');
    return after.node.props;
  }

  // 「按设备隐藏」是合并控件：三端各一个按钮，按文字点。
  async function toggleHide(deviceLabel) {
    await openTab('layout');
    const before = await state();
    // 分段取样：同步点击一帧、微任务后、300ms 后各读一次栈长，
    // 用来区分"一次点击同步写两条历史"与"点击后又有一个异步提交"。
    // 真实鼠标点击（不是 evaluate 里的 element.click()）：一次动作一条历史
    // 这条断言只有在真实指针事件下才有意义。
    const s0 = await page.evaluate(() => window.__wb.undoStack.length);
    const buttons = await page.$$('#wb-inspector .wb-hideon-row .wb-hideon-btn');
    let clicked = false;
    for (const button of buttons) {
      const text = await (await button.getProperty('textContent')).jsonValue();
      if (text.trim() !== deviceLabel) continue;
      await button.click();
      clicked = true;
      break;
    }
    assert.ok(clicked, '按设备隐藏控件里没有 ' + deviceLabel + ' 按钮');
    const s1 = await page.evaluate(() => window.__wb.undoStack.length);
    await new Promise((r) => setTimeout(r, 300));
    const s2 = await page.evaluate(() => window.__wb.undoStack.length);
    const stamps = {s0, s1, s2};
    console.log('HIDE-STAMPS ' + JSON.stringify(stamps));
    await settled();
    const after = await state();
    if (after.undo !== before.undo + 1) {
      // 一次点击写两条历史时，先取出这两条内容：重复快照与"中间又改了一次"
      // 是两种完全不同的缺陷，不能只看数字。
      const diag = await page.evaluate(() => {
        const stack = window.__wb.undoStack;
        const a = JSON.parse(stack[stack.length - 2]);
        const b = JSON.parse(stack[stack.length - 1]);
        // 逐叶子对比两条历史，指出第二次快照到底动了什么。
        const walkDiff = (x, y) => {
          const diff = [];
          (function walk(p, q, path) {
            if (diff.length > 12) return;
            if (p === q) return;
            const objectP = p && typeof p === 'object';
            const objectQ = q && typeof q === 'object';
            if (!objectP || !objectQ) { diff.push(path + ': ' + JSON.stringify(p) + ' -> ' + JSON.stringify(q)); return; }
            const keys = new Set([...Object.keys(p), ...Object.keys(q)]);
            keys.forEach((k) => walk(p[k], q[k], path ? path + '.' + k : k));
          })(x, y, '');
          return diff;
        };
        const all = stack.slice(-3).map((s) => JSON.parse(s));
        return {
          len: stack.length,
          tail: stack.slice(-3).map((s) => s.length),
          diff45: walkDiff(all[0], all[1]),
          diff56: walkDiff(all[1], all[2]),
        };
      });
      console.log('HIDE-DIAG ' + JSON.stringify({before: before.undo, after: after.undo, diag}));
    }
    assert.equal(after.undo, before.undo + 1, '隐藏开关一次动作必须恰好一条历史');
    records.push({field: '按设备隐藏 ' + deviceLabel, before, after});
    console.log('HISTORY-OK ' + activeDevice + ' 隐藏' + deviceLabel + ' delta=1');
  }

  // 画布内几何：根与标签的实际盒。
  async function measureEditor(label) {
    const frame = await (await page.$(FRAME)).contentFrame();
    const m = await frame.evaluate(() => {
      const root = document.querySelector('.sky-c-editable.sky-counter');
      // checkVisibility 才是"看不看得见"：祖先 display:none 时子元素的
      // computed display 仍是自己的值，只看 display 会把隐藏误判成可见。
      const box = (el) => (el ? {left: el.getBoundingClientRect().left, width: el.getBoundingClientRect().width, height: el.getBoundingClientRect().height, display: getComputedStyle(el).display, visible: el.checkVisibility({checkOpacity: true, checkVisibilityCSS: true})} : null);
      const label = root && root.querySelector('.sky-counter-label');
      return {
        root: box(root),
        label: box(label),
        rootClient: root ? root.clientWidth : 0,
        page: document.documentElement.scrollWidth,
        width: innerWidth,
      };
    });
    records.push({label, ...m});
    assert.ok(m.page <= m.width + 1, label + ' 页面出现横向滚动');
    return m;
  }

  try {
    await page.goto(base + '/editor');
    assert.equal(await page.evaluate(async () => {
      const r = await fetch('/fixture/reset', {method: 'POST'});
      await r.arrayBuffer();
      return r.status;
    }), 204);
    await page.reload();
    await settled();

    // 只有布局宽度是分端字段（Advanced.Width），三端各给一个不同值。
  const DEVICE_WIDTH_PX = {desktop: 240, tablet: 200, mobile: 160};
  for (const [device, width, frameWidth] of [['desktop', 1440, 1096], ['tablet', 768, 768], ['mobile', 375, 375]]) {
      activeDevice = device;
      await page.setViewport({width: 1440, height: 1000, isMobile: false, hasTouch: false});
      // 设备由工作台按钮决定，外壳始终 1440：切完再核一次真实 iframe 宽度。
      await switchDevice(device, 'before-edit-' + device);
      assert.equal(frameWidth, DEVICE_WIDTH[device]);

      const perDevice = DEVICE_WIDTH_PX[device];
      // 内容字段是单值（counter.go 里 Start/End/Duration 是 float64、Label 是 string，
      // 都不分端）：只在桌面写一次，写三次会互相覆盖。三端的差异由布局宽度与隐藏承担。
      if (device === 'desktop') {
        await editField('结束值', 2400, 'content');
        await editField('动画时长(s)', 3, 'content');
        await editField('标签', '累计客户数', 'content');
      }

      // 布局：宽度让根变窄，标签必须跟着根走（B16：曾经是根元素之外的兄弟节点）。
      await editField('宽度', perDevice, 'layout');
      let m = await measureEditor('editor-width-' + device);
      assert.ok(m.label, '标签不在根元素内（宽度/隐藏会对它无效）');
      assert.ok(Math.abs(m.label.width - m.rootClient) <= 1, device + ' 标签未跟随根宽度: label=' + m.label.width + ' root=' + m.rootClient);

      // 手机隐藏：根与标签必须一起消失（标签跟着根的可见性走）。
      if (device === 'mobile') {
        await toggleHide('手机');
        m = await measureEditor('editor-hidden-mobile');
        assert.ok(m.root.display === 'none' && m.root.width === 0 && m.root.height === 0 && !m.root.visible, '手机隐藏后根仍可见: ' + JSON.stringify(m.root));
        assert.ok(!m.label.visible && m.label.width === 0 && m.label.height === 0, '手机隐藏后标签仍可见: ' + JSON.stringify(m.label));
        console.log('HIDE-FOLLOWS-ROOT mobile');
        await toggleHide('手机');
      }

      // 保存重开：文档逐字一致，设备重新切回同一端。
      const saved = await page.evaluate(() => JSON.stringify(window.__wb.doc));
      const response = page.waitForResponse((r) => r.url().endsWith('/api/page/draft/save'));
      await page.click('#wb-save-draft');
      assert.equal((await response).status(), 200, '保存草稿未返回 200');
      await page.reload();
      await settled();
      assert.equal(await page.evaluate(() => JSON.stringify(window.__wb.doc)), saved, device + ' 保存重开后文档不一致');
      await switchDevice(device, 'reopened-' + device);
      console.log('SAVE-REOPEN-OK ' + device);
      await page.screenshot({path: out + '/editor-' + device + '.png'});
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
      const view = await page.evaluate(() => {
        const root = document.querySelector('.sky-c-editable.sky-counter');
        const label = root && root.querySelector('.sky-counter-label');
        const box = (el) => (el ? {width: el.getBoundingClientRect().width, height: el.getBoundingClientRect().height, display: getComputedStyle(el).display} : null);
        return {
          root: box(root),
          label: box(label),
          labelText: label ? label.textContent.trim() : null,
          hasBridge: document.querySelectorAll('[data-wb-field],[data-wb-bridge],#wb-inspector').length,
          page: document.documentElement.scrollWidth,
          width: innerWidth,
        };
      });
      records.push({label: 'published-' + width, ...view});
      assert.equal(view.hasBridge, 0, device + ' 发布页残留编辑器桥');
      assert.ok(view.page <= view.width + 1, device + ' 发布页横向滚动');
      assert.equal(view.labelText, '累计客户数', device + ' 标签文案未随保存保留');
      assert.ok(Math.abs(view.root.width - DEVICE_WIDTH_PX[device]) <= 1, device + ' 发布页根宽度没跟着分端宽度: ' + view.root.width);
      if (device === 'mobile') {
        // 前面在手机端开过又关掉隐藏，这里应恢复可见。
        assert.notEqual(view.root.display, 'none', '手机端隐藏开关关掉后仍不可见');
      }
      await page.screenshot({path: out + '/published-' + width + '.png'});
    }

    // 动画插值实测：把进度定格在 0% / 50% / 100%，逐点读 computed 自定义属性。
    // @property 缺分号时中间值只会在两端之间离散跳变（50% 仍是起点），此断言必红。
    await page.setViewport({width: 1440, height: 1000});
    await page.goto(base + '/published');
    const anim = await page.evaluate(() => {
      const el = document.querySelector('.sky-c-editable.sky-counter');
      const list = el.getAnimations();
      const a = list.find((x) => x.animationName === 'sky-counter-run');
      if (!a) return {found: false, names: list.map((x) => x.animationName || x.constructor.name)};
      a.pause();
      const read = (ms) => {
        a.currentTime = ms;
        const cs = getComputedStyle(el);
        return {
          count: cs.getPropertyValue('--sky-count').trim(),
          reset: cs.getPropertyValue('counter-reset').trim(),
        };
      };
      const timing = a.effect.getTiming();
      const timeline = a.timeline;
      return {
        found: true,
        duration: timing.duration,
        fill: timing.fill,
        easing: timing.easing,
        hasSubject: !!(timeline && timeline.subject),
        timelineCtor: timeline ? timeline.constructor.name : null,
        end: parseFloat(document.querySelector('.sky-c-editable.sky-counter').getAttribute('data-end') || '0'),
        at0: read(0),
        at25: read(timing.duration * 0.25),
        at50: read(timing.duration * 0.5),
        at75: read(timing.duration * 0.75),
        atEnd: read(timing.duration),
      };
    });
    records.push({label: 'animation', ...anim});
    assert.ok(anim.found, '发布页没有 sky-counter-run 动画: ' + JSON.stringify(anim.names));
    assert.equal(anim.duration, 3000, '动画时长没有跟着「动画时长(s)」字段走: ' + anim.duration);
    assert.ok(!anim.hasSubject && anim.timelineCtor !== 'ViewTimeline', '计步动画仍绑在滚动时间线上（duration 不掌控进度）');
    assert.equal(anim.at0.count, '0', '0% 时的计数起始值不对: ' + JSON.stringify(anim.at0));
    assert.equal(anim.atEnd.count, '2400', '100% 时的计数终值不对: ' + JSON.stringify(anim.atEnd));
    const mid = Number(anim.at50.count);
    assert.ok(Number.isFinite(mid) && mid > 0 && mid < 2400, '50% 时没有插值出中间值（@property 未注册）: ' + JSON.stringify(anim.at50));
    assert.ok(Number(anim.at25.count) < mid && mid < Number(anim.at75.count), '中间值不是单调递增，插值未发生: ' + JSON.stringify([anim.at25, anim.at50, anim.at75]));
    assert.ok(anim.at50.reset.includes(String(Math.round(mid))), 'counter-reset 没跟着 --sky-count 走: ' + JSON.stringify(anim.at50));
    console.log('COUNTER-INTERPOLATION 0/600/1200/1800/2400 = ' + [anim.at0, anim.at25, anim.at50, anim.at75, anim.atEnd].map((x) => x.count).join('/'));
    await page.screenshot({path: out + '/published-animation-mid.png'});

    // 小数位模式仍走内嵌脚本：有 data-counter 属性，没有 @property 依赖，终值带两位小数。
    const decimal = await page.evaluate(async () => {
      const el = document.querySelector('.sky-c-decimal.sky-counter');
      if (!el) return {found: false};
      const deadline = performance.now() + 8000;
      while (performance.now() < deadline) {
        if ((el.querySelector('.sky-counter-value').textContent || '').trim() === '99.50') break;
        await new Promise((r) => setTimeout(r, 60));
      }
      return {
        found: true,
        hasAttr: el.hasAttribute('data-counter'),
        decimals: el.getAttribute('data-decimals'),
        duration: el.getAttribute('data-duration'),
        value: (el.querySelector('.sky-counter-value').textContent || '').trim(),
        prefix: (el.querySelector('.sky-counter-prefix') || {}).textContent || '',
      };
    });
    records.push({label: 'decimal', ...decimal});
    assert.ok(decimal.found, '小数位模式节点缺失');
    assert.equal(decimal.hasAttr, true, '小数位模式没有走脚本路径');
    assert.equal(decimal.decimals, '2');
    assert.equal(decimal.value, '99.50', '小数位模式终值不对: ' + decimal.value);
    assert.equal(decimal.prefix.trim(), '$');
    console.log('DECIMAL-MODE-OK ' + decimal.value);

    assert.deepEqual(errors, [], '控制台错误');
    assert.deepEqual(network, [], '网络错误');
    console.log('NETWORK-ERRORS []');
    console.log('COUNTER-POLISH2-OK');
  } finally {
    fs.writeFileSync(out + '/records.json', JSON.stringify({records, errors, network}, null, 2));
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
