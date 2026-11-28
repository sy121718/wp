// 形状分隔线与间隔验收：真实工作台 + 真实设备宽度 + 真实键鼠 + 真实发布回读。
//
// 覆盖：
//  1. 三端高度（桌面/平板/手机）与 mobile 留空时继承平板；
//  2. 清空高度后的 spacer 画布命中区（28px）与发布产物仍然 0 高；
//  3. 空高度 shapedivider 按 viewBox 比例回退（不是 0×0），仍可命中；
//  4. 层数为 1 时只输出一个 path、没有 fill-opacity；
//  5. 水平翻转作用在 svg、层漂移作用在 path，两者共存；
//  6. drift 位移后 path 仍覆盖 svg 右边缘（接缝）；
//  7. prefers-reduced-motion 下 drift 停；
//  8. 每笔字段编辑 undoStack 恰好 +1、undo/redo 生效；
//  9. 保存重开文档一致；发布三端 X-Compile-Delta 0、无编辑器桥、无横溢。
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
  const out = process.env.GOWP_SHAPE_SPACER_SCREENSHOTS || '/home/sky/project/go/wp/tmp/polish-shape-spacer-20261128/shots';
  fs.mkdirSync(out, {recursive: true});
  page.setDefaultTimeout(25000);

  const errors = [];
  const network = [];
  const records = [];
  const failures = [];
  const check = (cond, msg) => {
    if (cond) return;
    failures.push(msg);
    console.log('FAIL ' + msg);
  };
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('requestfailed', (r) => network.push(r.url() + ': ' + ((r.failure() && r.failure().errorText) || '')));
  page.on('response', (r) => { if (r.status() >= 400) network.push(r.status() + ' ' + r.url()); });

  const DEVICE_WIDTH = {desktop: 1096, tablet: 768, mobile: 375};
  const FRAME = '#wb-canvas';
  let activeDevice = 'desktop';
  let currentNode = 'space';

  await page.setViewport({width: 1440, height: 1000});

  const settled = async () => {
    await page.waitForFunction(() => {
      const frame = document.querySelector('#wb-canvas');
      const doc = frame && frame.contentDocument;
      return !!doc
        && !!doc.querySelector('.sky-c-space')
        && !!doc.querySelector('.sky-c-divider')
        && !frame.dataset.geometryValidating
        && !window.__wb._geometryPendingPatch;
    });
    try {
      await page.waitForNetworkIdle({idleTime: 180, timeout: 2500}).catch(()=>{});
    } catch (e) {
      // 预览轮询不保证有 180ms 静默，超时由后续 DOM 断言兜底。
    }
  };

  async function checkDevice(label) {
    const width = DEVICE_WIDTH[activeDevice];
    await page.waitForFunction(
      (device, w) => window.__wb && window.__wb.device === device && document.querySelector('#wb-canvas').contentWindow.innerWidth === w,
      {timeout: 8000}, activeDevice, width,
    );
    const actual = await page.evaluate(() => ({
      device: window.__wb.device,
      width: document.querySelector('#wb-canvas').contentWindow.innerWidth,
      shell: innerWidth,
    }));
    assert.deepEqual(actual, {device: activeDevice, width: width, shell: 1440}, label + ' 真实设备与外壳');
  }

  async function switchDevice(device, label) {
    activeDevice = device;
    await page.click('#wb-device-' + device);
    await settled();
    await checkDevice(label);
  }

  const frameOf = async () => {
    const el = await page.$(FRAME);
    assert.ok(el, '画布 iframe 不存在');
    return el.contentFrame();
  };

  const state = () => page.evaluate((id) => {
    const node = window.__wb.findNode(id);
    return {node: node ? structuredClone(node) : null, undo: window.__wb.undoStack.length};
  }, currentNode);

  async function openTab(tab) {
    await page.evaluate((args) => {
      window.__wb.select(args.id);
      window.__wb.tab = args.tab;
      window.__wb.syncInspector();
    }, {id: currentNode, tab: tab});
    await settled();
    await checkDevice('tab-' + tab + '-' + activeDevice);
    await page.waitForSelector('#wb-inspector .wb-field');
  }

  async function fieldHandle(label) {
    await page.waitForFunction((text) => {
      return [...document.querySelectorAll('#wb-inspector .wb-field label')].some((l) => l.textContent.trim() === text);
    }, {timeout: 4000}, label).catch(() => {});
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
    await page.keyboard.down('Control');
    await page.keyboard.press('A');
    await page.keyboard.up('Control');
    await page.keyboard.sendCharacter(String(value));
    await page.keyboard.press('Tab');
    await settled();
    const after = await state();
    check(JSON.stringify(after.node) !== JSON.stringify(before.node), label + ' 修改未落到文档 want=' + value);
    check(after.undo === before.undo + 1, label + ' 一次字段编辑历史增量 ' + (after.undo - before.undo) + ' != 1');
    await page.click('#wb-undo');
    await settled();
    check(JSON.stringify((await state()).node) === JSON.stringify(before.node), label + ' undo 未还原');
    await page.click('#wb-redo');
    await settled();
    check(JSON.stringify((await state()).node) === JSON.stringify(after.node), label + ' redo 未重放');
    records.push({label: 'edit-' + label, device: activeDevice, before: before.node, after: after.node});
    console.log('HISTORY-OK ' + activeDevice + ' ' + label + ' delta=' + (after.undo - before.undo));
    return after.node;
  }

  async function clickSegment(label, text, tab) {
    await openTab(tab);
    const before = await state();
    const handle = await page.evaluateHandle((args) => {
      const rows = [...document.querySelectorAll('#wb-inspector .wb-field')];
      const row = rows.find((r) => [...r.querySelectorAll('label')].some((l) => l.textContent.trim() === args.label));
      if (!row) return null;
      return [...row.querySelectorAll('.wb-seg-btn')].find((b) => b.textContent.trim() === args.text) || null;
    }, {label: label, text: text});
    const el = handle.asElement();
    if (!el) {
      const diag = await page.evaluate(() => ({
        selected: window.__wb.selectedId,
        type: (window.__wb.findNode(window.__wb.selectedId) || {}).type,
        tab: window.__wb.tab,
        sections: [...document.querySelectorAll('#wb-inspector [data-wb-section]')].map((g) => g.dataset.wbSection),
        labels: [...document.querySelectorAll('#wb-inspector .wb-field label')].map((l) => l.textContent.trim()),
      }));
      console.log('SEGMENT-DIAG ' + JSON.stringify(diag));
    }
    assert.ok(el, '分段控件 ' + label + '/' + text);
    await el.click();
    await settled();
    const after = await state();
    check(JSON.stringify(after.node) !== JSON.stringify(before.node), '分段 ' + label + '=' + text + ' 未落到文档');
    check(after.undo === before.undo + 1, '分段 ' + label + '=' + text + ' 历史增量 ' + (after.undo - before.undo));
    await page.click('#wb-undo');
    await settled();
    check(JSON.stringify((await state()).node) === JSON.stringify(before.node), '分段 ' + label + ' undo 未还原');
    await page.click('#wb-redo');
    await settled();
    check(JSON.stringify((await state()).node) === JSON.stringify(after.node), '分段 ' + label + ' redo 未重放');
    records.push({label: 'segment-' + label, value: text, device: activeDevice, before: before.node, after: after.node});
    console.log('HISTORY-OK ' + activeDevice + ' ' + label + '=' + text + ' delta=' + (after.undo - before.undo));
  }

  async function clickCheckbox(label, tab) {
    await openTab(tab);
    const before = await state();
    const handle = await page.evaluateHandle((text) => {
      const rows = [...document.querySelectorAll('#wb-inspector .wb-field')];
      const row = rows.find((r) => r.querySelector('input[type=checkbox]') && r.textContent.indexOf(text) >= 0);
      return row ? row.querySelector('input[type=checkbox]') : null;
    }, label);
    const el = handle.asElement();
    assert.ok(el, '复选框 ' + label + ' 不存在');
    await el.click();
    await settled();
    const after = await state();
    check(JSON.stringify(after.node) !== JSON.stringify(before.node), '复选框 ' + label + ' 未落到文档');
    check(after.undo === before.undo + 1, '复选框 ' + label + ' 历史增量 ' + (after.undo - before.undo));
    await page.click('#wb-undo');
    await settled();
    check(JSON.stringify((await state()).node) === JSON.stringify(before.node), '复选框 ' + label + ' undo 未还原');
    await page.click('#wb-redo');
    await settled();
    check(JSON.stringify((await state()).node) === JSON.stringify(after.node), '复选框 ' + label + ' redo 未重放');
    records.push({label: 'checkbox-' + label, device: activeDevice, before: before.node, after: after.node});
    console.log('HISTORY-OK ' + activeDevice + ' ' + label + ' delta=' + (after.undo - before.undo));
  }

  async function measureEditor(label) {
    const frame = await frameOf();
    const m = await frame.evaluate(() => {
      const box = (el) => {
        if (!el) return null;
        const r = el.getBoundingClientRect();
        const cs = getComputedStyle(el);
        return {
          w: r.width,
          h: r.height,
          top: r.top,
          left: r.left,
          minH: cs.minHeight,
          sky: el.getAttribute('data-sky-id'),
          par: el.parentElement ? el.parentElement.getBoundingClientRect().width : 0,
        };
      };
      const space = document.querySelector('.sky-c-space');
      const spaceEmpty = document.querySelector('.sky-c-space-empty');
      const divider = document.querySelector('.sky-c-divider');
      const dividerEmpty = document.querySelector('.sky-c-divider-empty');
      const dividerInherit = document.querySelector('.sky-c-divider-inherit');
      return {
        space: box(space),
        spaceEmpty: box(spaceEmpty),
        divider: box(divider),
        dividerEmpty: box(dividerEmpty),
        dividerInherit: box(dividerInherit),
        dsvg: divider ? box(divider.querySelector('svg')) : null,
        esvg: dividerEmpty ? box(dividerEmpty.querySelector('svg')) : null,
        page: document.documentElement.scrollWidth,
        width: innerWidth,
      };
    });
    records.push({label: label, ...m});
    return m;
  }

  async function clickNode(id) {
    const frame = await frameOf();
    const rect = await frame.evaluate((nodeId) => {
      const el = document.querySelector('.sky-c-' + nodeId);
      if (!el) return null;
      const r = el.getBoundingClientRect();
      const x = r.left + r.width / 2;
      const y = r.top + Math.max(1, r.height / 2);
      const hit = document.elementFromPoint(x, y);
      return {x: x, y: y, h: r.height, w: r.width, inner: innerWidth, hit: hit ? (hit.className && hit.className.baseVal !== undefined ? hit.className.baseVal : hit.className) : ''};
    }, id);
    assert.ok(rect, '画布节点 ' + id + ' 不存在');
    const fbox = await (await page.$(FRAME)).boundingBox();
    assert.ok(fbox, '画布 iframe 没有盒');
    const scale = fbox.width / rect.inner;
    await page.mouse.click(fbox.x + rect.x * scale, fbox.y + rect.y * scale);
    await new Promise((r) => setTimeout(r, 160));
    const selected = await page.evaluate(() => window.__wb.selectedId);
    records.push({label: 'click-' + id, rect: rect, selected: selected});
    return selected;
  }

  async function measureDividerDom(label) {
    const frame = await frameOf();
    const d = await frame.evaluate(() => {
      const el = document.querySelector('.sky-c-divider');
      if (!el) return null;
      const svg = el.querySelector('svg');
      const paths = svg ? [...svg.querySelectorAll('path')] : [];
      return {
        paths: paths.length,
        opacity: paths.filter((p) => p.hasAttribute('fill-opacity')).length,
        fills: paths.map((p) => p.getAttribute('fill')),
        transform: svg ? getComputedStyle(svg).transform : '',
        anims: paths.flatMap((p) => p.getAnimations().map((a) => a.animationName)),
        par: svg ? svg.getAttribute('preserveAspectRatio') : '',
        vb: svg ? svg.getAttribute('viewBox') : '',
      };
    });
    records.push({label: label, ...d});
    return d;
  }

  async function measurePublished(label) {
    const v = await page.evaluate(() => {
      const box = (el) => {
        if (!el) return null;
        const r = el.getBoundingClientRect();
        const cs = getComputedStyle(el);
        return {w: r.width, h: r.height, top: r.top, left: r.left, minH: cs.minHeight, par: el.parentElement ? el.parentElement.getBoundingClientRect().width : 0};
      };
      const q = (sel) => document.querySelector(sel);
      const space = q('.sky-c-space');
      const spaceEmpty = q('.sky-c-space-empty');
      const divider = q('.sky-c-divider');
      const dividerEmpty = q('.sky-c-divider-empty');
      const dividerInherit = q('.sky-c-divider-inherit');
      const dsvg = divider ? divider.querySelector('svg') : null;
      const esvg = dividerEmpty ? dividerEmpty.querySelector('svg') : null;
      const isvg = dividerInherit ? dividerInherit.querySelector('svg') : null;
      const paths = (el) => el ? [...el.querySelectorAll('path')].map((p) => ({op: p.getAttribute('fill-opacity'), fill: p.getAttribute('fill'), cls: p.getAttribute('class')})) : [];
      return {
        space: box(space),
        spaceEmpty: box(spaceEmpty),
        divider: box(divider),
        dividerEmpty: box(dividerEmpty),
        dividerInherit: box(dividerInherit),
        dsvg: box(dsvg),
        esvg: box(esvg),
        isvg: box(isvg),
        dpaths: paths(divider),
        epaths: paths(dividerEmpty),
        dpar: dsvg ? dsvg.getAttribute('preserveAspectRatio') : '',
        dvb: dsvg ? dsvg.getAttribute('viewBox') : '',
        sky: document.querySelectorAll('[data-sky-id]').length,
        bridge: (typeof window.__WB_CANVAS__ === 'undefined' ? 0 : 1) + document.querySelectorAll('#wb-inspector, .wb-bridge-insert').length,
        page: document.documentElement.scrollWidth,
        width: innerWidth,
      };
    });
    records.push({label: label, ...v});
    return v;
  }

  async function measureSeam(label) {
    const s = await page.evaluate(() => {
      const el = document.querySelector('.sky-c-divider');
      const svg = el ? el.querySelector('svg') : null;
      if (!svg) return [];
      const sr = svg.getBoundingClientRect();
      return [...svg.querySelectorAll('path.sd-l2, path.sd-l3')].map((p) => {
        const anim = p.getAnimations().find((a) => a.animationName === 'sky-sd-drift');
        const out = {cls: p.getAttribute('class'), found: !!anim, samples: []};
        if (!anim) return out;
        anim.pause();
        const dur = anim.effect.getTiming().duration;
        for (const t of [0, dur]) {
          anim.currentTime = t;
          const r = p.getBoundingClientRect();
          const m = getComputedStyle(p).transform;
          const nums = m.match(/matrix\(([^)]+)\)/);
          const e = nums ? parseFloat(nums[1].split(',')[4]) : 0;
          out.samples.push({t: t, e: e, left: r.left - sr.left, right: r.right - sr.left, w: sr.width, m: m});
        }
        anim.play();
        return out;
      });
    });
    records.push({label: label || 'seam', layers: s});
    return s;
  }

  async function measureReducedMotion() {
    const r = await page.evaluate(() => {
      return [...document.querySelectorAll('.sky-c-divider svg path.sd-l2, .sky-c-divider svg path.sd-l3')].map((p) => {
        const cs = getComputedStyle(p);
        const anims = p.getAnimations();
        return {
          dur: cs.animationDuration,
          iter: cs.animationIterationCount,
          transform: cs.transform,
          names: anims.map((a) => a.animationName),
          states: anims.map((a) => a.playState),
        };
      });
    });
    records.push({label: 'reduced-motion', layers: r});
    return r;
  }

  const durMs = (v) => v.slice(-2) === 'ms' ? parseFloat(v) : parseFloat(v) * 1000;

  try {
    await page.goto(base + '/editor');
    const reset = await page.evaluate(async () => {
      const r = await fetch('/fixture/reset', {method: 'POST'});
      await r.text();
      return r.status;
    });
    assert.equal(reset, 204, '夹具重置');
    await page.reload();
    await settled();

    const baseline = {};
    for (const device of ['desktop', 'tablet', 'mobile']) {
      await page.setViewport({width: 1440, height: 1000});
      await switchDevice(device, 'baseline-' + device);
      baseline[device] = await measureEditor('baseline-' + device);
    }
    for (const device of ['desktop', 'tablet', 'mobile']) {
      const m = baseline[device];
      const want = {desktop: 80, tablet: 48, mobile: 48}[device];
      check(Math.abs(m.space.h - want) <= 0.6, '基线 ' + device + ' space 高度 ' + m.space.h + ' != ' + want);
      check(Math.abs(m.spaceEmpty.h - 28) <= 0.6, '基线 ' + device + ' 空高度 spacer 命中区 ' + m.spaceEmpty.h + ' != 28');
      check(m.spaceEmpty.minH === '28px', '基线 ' + device + ' spacer min-height ' + m.spaceEmpty.minH);
      check(m.spaceEmpty.sky === 'space-empty', '基线 ' + device + ' spacer 缺 data-sky-id');
      check(Math.abs(m.divider.h - m.divider.w / 12) <= 0.8, '基线 ' + device + ' 空高度 shapedivider 未按 viewBox 比例回退：' + m.divider.h + ' vs ' + (m.divider.w / 12).toFixed(1));
      check(Math.abs(m.dividerEmpty.h - m.dividerEmpty.w / 12) <= 0.8, '基线 ' + device + ' 空高度 shapedivider(layers=1) 未按比例回退：' + m.dividerEmpty.h);
      check(m.dividerEmpty.minH === '0px', '基线 ' + device + ' shapedivider 不应有画布 min-height');
      check(m.dividerInherit && Math.abs(m.dividerInherit.h - (device === 'desktop' ? m.dividerInherit.w / 12 : 96)) <= 0.8, '基线 ' + device + ' divider-inherit 高度 ' + (m.dividerInherit || {}).h + ' 期望 ' + (device === 'desktop' ? (m.dividerInherit || {}).w / 12 : 96));
      check(m.page <= m.width + 1, '基线 ' + device + ' 画布横溢 ' + m.page + ' > ' + m.width);
      check(Math.abs(m.space.w - m.space.par) <= 1, '基线 ' + device + ' spacer 未满宽');
      check(Math.abs(m.divider.w - m.divider.par) <= 1, '基线 ' + device + ' shapedivider 未满宽');
      console.log('BASELINE ' + device + ' space=' + m.space.h.toFixed(1) + ' space-empty=' + m.spaceEmpty.h.toFixed(1) + ' divider=' + m.divider.h.toFixed(1) + ' divider-empty=' + m.dividerEmpty.h.toFixed(1) + ' divider-inherit=' + (m.dividerInherit || {}).h.toFixed(1) + ' minH=' + m.spaceEmpty.minH);
    }

    await switchDevice('desktop', 'baseline-click');
    const clickSpace = await clickNode('space-empty');
    const clickDivider = await clickNode('divider-empty');
    check(clickSpace === 'space-empty', '空高度 spacer 画布点不回来，选中=' + clickSpace);
    check(clickDivider === 'divider-empty', '空高度 shapedivider 画布点不回来，选中=' + clickDivider);
    console.log('CLICK ' + clickSpace + ' / ' + clickDivider);

    currentNode = 'space';
    await page.evaluate(() => window.__wb.select('space'));
    await settled();

    await switchDevice('desktop', 'edit-space-desktop');
    await editField('高度', 88, 'layout');
    await switchDevice('tablet', 'edit-space-tablet');
    await editField('高度', 52, 'layout');
    await switchDevice('mobile', 'space-inherit-mobile');
    const inhSpace = await measureEditor('space-inherit-mobile');
    check(Math.abs(inhSpace.space.h - 52) <= 0.6, '375 端 space 未继承平板 52px，实际 ' + inhSpace.space.h);
    await editField('高度', 40, 'layout');
    console.log('INHERIT space@375=' + inhSpace.space.h.toFixed(1));

    currentNode = 'divider';
    await page.evaluate(() => window.__wb.select('divider'));
    await settled();
    await switchDevice('desktop', 'edit-divider-desktop');
    await editField('高度', 140, 'layout');
    await switchDevice('tablet', 'divider-after-desktop');
    const afterDesktop = await measureEditor('divider-after-desktop');
    const docAfterDesktop = await state();
    records.push({label: 'shared-writer-prune-desktop', height: docAfterDesktop.node.props.advanced.height, renderedTablet: afterDesktop.divider.h});
    console.log('SHARED-WRITER doc=' + JSON.stringify(docAfterDesktop.node.props.advanced.height) + ' renderedTablet=' + afterDesktop.divider.h.toFixed(1));
    await editField('高度', 100, 'layout');
    await switchDevice('mobile', 'divider-after-tablet');
    const afterTablet = await measureEditor('divider-after-tablet');
    const docAfterTablet = await state();
    records.push({label: 'shared-writer-prune-tablet', height: docAfterTablet.node.props.advanced.height, renderedMobile: afterTablet.divider.h});
    console.log('SHARED-WRITER doc=' + JSON.stringify(docAfterTablet.node.props.advanced.height) + ' renderedMobile=' + afterTablet.divider.h.toFixed(1));
    await editField('高度', 72, 'layout');

    await switchDevice('desktop', 'layers-desktop');
    await clickSegment('动画', '无', 'style');
    await editField('层数（波浪/弧线）', 1, 'content');
    const l1 = await measureDividerDom('layers-1');
    check(l1.paths === 1, 'layers=1 输出 ' + l1.paths + ' 个 path');
    check(l1.opacity === 0, 'layers=1 仍输出 fill-opacity');
    check(l1.fills[0] === '#2563eb', 'layers=1 应只用前景色，实际 ' + JSON.stringify(l1.fills));
    console.log('LAYERS-1 paths=' + l1.paths + ' fill-opacity=' + l1.opacity);
    await editField('层数（波浪/弧线）', 3, 'content');
    await clickSegment('动画', '层漂移', 'style');

    await clickCheckbox('水平翻转', 'motion');
    const flip = await measureDividerDom('flip-on');
    check(flip.transform === 'matrix(-1, 0, 0, 1, 0, 0)', '翻转未作用在 svg 上，transform=' + flip.transform);
    check(flip.anims.indexOf('sky-sd-drift') >= 0, '翻转后层漂移动画丢失：' + JSON.stringify(flip.anims));
    console.log('FLIP transform=' + flip.transform + ' anims=' + JSON.stringify(flip.anims));
    await clickCheckbox('水平翻转', 'motion');

    const edited = await measureEditor('edited-desktop');
    check(Math.abs(edited.divider.h - 140) <= 0.6, '编辑后桌面 divider 高度 ' + edited.divider.h + ' != 140');
    check(edited.dsvg && Math.abs(edited.dsvg.h - edited.divider.h) <= 0.6, 'svg 高度未填满容器');
    check(edited.dsvg && Math.abs(edited.dsvg.w - edited.divider.w) <= 0.6, 'svg 宽度未填满容器');

    const savedDoc = await page.evaluate(() => JSON.stringify(window.__wb.doc));
    const waitSave = page.waitForResponse((r) => r.url().indexOf('/api/page/draft/save') >= 0 && r.request().method() === 'POST');
    await page.click('#wb-save-draft');
    const saveResp = await waitSave;
    check(saveResp.status() === 200, '保存草稿状态 ' + saveResp.status());
    await page.reload();
    await settled();
    const reopened = await page.evaluate(() => JSON.stringify(window.__wb.doc));
    check(reopened === savedDoc, '保存重开文档不一致');
    console.log('SAVE status=' + saveResp.status() + ' reopen=' + (reopened === savedDoc ? 'identical' : 'DIFF'));

    for (const [device, wantSpace, wantDivider] of [['desktop', 88, 140], ['tablet', 52, 100], ['mobile', 40, 72]]) {
      await page.setViewport({width: 1440, height: 1000});
      await switchDevice(device, 'reopen-' + device);
      const m = await measureEditor('reopen-' + device);
      check(Math.abs(m.space.h - wantSpace) <= 0.6, '重开 ' + device + ' space 高度 ' + m.space.h + ' != ' + wantSpace);
      check(Math.abs(m.divider.h - wantDivider) <= 0.6, '重开 ' + device + ' divider 高度 ' + m.divider.h + ' != ' + wantDivider);
      check(Math.abs(m.spaceEmpty.h - 28) <= 0.6, '重开 ' + device + ' 空高度 spacer 命中区 ' + m.spaceEmpty.h + ' != 28');
      check(Math.abs(m.dividerInherit.h - (device === 'desktop' ? m.dividerInherit.w / 12 : 96)) <= 0.8, '重开 ' + device + ' divider-inherit 高度 ' + m.dividerInherit.h);
    }

    const pubStatus = await page.evaluate(async () => {
      const r = await fetch('/fixture/publish', {method: 'POST'});
      await r.text();
      return r.status;
    });
    check(pubStatus === 204, '发布状态 ' + pubStatus);

    for (const item of [{label: '1440', width: 1440, space: 88, divider: 140, inherit: 120}, {label: '768', width: 768, space: 52, divider: 100, inherit: 96}, {label: '375', width: 375, space: 40, divider: 72, inherit: 96}]) {
      await page.setViewport({width: item.width, height: 1000});
      const resp = await page.goto(base + '/published');
      check(resp.status() === 200, '发布页 ' + item.label + ' 状态 ' + resp.status());
      check(resp.headers()['x-compile-delta'] === '0', '发布页 ' + item.label + ' 触发编译，X-Compile-Delta=' + resp.headers()['x-compile-delta']);
      const v = await measurePublished('published-' + item.label);
      check(Math.abs(v.space.h - item.space) <= 0.6, '发布 ' + item.label + ' space 高度 ' + v.space.h + ' != ' + item.space);
      check(Math.abs(v.divider.h - item.divider) <= 0.6, '发布 ' + item.label + ' divider 高度 ' + v.divider.h + ' != ' + item.divider);
      check(v.spaceEmpty.h === 0, '发布 ' + item.label + ' 空高度 spacer 仍占 ' + v.spaceEmpty.h);
      check(v.spaceEmpty.minH === '0px', '发布 ' + item.label + ' 空节点仍带画布 min-height');
      check(Math.abs(v.dividerEmpty.h - v.dividerEmpty.w / 12) <= 0.8, '发布 ' + item.label + ' 空高度 shapedivider 未按比例回退 ' + v.dividerEmpty.h);
      check(v.dividerEmpty.minH === '0px', '发布 ' + item.label + ' shapedivider 仍带画布 min-height');
      check(v.dividerInherit && Math.abs(v.dividerInherit.h - item.inherit) <= 0.8, '发布 ' + item.label + ' divider-inherit 高度 ' + (v.dividerInherit || {}).h + ' != ' + item.inherit);
      check(Math.abs(v.space.w - v.space.par) <= 1, '发布 ' + item.label + ' spacer 未满宽');
      check(Math.abs(v.divider.w - v.divider.par) <= 1, '发布 ' + item.label + ' shapedivider 未满宽');
      check(v.dsvg && Math.abs(v.dsvg.h - v.divider.h) <= 0.6, '发布 ' + item.label + ' svg 高度未填满');
      check(v.dsvg && Math.abs(v.dsvg.w - v.divider.w) <= 0.6, '发布 ' + item.label + ' svg 宽度未填满');
      check(v.dpar === 'none', '发布 ' + item.label + ' preserveAspectRatio=' + v.dpar);
      check(v.dvb === '0 0 1440 120', '发布 ' + item.label + ' viewBox=' + v.dvb);
      check(v.dpaths.length === 3, '发布 ' + item.label + ' divider path 数 ' + v.dpaths.length);
      check(v.dpaths[0] && v.dpaths[0].op === null, '发布 ' + item.label + ' 首层不应有 fill-opacity');
      // ColorBack 分支直接用背景色，不再叠 fill-opacity；只有 ColorBack 为空时才走 0.55/0.3。
      check(v.dpaths[1] && v.dpaths[1].op === null && v.dpaths[2] && v.dpaths[2].op === null, '发布 ' + item.label + ' colorBack 分支不应有 fill-opacity ' + JSON.stringify(v.dpaths.map((p) => p.op)));
      check(v.dpaths[0] && v.dpaths[0].fill === '#2563eb', '发布 ' + item.label + ' 首层颜色 ' + (v.dpaths[0] || {}).fill);
      check(v.dpaths[1] && v.dpaths[1].fill === '#f97316' && v.dpaths[2] && v.dpaths[2].fill === '#f97316', '发布 ' + item.label + ' 背景层颜色 ' + JSON.stringify(v.dpaths.map((p) => p.fill)));
      check(v.epaths.length === 1, '发布 ' + item.label + ' layers=1 path 数 ' + v.epaths.length);
      check(v.epaths[0] && v.epaths[0].op === null, '发布 ' + item.label + ' layers=1 不应有 fill-opacity');
      check(v.epaths[0] && v.epaths[0].fill === '#2563eb', '发布 ' + item.label + ' layers=1 应忽略 colorBack，实际 ' + (v.epaths[0] || {}).fill);
      check(v.sky === 0, '发布页仍带 data-sky-id ' + v.sky + ' 个');
      check(v.bridge === 0, '发布页仍带编辑器桥 ' + v.bridge + ' 个');
      check(v.page <= v.width + 1, '发布 ' + item.label + ' 横溢 ' + v.page + ' > ' + v.width);
      console.log('PUBLISH ' + item.label + ' space=' + v.space.h.toFixed(1) + ' divider=' + v.divider.h.toFixed(1) + ' empty=' + v.spaceEmpty.h + '/' + v.dividerEmpty.h.toFixed(1) + ' inherit=' + v.dividerInherit.h.toFixed(1) + ' delta=' + resp.headers()['x-compile-delta'] + ' sky=' + v.sky + ' bridge=' + v.bridge + ' scroll=' + v.page + '/' + v.width);
    }

    for (const seamWidth of [1440, 768, 375]) {
      await page.setViewport({width: seamWidth, height: 1000});
      await page.goto(base + '/published');
      const seam = await measureSeam('seam-' + seamWidth);
      check(seam.length === 2, 'seam ' + seamWidth + ' drift 层数 ' + seam.length + ' != 2');
      for (const layer of seam) {
        check(layer.found, 'seam ' + seamWidth + ' ' + layer.cls + ' 缺 sky-sd-drift 动画');
        for (const s of layer.samples) {
          check(s.e >= -0.5, 'seam ' + seamWidth + ' ' + layer.cls + ' t=' + s.t + ' 位移 ' + s.e + '，右缘露出接缝');
          check(s.right >= s.w - 1.5, 'seam ' + seamWidth + ' ' + layer.cls + ' t=' + s.t + ' path 右缘 ' + s.right.toFixed(1) + ' < svg 宽 ' + s.w.toFixed(1));
        }
      }
      console.log('SEAM ' + seamWidth + ' ' + JSON.stringify(seam.map((l) => ({cls: l.cls, e: l.samples.map((s) => s.e), right: l.samples.map((s) => Math.round(s.right)), w: Math.round(l.samples[0] ? l.samples[0].w : 0)}))));
    }

    await page.emulateMediaFeatures([{name: 'prefers-reduced-motion', value: 'reduce'}]);
    await page.goto(base + '/published');
    await new Promise((r) => setTimeout(r, 250));
    const rm = await measureReducedMotion();
    check(rm.length === 2, 'reduced-motion 下 drift 层数 ' + rm.length);
    for (const r of rm) {
      check(durMs(r.dur) <= 0.02, 'reduced-motion 动画时长 ' + r.dur);
      check(r.iter === '1', 'reduced-motion 播放次数 ' + r.iter);
      check(r.transform === 'none' || r.transform === 'matrix(1, 0, 0, 1, 0, 0)', 'reduced-motion 仍带位移 ' + r.transform);
      check(r.states.length === 0 || r.states.every((s) => s === 'finished'), 'reduced-motion 动画未结束 ' + JSON.stringify(r.states));
    }
    console.log('REDUCED-MOTION ' + JSON.stringify(rm.map((r) => ({dur: r.dur, iter: r.iter, transform: r.transform, states: r.states}))));
    await page.emulateMediaFeatures([]);

    check(errors.length === 0, '控制台错误：' + JSON.stringify(errors).slice(0, 1200));
    check(network.length === 0, '网络错误：' + JSON.stringify(network).slice(0, 1200));

    if (failures.length === 0) {
      console.log('SHAPE-SPACER-OK');
    } else {
      console.log('VISIBLE-DIFF ' + failures.length);
      process.exitCode = 1;
    }
  } finally {
    fs.writeFileSync(out + '/records.json', JSON.stringify({failures: failures, errors: errors, network: network, records: records}, null, 2));
    await browser.close();
  }
})().catch((e) => {
  console.error('FATAL ' + (e && e.stack ? e.stack : String(e)));
  process.exitCode = 1;
});
