// 三端继承验收：真实工作台 + 真实设备切换 + 真历史 + 真发布。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');
const { canvasFrame, canvasReady, desktopWidth } = require('./canvas-frame.cjs');
(async () => {
  const browser = await launch({headless: true, args: ['--no-sandbox', '--disable-gpu']});
  const page = await browser.newPage();
  const base = process.argv[2];
  const out = process.env.GOWP_INHERIT_SCREENSHOTS || '/tmp/gowp-responsive-inherit';
  fs.mkdirSync(out, {recursive: true});
  page.setDefaultTimeout(20000);
  const errors = [], network = [], records = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('requestfailed', r => network.push(r.url() + ': ' + ((r.failure() && r.failure().errorText) || '')));
  page.on('response', r => { if (r.status() >= 400) network.push(r.status() + ' ' + r.url()); });
  await page.setViewport({width: 1440, height: 1000});
  // 预览使用隔离 iframe。通过浏览器测试句柄读取子文档，父页面无法直接访问它。
  const canvas = () => canvasFrame(page);
  const settled = async () => {
    await canvasReady(page, '.sky-c-sd');
    await page.waitForNetworkIdle({idleTime: 180, timeout: 3000}).catch(() => {});
  };
  const DEVICE_WIDTH = {tablet: 768, mobile: 375};
  const computedHeight = async () => (await canvas()).$eval('.sky-c-sd', el => Math.round(el.getBoundingClientRect().height));
  async function switchDevice(d) {
    await page.click('#wb-device-' + d);
    await page.waitForFunction(dev => window.__wb.device === dev, {}, d);
    await settled();
    assert.equal(await (await canvas()).evaluate(() => innerWidth), d === 'desktop' ? await desktopWidth(page) : DEVICE_WIDTH[d]);
  }
  const docHeight = () => page.evaluate(() => {
    const adv = window.__wb.findNode('sd').props.advanced || {};
    return adv.height === undefined ? null : structuredClone(adv.height);
  });
  const undoLen = () => page.evaluate(() => window.__wb.undoStack.length);
  const SLOT = '[data-wb-slot="advanced.height"]';
  async function typeHeight(value) {
    const input = await page.waitForSelector(SLOT + ' .wb-size-value');
    const beforeDoc = JSON.stringify(await docHeight());
    const beforeUndo = await undoLen();
    await input.click();
    await page.keyboard.down('Control');
    await page.keyboard.press('A');
    await page.keyboard.up('Control');
    if (value === '') await page.keyboard.press('Backspace');
    else await page.keyboard.sendCharacter(value);
    await input.evaluate(e => e.blur());
    await settled();
    return {beforeDoc: beforeDoc, beforeUndo: beforeUndo, undo: await undoLen(), doc: await docHeight(), height: await computedHeight()};
  }
  try {
    await page.goto(base + '/editor');
    assert.equal(await page.evaluate(async () => { const r = await fetch('/fixture/reset', {method: 'POST'}); await r.arrayBuffer(); return r.status; }), 204);
    await page.reload();
    await settled();
    // ① 未写 height：整块缺失 → 组件设计预设（120 / 90 / 64）。
    for (const pair of [['desktop', 120], ['tablet', 90], ['mobile', 64]]) {
      await switchDevice(pair[0]);
      assert.equal(await computedHeight(), pair[1], '设计预设 ' + pair[0]);
      assert.equal(await docHeight(), null, '预设不落盘 ' + pair[0]);
      console.log('PRESET-OK ' + pair[0] + ' ' + pair[1]);
    }
    // ② 只写桌面 140：平板/手机必须继承 140，而不是各自回落到 90 / 64。
    await switchDevice('desktop');
    await page.evaluate(() => { window.__wb.select('sd'); window.__wb.tab = 'layout'; window.__wb.syncInspector(); });
    await settled();
    // 快捷尺寸、已修改筛选和组复位走与手输一致的撤销链路。
    const width = '[data-prop-key="advanced.width"]';
    const original = await undoLen();
    await page.click(width+' [data-size-mode="100%"]');
    await settled();
    const widthOf = () => page.evaluate(() => window.__wb.findNode('sd').props.advanced?.width?.desktop);
    assert.equal(await widthOf(), '100%');
    await page.type('[data-prop-search]', 'width');
    await page.click('[data-prop-changed]');
    assert.equal(await page.$eval(SLOT, e => e.getClientRects().length), 0, '筛选隐藏无关字段');
    await page.click('[data-wb-section="size"] summary .wb-prop-reset');
    await settled();
    assert.equal(await widthOf(), undefined);
    assert.equal(await undoLen(), original+2);
    await page.click('#wb-undo');
    await settled();
    assert.equal(await widthOf(), '100%');
    await page.click(width+' .wb-prop-reset');
    await settled();
    assert.equal(await widthOf(), undefined);
    await page.click('[data-prop-changed]');
    await page.$eval('[data-prop-search]', e => {e.value='';e.dispatchEvent(new Event('input'))});
    const desktopWrite = await typeHeight('140px');
    assert.deepEqual(desktopWrite.doc, {desktop: '140px'}, '文档只落桌面一端');
    assert.equal(desktopWrite.undo, desktopWrite.beforeUndo + 1, '桌面写入恰好一步历史');
    assert.equal(desktopWrite.height, 140, '桌面渲染 140');
    console.log('DESKTOP-WRITE-OK ' + JSON.stringify(desktopWrite));
    for (const device of ['tablet', 'mobile']) {
      await switchDevice(device);
      assert.equal(await computedHeight(), 140, device + ' 继承桌面 140');
      const style = await page.$eval(SLOT + ' .wb-size-value', e => getComputedStyle(e).fontStyle);
      assert.equal(style, 'italic', device + ' 继承值以斜体标识');
      // 提示必须说出「从哪一端继承」，否则作者不知道该切回哪端去改。
      const hint = await page.$eval(SLOT, e => {
        // data-wb-slot 挂在槽位上，继承标记在槽内的 .wb-field 上。
        const field = e.matches('.wb-field') ? e : e.querySelector('.wb-field');
        return {note: e.querySelector('.wb-inherit-note') && e.querySelector('.wb-inherit-note').textContent, title: field && field.title, from: field && field.dataset.inheritedFrom};
      });
      assert.equal(hint.note, '继承自桌面', device + ' 标注来源端');
      assert.equal(hint.from, 'desktop', device + ' data-inherited-from');
      assert.ok(hint.title.includes('继承自桌面') && hint.title.includes('140px'), device + ' title 带来源端与值');
      console.log('INHERIT-OK ' + device + ' 140 hint=' + hint.note);
    }
    records.push({label: 'inherit-after-desktop', doc: await docHeight()});
    // ③ 平板显式写 60 → 只影响平板；清空 → 回到继承 140。
    await switchDevice('tablet');
    await page.evaluate(() => { window.__wb.tab = 'layout'; window.__wb.syncInspector(); });
    await settled();
    const tabletWrite = await typeHeight('60px');
    assert.deepEqual(tabletWrite.doc, {desktop: '140px', tablet: '60px'}, '平板显式覆盖');
    assert.equal(tabletWrite.undo, tabletWrite.beforeUndo + 1, '平板写入恰好一步历史');
    assert.equal(tabletWrite.height, 60, '平板渲染 60');
    assert.equal(await page.$eval(SLOT + ' .wb-inherit-note', e => e.textContent).catch(() => null), null, '本端有值时不再标继承');
    console.log('TABLET-OVERRIDE-OK ' + JSON.stringify(tabletWrite));
    const tabletClear = await typeHeight('');
    assert.deepEqual(tabletClear.doc, {desktop: '140px'}, '清空删掉覆盖键');
    assert.equal(tabletClear.undo, tabletClear.beforeUndo + 1, '清空恰好一步历史');
    assert.equal(tabletClear.height, 140, '清空后回到继承 140');
    assert.equal(await page.$eval(SLOT + ' .wb-inherit-note', e => e.textContent), '继承自桌面', '清空后重新标注来源端');
    console.log('TABLET-CLEAR-OK ' + JSON.stringify(tabletClear));
    // ④ undo / redo 走真实历史：撤销回到 60，重做回到 140。
    await page.keyboard.down('Control');
    await page.keyboard.press('z');
    await page.keyboard.up('Control');
    await settled();
    assert.equal(await computedHeight(), 60, '撤销清空后回到 60');
    await page.keyboard.down('Control');
    await page.keyboard.down('Shift');
    await page.keyboard.press('z');
    await page.keyboard.up('Shift');
    await page.keyboard.up('Control');
    await settled();
    assert.equal(await computedHeight(), 140, '重做清空后回到 140');
    console.log('UNDO-REDO-OK');
    // ⑤ 保存重开：文档与三端渲染都保持一致。
    const savedJSON = await page.evaluate(() => JSON.stringify(window.__wb.doc));
    const saveResponse = page.waitForResponse(r => r.url().endsWith('/api/page/draft/save'));
    await page.click('#wb-save-draft');
    assert.equal((await saveResponse).status(), 200, '保存草稿');
    await page.waitForFunction(() => window.__wb.saveState === 'saved' && !window.__wb.busy);
    await page.reload();
    await settled();
    assert.equal(await page.evaluate(() => JSON.stringify(window.__wb.doc)), savedJSON, '保存重开 JSON 逐字一致');
    await switchDevice('tablet');
    assert.equal(await computedHeight(), 140, '重开后平板仍继承 140');
    console.log('SAVE-REOPEN-OK');
    // ⑥ 发布：静态产物在 768 端同样继承 140，且 GET 不触发编译。
    assert.equal(await page.evaluate(async () => { const r = await fetch('/fixture/publish', {method: 'POST'}); await r.text(); return r.status; }), 204, '发布写产物');
    for (const pair of [[1440, 140, 'desktop'], [768, 140, 'tablet'], [375, 140, 'mobile']]) {
      const width = pair[0], want = pair[1], device = pair[2];
      await page.setViewport({width: width, height: 1000, isMobile: width === 375, hasTouch: width === 375});
      const resp = await page.goto(base + '/published');
      assert.equal(resp.status(), 200, device + ' 静态页状态');
      assert.equal(resp.headers()['x-compile-delta'], '0', device + ' 静态 GET 不触发编译');
      const got = await page.$eval('.sky-c-sd', e => Math.round(e.getBoundingClientRect().height));
      assert.equal(got, want, device + ' 发布产物高度');
      const html = await page.content();
      assert.ok(!html.includes('height: 90px') && !html.includes('height: 64px'), device + ' 发布产物无默认值回填');
      console.log('PUBLISHED-OK ' + device + ' ' + got);
      await page.screenshot({path: out + '/published-' + width + '.png'});
      records.push({label: 'published-' + device, height: got});
    }
    assert.deepEqual(errors, [], '控制台错误');
    assert.deepEqual(network, [], '网络错误');
    console.log('RESPONSIVE-INHERIT-OK');
  } catch (e) {
    try {
      await page.screenshot({path: out + '/failure.png', fullPage: true});
      console.log('FAIL-DOM ' + JSON.stringify(await page.evaluate(() => ({device: window.__wb && window.__wb.device, inspector: document.querySelector('#wb-inspector') && document.querySelector('#wb-inspector').innerText, notice: window.__wb && window.__wb.notice}))));
    } catch (ignored) { /* 页面已关时不再盖住原始错误 */ }
    console.log('FAIL-RECORDS ' + JSON.stringify(records));
    throw e;
  } finally {
    fs.writeFileSync(out + '/records.json', JSON.stringify({records: records, errors: errors, network: network}, null, 2));
    await browser.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
