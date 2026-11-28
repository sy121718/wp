'use strict';
// 小组件浏览器验收的共享部分：启动 Chromium、收集控制台/网络错误、真实设备切换、
// 真实字段编辑（逐笔历史 + undo/redo）、保存重开、发布静态回读。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const DEVICE_WIDTH = {desktop: 1096, tablet: 768, mobile: 375};
const FRAME = '#wb-canvas';

async function openSession(base) {
  const browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
  const page = await browser.newPage();
  page.setDefaultTimeout(25000);
  const errors = [];
  const network = [];
  const records = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('requestfailed', (r) => network.push(r.url() + ': ' + ((r.failure() && r.failure().errorText) || '')));
  page.on('response', (r) => { if (r.status() >= 400) network.push(r.status() + ' ' + r.url()); });
  await page.setViewport({width: 1440, height: 1000});
  return {browser, page, base, errors, network, records};
}

function editor(page, cfg) {
  const records = cfg.records;
  const nodeId = cfg.nodeId;
  const rootSelector = cfg.rootSelector;
  let activeDevice = 'desktop';

  const settled = async () => {
    await page.waitForFunction((sel) => {
      const frame = document.querySelector('#wb-canvas');
      const doc = frame && frame.contentDocument;
      return !!doc && !!doc.querySelector(sel) && !frame.dataset.geometryValidating && !window.__wb._geometryPendingPatch;
    }, {}, rootSelector);
    try {
      await page.waitForNetworkIdle({idleTime: 180, timeout: 3000}).catch(()=>{});
    } catch (e) {
      // 空闲判定超时不是失败：后续断言读的是真实 DOM 与文档。
    }
  };

  const checkDevice = async (label) => {
    const width = DEVICE_WIDTH[activeDevice];
    await page.waitForFunction((device, w) => window.__wb && window.__wb.device === device && document.querySelector('#wb-canvas').contentWindow.innerWidth === w, {}, activeDevice, width);
    const actual = await page.evaluate(() => ({device: window.__wb.device, width: document.querySelector('#wb-canvas').contentWindow.innerWidth, shell: innerWidth}));
    assert.deepEqual(actual, {device: activeDevice, width, shell: 1440}, label + ' 真实设备与外壳');
    records.push({label, actual});
  };

  const switchDevice = async (device, label) => {
    activeDevice = device;
    await page.click('#wb-device-' + device);
    await settled();
    await checkDevice(label);
  };

  const state = () => page.evaluate((id) => {
    const node = window.__wb.findNode(id);
    return {node: structuredClone(node), undo: window.__wb.undoStack.length};
  }, nodeId);

  const selectNode = async () => {
    await page.evaluate((id) => { window.__wb.select(id); }, nodeId);
    await settled();
  };

  const tabWithField = async (label) => {
    const tabs = await page.$$eval('.wb-tabs [data-tab]', (els) => els.map((e) => e.getAttribute('data-tab')));
    assert.ok(tabs.length > 0, '检查器没有标签页');
    for (const tab of tabs) {
      await page.evaluate((t) => { window.__wb.tab = t; window.__wb.syncInspector(); }, tab);
      await settled();
      const hit = await page.evaluate((text) => [...document.querySelectorAll('#wb-inspector .wb-field')].some((r) => [...r.querySelectorAll('label')].some((l) => l.textContent.trim() === text)), label);
      if (hit) return tab;
    }
    const labels = await page.$$eval('#wb-inspector .wb-field label', (a) => a.map((e) => e.textContent.trim()));
    assert.fail('真实字段 ' + label + ' 不存在，现有标签 ' + JSON.stringify(labels));
  };

  const fieldHandle = async (label) => {
    const handle = await page.evaluateHandle((text) => {
      const rows = [...document.querySelectorAll('#wb-inspector .wb-field')];
      const row = rows.find((r) => [...r.querySelectorAll('label')].some((l) => l.textContent.trim() === text));
      if (!row) return null;
      return row.querySelector('.wb-size-value') || row.querySelector('input:not([type=hidden]):not([type=range]):not([type=checkbox]), textarea');
    }, label);
    const el = handle.asElement();
    assert.ok(el, '真实字段 ' + label);
    return el;
  };

  const editField = async (label, value) => {
    await selectNode();
    const tab = await tabWithField(label);
    const before = await state();
    const el = await fieldHandle(label);
    await el.click();
    await page.keyboard.down('Control');
    await page.keyboard.press('A');
    await page.keyboard.up('Control');
    await page.keyboard.sendCharacter(String(value));
    await page.keyboard.press('Tab');
    await settled();
    const after = await state();
    assert.notDeepEqual(after.node, before.node, label + ' 修改未落到文档 ' + JSON.stringify({want: value, before: before.node.props, after: after.node.props}).slice(0, 600));
    assert.equal(after.undo, before.undo + 1, label + ' 一次动作必须恰好一条历史');
    await page.click('#wb-undo');
    await settled();
    assert.deepEqual((await state()).node, before.node, label + ' undo 未还原');
    await page.click('#wb-redo');
    await settled();
    assert.deepEqual((await state()).node, after.node, label + ' redo 未重放');
    records.push({field: label, tab, device: activeDevice, before, after});
    console.log('HISTORY-OK ' + activeDevice + ' ' + label + ' delta=1');
    return after.node.props;
  };

  const saveReopen = async (label) => {
    const saved = await page.evaluate(() => JSON.stringify(window.__wb.doc));
    const response = page.waitForResponse((r) => r.url().endsWith('/api/page/draft/save'));
    await page.click('#wb-save-draft');
    assert.equal((await response).status(), 200, '保存草稿未返回 200');
    await page.reload();
    await settled();
    assert.equal(await page.evaluate(() => JSON.stringify(window.__wb.doc)), saved, label + ' 保存重开后文档不一致');
    console.log('SAVE-REOPEN-OK ' + label);
  };

  const frameEval = async (fn, arg) => {
    const handle = await page.$(FRAME);
    const frame = await handle.contentFrame();
    return frame.evaluate(fn, arg);
  };

  const publishDoc = async () => {
    assert.equal(await page.evaluate(async () => {
      const r = await fetch('/fixture/publish', {method: 'POST'});
      await r.text();
      return r.status;
    }), 204, '发布失败');
    console.log('PUBLISH-OK');
  };

  const openPublished = async (width) => {
    const origin = new URL(page.url()).origin;
    await page.setViewport({width, height: 1000, isMobile: width === 375, hasTouch: width === 375});
    const resp = await page.goto(origin + '/published');
    assert.equal(resp.status(), 200);
    assert.equal(resp.headers()['x-compile-delta'], '0', width + ' 静态回读触发了重新编译');
    return resp;
  };

  return {settled, switchDevice, state, selectNode, editField, saveReopen, frameEval, publishDoc, openPublished, device: () => activeDevice};
}

function dump(session, outDir) {
  fs.mkdirSync(outDir, {recursive: true});
  fs.writeFileSync(outDir + '/records.json', JSON.stringify({records: session.records, errors: session.errors, network: session.network}, null, 2));
}

module.exports = {assert, fs, DEVICE_WIDTH, FRAME, openSession, editor, dump};
