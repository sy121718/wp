// 圆角三端验收：真实工作台 + 真实设备切换 + 真历史 + 真发布。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');
(async () => {
  const browser = await launch({headless: true, args: ['--no-sandbox', '--disable-gpu']});
  const page = await browser.newPage();
  const base = process.argv[2];
  const out = process.env.GOWP_RADIUS_SCREENSHOTS || '/home/sky/project/go/wp/tmp/polish-radius-20261128/shots';
  fs.mkdirSync(out, {recursive: true});
  page.setDefaultTimeout(20000);
  const errors = [], network = [], records = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('requestfailed', r => network.push(r.url() + ': ' + ((r.failure() && r.failure().errorText) || '')));
  page.on('response', r => { if (r.status() >= 400) network.push(r.status() + ' ' + r.url()); });
  await page.setViewport({width: 1440, height: 1000});
  // 预览使用隔离 iframe。通过浏览器测试句柄读取子文档，父页面无法直接访问它。
  const canvas = async () => (await page.waitForSelector('#wb-canvas')).contentFrame();
  const settled = async () => {
    await page.waitForFunction(() => !document.querySelector('#wb-canvas')?.dataset.geometryValidating && !window.__wb._geometryPendingPatch);
    await page.waitForNetworkIdle({idleTime: 180, timeout: 3000}).catch(()=>{});
    await (await canvas()).waitForFunction(() => !!document.querySelector('.sky-c-radius'));
  };
  const DEVICE_WIDTH = {desktop: 1056, tablet: 768, mobile: 375};
  async function checkDevice(device, label) {
    const width = DEVICE_WIDTH[device];
    await page.waitForFunction(d => window.__wb.device === d, {}, device);
    const actual = await page.evaluate(() => ({device: window.__wb.device, shell: innerWidth}));
    actual.width = await (await canvas()).evaluate(() => innerWidth);
    assert.deepEqual(actual, {device: device, width: width, shell: 1440}, label + ' 真实设备与外壳');
    records.push({label: label, actual: actual});
  }
  const SLOT = '[data-wb-slot="advanced.radius.desktop.topLeft"]';
  const CORNERS = ['topLeft', 'topRight', 'bottomRight', 'bottomLeft'];
  const VALUED = {
    desktop: ['12px', '13px', '14px', '15px'],
    tablet: ['8px', '9px', '10px', '11px'],
    mobile: ['4px', '5px', '6px', '7px'],
  };
  const docRadius = () => page.evaluate(() => {
    const node = window.__wb.findNode('radius');
    return structuredClone((node.props.advanced && node.props.advanced.radius) || {});
  });
  const undoLen = () => page.evaluate(() => window.__wb.undoStack.length);
  async function checkShortFields() {
    for (const [tab, fields] of Object.entries({
      style: {fontSize: '.wb-size-row', lineHeight: 'input[type=text]', fontWeight: '.wbs-trigger'},
      layout: {position: '.wbs-trigger'},
      motion: {'interaction.entranceDelay': 'input[type=number]', 'interaction.entranceDuration': '.wb-seg', 'interaction.hoverEffect': '.wbs-trigger'},
    })) {
      await page.click('.wb-tabs [data-tab="' + tab + '"]');
      await settled();
      for (const [key, selector] of Object.entries(fields)) {
        const rects = await page.$eval('[data-prop-key="advanced.' + key + '"]', (row, selector) => {
          row.closest('details').open = true;
          const label = row.querySelector('label').getBoundingClientRect();
          const control = row.querySelector(selector);
          const box = control.getBoundingClientRect();
          const range = row.querySelector('input[type=range]');
          return {
            aligned: box.width > 0 && label.right <= box.left && Math.abs(label.y + label.height / 2 - box.y - box.height / 2) < 3,
            width: box.width, align: getComputedStyle(control).textAlign, slider: range?.offsetWidth,
          };
        }, selector);
        assert.ok(rects.aligned, key + ' 标签与控件同行且不重叠');
        if (key === 'fontSize') assert.ok(rects.slider >= 48, '字号滑块有足够拖动空间');
        if (selector.startsWith('input')) {
          assert.ok(rects.width <= 100, key + ' 使用紧凑数值框');
          assert.equal(rects.align, 'right');
        }
      }
    }
    const fits = await page.$eval('[data-prop-key="advanced.interaction.entranceDelay"]', row => {
      row.style.width = '184px';
      row.querySelector('label').textContent = 'An exceptionally long translated animation delay label';
      const reset = row.querySelector('.wb-prop-reset');
      reset.hidden = false;
      const input = row.querySelector('input').getBoundingClientRect();
      const label = row.querySelector('label').getBoundingClientRect();
      const button = reset.getBoundingClientRect();
      return row.scrollWidth <= row.clientWidth && label.bottom <= input.top && button.right <= input.left;
    });
    assert.ok(fits, '窄面板长译文可折行，复位与输入框不重叠');
    await openStyle();
  }
  async function openStyle() {
    await page.evaluate(() => { window.__wb.select('radius'); window.__wb.tab = 'style'; window.__wb.syncInspector(); });
    await settled();
    await page.$eval(SLOT, e => { e.closest('details').open = true; });
    await page.waitForSelector(SLOT + ' .wb-margin-side input');
  }
  async function setCorner(device, index, value) {
    const corner = CORNERS[index];
    const label = device + '.' + corner;
    const beforeDoc = await docRadius();
    const beforeUndo = await undoLen();
    const inputs = await page.$$(SLOT + ' .wb-margin-side input');
    assert.equal(inputs.length, 4, label + ' 四角输入');
    const el = inputs[index];
    await el.click();
    await el.focus();
    await page.keyboard.down('Control');
    await page.keyboard.press('A');
    await page.keyboard.up('Control');
    await page.keyboard.sendCharacter(value);
    await page.keyboard.press('Tab');
    await settled();
    const afterDoc = await docRadius();
    assert.equal(afterDoc[device] && afterDoc[device][corner], value, label + ' 写入当前端');
    assert.notDeepEqual(afterDoc, beforeDoc, label + ' 真实变更');
    assert.equal(await undoLen(), beforeUndo + 1, label + ' 一次动作恰一条历史');
    await page.click('#wb-undo');
    await settled();
    assert.deepEqual(await docRadius(), beforeDoc, label + ' undo 回到前值');
    assert.equal(await undoLen(), beforeUndo, label + ' undo 历史回退一条');
    await page.click('#wb-redo');
    await settled();
    assert.deepEqual(await docRadius(), afterDoc, label + ' redo 回到新值');
    assert.equal(await undoLen(), beforeUndo + 1, label + ' redo 历史恢复一条');
    records.push({label: label, value: value});
    console.log('CORNER-HISTORY-OK ' + label + ' ' + value);
  }
  function normalizeRadius(list) {
    return list.map(v => String(v).split(' ')[0]);
  }
  async function auditFrame(label, device) {
    const frame = await canvas();
    // 重做后预览异步应用样式，先等到当前断点的四个角都已更新，再测量布局。
    await frame.waitForFunction(expected => {
      const el = document.querySelector('.sky-c-radius');
      if (!el) return false;
      const c = getComputedStyle(el);
      return [c.borderTopLeftRadius, c.borderTopRightRadius, c.borderBottomRightRadius, c.borderBottomLeftRadius]
        .every((value, index) => value.split(' ')[0] === expected[index]);
    }, {}, VALUED[device]);
    const s = await frame.evaluate(() => {
      const e = document.querySelector('.sky-c-radius');
      const c = getComputedStyle(e);
      const r = e.getBoundingClientRect();
      const range = document.createRange();
      range.selectNodeContents(e);
      return {
        radius: [c.borderTopLeftRadius, c.borderTopRightRadius, c.borderBottomRightRadius, c.borderBottomLeftRadius],
        overflow: e.ownerDocument.documentElement.scrollWidth,
        viewport: e.ownerDocument.documentElement.clientWidth,
        rect: {left: r.left, right: r.right, top: r.top, bottom: r.bottom},
        text: e.textContent.trim(),
        rects: [...range.getClientRects()].filter(x => x.width > 0).map(x => ({left: x.left, right: x.right, top: x.top, bottom: x.bottom})),
        diag: {tag: e.tagName, cls: String(e.className), propType: typeof c.borderTopLeftRadius, viaGet: c.getPropertyValue ? c.getPropertyValue('border-top-left-radius') : 'n/a'},
      };
    });
    assert.deepEqual(normalizeRadius(s.radius), VALUED[device], label + ' 实时预览四角');
    assert.ok(s.overflow <= s.viewport + 1, label + ' 预览无横溢');
    assert.ok(s.text.length > 0, label + ' 文本存在');
    for (const r of s.rects) {
      assert.ok(r.left >= s.rect.left - 1 && r.right <= s.rect.right + 1, label + ' 文本落在盒内');
    }
    records.push({label: label, preview: s});
    console.log('PREVIEW-RADIUS-OK ' + label + ' ' + JSON.stringify(normalizeRadius(s.radius)));
  }
  try {
    await page.goto(base + '/editor');
    assert.equal(await page.evaluate(async () => { const r = await fetch('/fixture/reset', {method: 'POST'}); await r.arrayBuffer(); return r.status; }), 204);
    await page.reload();
    await settled();
    for (const device of ['desktop', 'tablet', 'mobile']) {
      await page.click('#wb-device-' + device);
      await settled();
      await checkDevice(device, 'switch-' + device);
      await openStyle();
      if (device === 'desktop') await checkShortFields();
      const activeDevice = await page.$eval(SLOT + ' .wb-device-switcher .wb-device-btn.is-active', e => e.dataset.device);
      assert.equal(activeDevice, device, device + ' 合并控件的设备切换器当前端');
      const selectors = ['.wb-inspector-device .wb-dev-pill', SLOT + ' .wb-device-switcher .wb-device-btn'];
      for (const selector of selectors) {
        const icons = await page.$$eval(selector, buttons => buttons.map(button => {
          const device = button.dataset.wbSetDevice || button.dataset.device;
          const svg = button.querySelector('svg');
          return {
            device, pressed: button.getAttribute('aria-pressed'),
            matches: !!svg && svg.isEqualNode(document.querySelector('#wb-device-' + device + ' svg')),
            label: button.getAttribute('aria-label'), title: button.title,
            text: button.textContent.trim()
          };
        }));
        assert.deepEqual(icons.map(icon => icon.device), ['desktop','tablet','mobile']);
        for (const icon of icons) {
          assert.ok(icon.matches && icon.label && icon.title, '复用顶栏设备图标并保留完整名称');
          assert.equal(icon.text, '', '图标按钮无文字缩写');
          assert.equal(icon.pressed, String(icon.device === device));
        }
      }
      if (device !== 'desktop') {
        const inherited = await docRadius();
        assert.equal(inherited[device], undefined, device + ' 初始继承：无覆盖键');
        assert.equal(await page.$eval(SLOT + ' .wb-margin-side input', e => e.value), '', device + ' 空值即继承');
        // 空角显示继承来的值与来源端：前一端刚写过四角，占位符要逐字对上。
        const from = device === 'tablet' ? 'desktop' : 'tablet';
        const hints = await page.$$eval(SLOT + ' .wb-margin-side input', els => els.map(e => ({ph: e.placeholder, title: e.title, cls: String(e.className)})));
        assert.deepEqual(hints.map(h => h.ph), VALUED[from], device + ' 占位符逐角显示继承值');
        assert.ok(hints.every(h => h.title.includes('继承自' + (from === 'desktop' ? '桌面' : '平板'))), device + ' 每角标注来源端');
        assert.ok(hints.every(h => h.cls.includes('is-inherited')), device + ' 继承角弱色斜体');
        console.log('INHERIT-HINT-OK ' + device + ' from=' + from);
      }
      for (let i = 0; i < 4; i++) await setCorner(device, i, VALUED[device][i]);
      await auditFrame('preview-' + device, device);
      // 截图前把圆角控件滚到面板中部：图里要能看到设备切换器与四角值。
      await page.evaluate(sel => { const el = document.querySelector(sel); if (el) el.scrollIntoView({block: 'center'}); }, SLOT);
      await page.screenshot({path: out + '/editor-' + device + '.png'});
    }
    const expected = {};
    for (const device of ['desktop', 'tablet', 'mobile']) {
      expected[device] = {};
      CORNERS.forEach((corner, index) => { expected[device][corner] = VALUED[device][index]; });
    }
    // 命名样式不应携带标题内容、定位或间距。套用后单次撤销即可恢复。
    await openStyle();
    await page.click('.wb-style-library summary');
    await page.type('[data-style-name]', '圆角');
    await page.click('[data-style-save]');
    const stored = await page.evaluate(() => JSON.parse(localStorage.getItem('go_wp:styles:proj')));
    assert.equal(stored[0].name, '圆角');
    assert.deepEqual(Object.keys(stored[0].props), ['advanced']);
    assert.deepEqual(Object.keys(stored[0].props.advanced).sort(), ['border','radius']);
    await page.click(SLOT + ' .wb-prop-options button');
    await settled();
    const beforeApply = await docRadius(), beforeApplyHistory = await undoLen();
    assert.equal(beforeApply.mobile.topLeft, '0px');
    if (!await page.$eval('.wb-style-library', e => e.open)) await page.click('.wb-style-library summary');
    await page.click('[data-style-use]');
    await settled();
    assert.deepEqual(await docRadius(), expected);
    assert.equal(await undoLen(), beforeApplyHistory+1);
    await page.click('#wb-undo');
    await settled();
    assert.deepEqual(await docRadius(), beforeApply);
    await page.click('#wb-redo');
    await settled();
    assert.deepEqual(await docRadius(), expected);
    console.log('STYLE-LIBRARY-OK');
    const savedJSON = await page.evaluate(() => JSON.stringify(window.__wb.doc));
    const saveResponse = page.waitForResponse(r => r.url().endsWith('/api/page/draft/save'));
    await page.click('#wb-save-draft');
    assert.equal((await saveResponse).status(), 200, '保存草稿');
    await page.reload();
    await settled();
    assert.equal(await page.evaluate(() => JSON.stringify(window.__wb.doc)), savedJSON, '保存重开 JSON 逐字一致');
    assert.deepEqual(await docRadius(), expected, '重开后三端圆角结构');
    console.log('SAVE-REOPEN-OK');
    assert.equal(await page.evaluate(async () => { const r = await fetch('/fixture/publish', {method: 'POST'}); await r.text(); return r.status; }), 204, '发布写产物');
    for (const pair of [[1440, 'desktop'], [768, 'tablet'], [375, 'mobile']]) {
      const width = pair[0], device = pair[1];
      await page.setViewport({width: width, height: 1000, isMobile: width === 375, hasTouch: width === 375});
      const resp = await page.goto(base + '/published');
      assert.equal(resp.status(), 200, device + ' 静态页状态');
      assert.equal(resp.headers()['x-compile-delta'], '0', device + ' 静态 GET 不触发编译');
      const s = await page.$eval('.sky-c-radius', e => {
        const c = getComputedStyle(e);
        const r = e.getBoundingClientRect();
        const range = document.createRange();
        range.selectNodeContents(e);
        return {
          radius: [c.borderTopLeftRadius, c.borderTopRightRadius, c.borderBottomRightRadius, c.borderBottomLeftRadius],
          overflow: document.documentElement.scrollWidth,
          viewport: document.documentElement.clientWidth,
          rect: {left: r.left, right: r.right, top: r.top, bottom: r.bottom},
          rects: [...range.getClientRects()].filter(x => x.width > 0).map(x => ({left: x.left, right: x.right})),
        };
      });
      assert.deepEqual(normalizeRadius(s.radius), VALUED[device], device + ' 发布产物四角');
      assert.ok(s.overflow <= s.viewport + 1, device + ' 发布页无横溢');
      for (const box of s.rects) assert.ok(box.left >= s.rect.left - 1 && box.right <= s.rect.right + 1, device + ' 文本落在盒内');
      assert.equal(await page.$$eval('[data-wb-field],[data-wb-bridge],[contenteditable],#wb-inspector', a => a.length), 0, device + ' 发布页无编辑器痕迹');
      await page.screenshot({path: out + '/published-' + width + '.png'});
      records.push({label: 'published-' + device, radius: normalizeRadius(s.radius)});
      console.log('PUBLISHED-RADIUS-OK ' + device + ' ' + JSON.stringify(normalizeRadius(s.radius)));
    }
    assert.deepEqual(errors, [], '控制台错误');
    assert.deepEqual(network, [], '网络错误');
    console.log('RADIUS-EDITOR-POLISH-OK');
  } catch (e) {
    try {
      await page.screenshot({path: out + '/failure.png', fullPage: true});
      console.log('FAIL-DOM ' + JSON.stringify(await page.evaluate(() => ({device: window.__wb && window.__wb.device, inspector: document.querySelector('#wb-inspector') && document.querySelector('#wb-inspector').innerText, notice: window.__wb && window.__wb.notice}))));
    } catch (ignored) { /* 页面已关时不再盖住原始错误 */ }
    console.error("FAIL-NETWORK", JSON.stringify(network));
    console.log('FAIL-RECORDS ' + JSON.stringify(records));
    throw e;
  } finally {
    fs.writeFileSync(out + '/records.json', JSON.stringify({records: records, errors: errors, network: network}, null, 2));
    await browser.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
