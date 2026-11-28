// 分隔线 / 徽章验收：真实工作台 + 真实设备切换 + 逐笔历史 + 真实发布 + 静态回读。
//
// 分隔线：
//   1) 对齐只能在宽度是明确值时产出，且必须压过后写的作者外边距
//      （历史缺陷：平板端 margin-left:auto 被 40px 吃掉）。
//   2) 未设宽度 + 右对齐 → 兜底半宽，对齐有可见效果。
//   3) 页脚形状（width:auto + 对称外边距 + 居中）必须保留作者外边距。
//   4) 50 字嵌入文案在 375 端折行，页面不产生横向滚动。
// 徽章：
//   5) 50 字中日混排文案在 375 端不撑破容器、不产生横向滚动。
//   6) 非 live 语义：没有 role="status"，可访问名称仍在。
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
  const out = process.env.GOWP_DIVIDER_SCREENSHOTS || '/home/sky/project/go/wp/tmp/polish-dividerbadge-20261128/shots';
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
  let activeDevice = 'desktop';
  await page.setViewport({width: 1440, height: 1000});

  const LONG_INSET = '分隔线嵌入文案折行测试分隔线嵌入文案折行测试分隔线嵌入文案折行测试分隔线嵌入文案折行测试甲乙丙丁戊己';
  const LONG_BADGE = '新品上市限时优惠活动期间购买即可享受额外折扣与赠品数量有限先到先得详情请咨询在线客服谢谢ありがとう。';
  assert.equal([...LONG_INSET].length, 50, '嵌入长文案必须正好 50 字（控件上限）');
  assert.equal([...LONG_BADGE].length, 50, '徽章长文案必须正好 50 字（控件上限）');

  const settled = async () => {
    await page.waitForFunction(() => {
      const frame = document.querySelector('#wb-canvas');
      const doc = frame && frame.contentDocument;
      if (!doc || !window.__wb) return false;
      return !!doc.querySelector('.sky-c-dv1') && !!doc.querySelector('.sky-c-bd1')
        && !frame.dataset.geometryValidating && !window.__wb._geometryPendingPatch;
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

  const nodeOf = (id) => page.evaluate((n) => structuredClone(window.__wb.findNode(n)), id);
  const undoLen = () => page.evaluate(() => window.__wb.undoStack.length);
  const docOf = () => page.evaluate(() => JSON.parse(JSON.stringify(window.__wb.doc)));

  async function openTab(id, tab) {
    await page.evaluate((nodeId, t) => {
      window.__wb.select(nodeId);
      window.__wb.tab = t;
      window.__wb.syncInspector();
    }, id, tab);
    await settled();
    await page.waitForSelector('#wb-inspector .wb-field');
  }

  const pathSel = (path) => '#wb-inspector [data-wb-path="' + path + '"]';

  // 面板重渲染与切标签是异步的：目标字段可能晚一帧出现，缺失时重新切标签再等。
  async function ensurePath(path, tab) {
    if (await page.$(pathSel(path))) return;
    for (let i = 0; i < 3; i++) {
      if (tab) await page.evaluate((t) => { window.__wb.tab = t; window.__wb.syncInspector(); }, tab);
      try {
        await page.waitForSelector(pathSel(path), {timeout: 1200});
        return;
      } catch (e) { /* 再试 */ }
    }
    const present = await page.evaluate(() => Array.from(document.querySelectorAll('#wb-inspector [data-wb-path]')).map((e) => e.getAttribute('data-wb-path')));
    throw new Error('字段 ' + path + ' 未渲染；当前字段: ' + present.join(', '));
  }

  async function fieldRow(path) {
    const handle = await page.evaluateHandle((p) => {
      const carrier = document.querySelector('#wb-inspector [data-wb-path="' + p + '"]');
      return carrier ? carrier.closest('.wb-field') : null;
    }, path);
    const el = handle.asElement();
    assert.ok(el, '字段行 ' + path + '，现有路径 ' + JSON.stringify(await page.$$eval('#wb-inspector [data-wb-path]', (a) => a.map((e) => e.getAttribute('data-wb-path')))));
    return el;
  }

  // 文本 / 数值字段：真实点击 + Ctrl+A + 输入 + Tab 提交。
  async function typeInto(path, value) {
    // data-wb-path 字段直接给路径；其余（例如 rsize 的插槽）给完整选择器。
    if (!path.startsWith('#')) await ensurePath(path);
    const selector = path.startsWith('#') ? path : pathSel(path);
    await page.waitForSelector(selector);
    const el = await page.$(selector);
    assert.ok(el, '输入控件 ' + path);
    await el.click();
    await page.keyboard.down('Control');
    await page.keyboard.press('A');
    await page.keyboard.up('Control');
    await page.keyboard.sendCharacter(String(value));
    await page.keyboard.press('Tab');
    await settled();
  }

  // 外边距控件是客户端渲染的：每次只显示当前设备，四向输入没有 data-wb-path，
  // 默认四向联动。先解除联动，再写单边，否则一次改动会把四边一起覆盖。
  async function editMarginSide(id, sideLabel, value, label) {
    await openTab(id, 'layout');
    await page.waitForSelector('#wb-inspector [data-wb-slot="advanced.margin"] .wb-margin-row');
    const marginField = async () => {
      const handle = await page.evaluateHandle(() => {
        const rows = Array.from(document.querySelectorAll('#wb-inspector .wb-field'));
        return rows.find((f) => f.querySelector('.wb-margin-row')) || null;
      });
      return handle.asElement();
    };
    let field = await marginField();
    assert.ok(field, label + ' 外边距控件');
    const link = await field.$('.wb-margin-link.is-on');
    if (link) {
      await link.click();
      field = await marginField();
    }
    const input = await field.evaluateHandle((f, text) => {
      const box = Array.from(f.querySelectorAll('.wb-margin-side')).find((b) => b.querySelector('span') && b.querySelector('span').textContent.trim() === text);
      return box ? box.querySelector('input') : null;
    }, sideLabel);
    const el = input.asElement();
    assert.ok(el, label + ' 方向输入 ' + sideLabel);
    await el.click();
    await page.keyboard.down('Control');
    await page.keyboard.press('A');
    await page.keyboard.up('Control');
    await page.keyboard.sendCharacter(String(value));
    await page.keyboard.press('Tab');
    await settled();
  }

  // 枚举字段：分段单选优先（服务端已平铺），否则走自绘下拉（真实点 trigger + option）。
  async function chooseOption(path, value, labelText) {
    await ensurePath(path);
    const kind = await page.evaluate((p, v) => {
      const carrier = document.querySelector('#wb-inspector [data-wb-path="' + p + '"]');
      if (!carrier) return 'missing';
      const field = carrier.closest('.wb-field') || carrier.parentElement;
      if (!field) return 'missing';
      if (field.querySelector('[data-wb-seg-value="' + v + '"]')) return 'segment';
      if (field.querySelector('.wbs')) return 'wbs';
      if (carrier.tagName === 'SELECT') return 'native';
      return 'unknown';
    }, path, value);
    assert.notEqual(kind, 'missing', '枚举控件 ' + path);
    if (kind === 'segment') {
      const field = await fieldRow(path);
      const seg = await field.$('[data-wb-seg-value="' + value + '"]');
      assert.ok(seg, '分段按钮 ' + path + '=' + value);
      await seg.click();
    } else if (kind === 'wbs') {
      const field = await fieldRow(path);
      const trigger = await field.$('.wbs-trigger');
      assert.ok(trigger, '下拉 trigger ' + path);
      await trigger.click();
      const option = await field.evaluateHandle((f, text) => [...f.querySelectorAll('.wbs-option')].find((o) => o.textContent.trim() === text) || null, labelText);
      const optionEl = option.asElement();
      assert.ok(optionEl, '下拉选项 ' + labelText);
      await optionEl.click();
    } else if (kind === 'native') {
      await page.select(pathSel(path), value);
    } else {
      throw new Error('未知枚举控件形态: ' + path);
    }
    await settled();
  }

  async function recordHistory(id, label, before, after) {
    assert.notDeepEqual(after.node, before.node, label + ' 修改未落到文档');
    assert.equal(after.undo, before.undo + 1, label + ' 一次动作必须恰好一条历史');
    await page.click('#wb-undo');
    await settled();
    const undone = await nodeOf(id);
    assert.deepEqual(undone, before.node, label + ' undo 未还原');
    assert.equal(await undoLen(), before.undo, label + ' undo 历史回退一条');
    await page.click('#wb-redo');
    await settled();
    assert.deepEqual(await nodeOf(id), after.node, label + ' redo 未重放');
    assert.equal(await undoLen(), after.undo, label + ' redo 历史恢复一条');
    records.push({field: label, device: activeDevice, before: before.node, after: after.node});
    console.log('HISTORY-OK ' + activeDevice + ' ' + label + ' delta=1');
  }

  async function editText(id, tab, path, value, label) {
    await openTab(id, tab);
    const before = {node: await nodeOf(id), undo: await undoLen()};
    await typeInto(path, value);
    const after = {node: await nodeOf(id), undo: await undoLen()};
    await recordHistory(id, label, before, after);
  }

  async function editOption(id, tab, path, value, labelText, label) {
    await openTab(id, tab);
    const before = {node: await nodeOf(id), undo: await undoLen()};
    await chooseOption(path, value, labelText);
    const after = {node: await nodeOf(id), undo: await undoLen()};
    await recordHistory(id, label, before, after);
  }

  // 三端几何：以 body 的盒子为基准（body 无边距，块级根节点直接排在 body 里）。
  async function measure() {
    const frame = await (await page.$('#wb-canvas')).contentFrame();
    return frame.evaluate(() => {
      const page = document.documentElement;
      const box = (el) => {
        if (!el) return null;
        const r = el.getBoundingClientRect();
        const s = getComputedStyle(el);
        return {left: r.left, right: r.right, width: r.width, height: r.height, ml: s.marginLeft, mr: s.marginRight, display: s.display, flexGrow: s.flexGrow, scrollW: el.scrollWidth, clientW: el.clientWidth};
      };
      const rects = (el) => {
        if (!el) return 0;
        const range = document.createRange();
        range.selectNodeContents(el);
        return [...range.getClientRects()].filter((x) => x.width > 1).length;
      };
      const dv1 = document.querySelector('.sky-c-dv1');
      const dv2 = document.querySelector('.sky-c-dv2');
      const dv3 = document.querySelector('.sky-c-dv3');
      const bd1 = document.querySelector('.sky-c-bd1');
      const inset = dv2 && dv2.querySelector('.dt-inset');
      const lines = dv2 ? [...dv2.querySelectorAll('.dt-line')] : [];
      return {
        viewport: innerWidth,
        client: page.clientWidth,
        scroll: page.scrollWidth,
        bodyW: document.body.getBoundingClientRect().width,
        dv1: box(dv1), dv2: box(dv2), dv3: box(dv3), bd1: box(bd1),
        dv1Rules: (() => {
          const hits = [];
          const walk = (rules) => {
            for (const r of rules) {
              if (r.cssRules) walk(r.cssRules);
              if (r.selectorText === '.sky-c-dv1.sky-c-dv1') hits.push(r.style.cssText);
            }
          };
          for (const sheet of document.styleSheets) { try { walk(sheet.cssRules); } catch (e) { /* 跨域样式表 */ } }
          return hits;
        })(),
        insetText: inset ? inset.textContent.trim() : null,
        insetLines: rects(inset),
        lineGrow: lines.map((l) => getComputedStyle(l).flexGrow),
        lineWidths: lines.map((l) => l.getBoundingClientRect().width),
        badgeText: bd1 ? bd1.textContent.trim() : null,
        badgeLines: rects(bd1),
        badgeRole: bd1 ? bd1.getAttribute('role') : 'missing',
        badgeLabel: bd1 ? bd1.getAttribute('aria-label') : null,
        bridge: document.querySelectorAll('[data-wb-field],[data-wb-bridge],#wb-inspector').length,
      };
    });
  }

  const expectRatio = (doc, device, id) => {
    const node = doc.root.find((n) => n.id === id);
    const w = node.props.advanced && node.props.advanced.width;
    return (w && w[device]) || '';
  };

  async function audit(label, doc, opts) {
    const m = await measure();
    records.push({label, ...m});
    assert.ok(m.scroll <= m.client + 1, label + ' 页面出现横向滚动: ' + m.scroll + ' > ' + m.client);
    assert.ok(m.dv1Rules.some((t) => t.includes('margin-left: auto')), label + ' 对齐没有走自动外边距: ' + JSON.stringify(m.dv1Rules));

    // ① 对齐 + 作者外边距：宽度按端取值，右边缘贴容器右，margin-left 是自动边。
    const ratio = parseFloat(expectRatio(doc, activeDevice, 'dv1'));
    assert.ok(ratio > 0, label + ' dv1 宽度未分端');
    assert.ok(Math.abs(m.dv1.width - m.client * ratio / 100) <= 1.5, label + ' dv1 宽度没跟上分端值: ' + m.dv1.width + ' vs ' + (m.client * ratio / 100));
    assert.ok(Math.abs(m.dv1.right - m.client) <= 1, label + ' dv1 没贴右: right=' + m.dv1.right + ' client=' + m.client);
    assert.ok(Math.abs(parseFloat(m.dv1.ml) - (m.client - m.dv1.width)) <= 1.5, label + ' dv1 margin-left 不是自动边: ' + m.dv1.ml);
    const authorLeft = doc.root.find((n) => n.id === 'dv1').props.advanced.margin[activeDevice].left;
    assert.notEqual(m.dv1.ml, authorLeft, label + ' 作者外边距 ' + authorLeft + ' 覆盖了对齐');

    // ② 未设宽度 + 右对齐：兜底半宽，仍然贴右。
    assert.ok(Math.abs(m.dv2.width - m.client * 0.5) <= 1.5, label + ' dv2 未兜底半宽: ' + m.dv2.width);
    assert.ok(Math.abs(m.dv2.right - m.client) <= 1, label + ' dv2 没贴右: ' + m.dv2.right);

    // ③ 页脚形状：auto 宽度 + 对称外边距必须保留。
    const foot = doc.root.find((n) => n.id === 'dv3').props.advanced.margin[activeDevice];
    assert.equal(m.dv3.ml, foot.left, label + ' dv3 左外边距被吃掉');
    assert.equal(m.dv3.mr, foot.right, label + ' dv3 右外边距被吃掉');
    assert.ok(Math.abs(m.dv3.width - (m.client - parseFloat(foot.left) - parseFloat(foot.right))) <= 1.5, label + ' dv3 宽度与外边距不符: ' + m.dv3.width);

    // ④ 长文案：不溢出容器，375 端折行。
    assert.equal(m.insetText, opts.insetText, label + ' 嵌入文案三端不一致');
    assert.ok(m.insetLines > 1, label + ' 长嵌入文案没有折行: ' + m.insetLines);
    assert.ok(m.dv2.scrollW <= m.dv2.clientW + 1, label + ' 分隔线内部溢出: ' + m.dv2.scrollW + ' > ' + m.dv2.clientW);

    // ⑤⑥ 徽章：不撑破容器、可访问语义。
    assert.equal(m.badgeText, opts.badgeText, label + ' 徽章文案三端不一致');
    assert.ok(m.bd1.width <= m.bodyW + 0.5, label + ' 徽章超出容器: ' + m.bd1.width + ' > ' + m.bodyW);
    assert.ok(m.bd1.right <= m.client + 1 && m.bd1.left >= -1, label + ' 徽章越出视口: ' + JSON.stringify([m.bd1.left, m.bd1.right]));
    if (m.client <= 400) assert.ok(m.badgeLines > 1, label + ' 徽章长文案没有折行: ' + m.badgeLines);
    assert.equal(m.badgeRole, null, label + ' 徽章仍是 live region（role 必须去掉）');
    assert.equal(m.badgeLabel, opts.badgeText, label + ' 徽章可访问名称丢失');
    await page.screenshot({path: out + '/' + label + '.png'});
    console.log('AUDIT-OK ' + label + ' client=' + m.client + ' dv1=' + Math.round(m.dv1.width) + ' dv2=' + Math.round(m.dv2.width) + ' bd=' + Math.round(m.bd1.width));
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

    // 初始：dv1 居中（两边自动边），dv2 兜底半宽，dv3 页脚形状，徽章短文案。
    for (const device of ['desktop', 'tablet', 'mobile']) {
      await switchDevice(device, 'initial-' + device);
      const m = await measure();
      assert.ok(Math.abs(m.dv1.left - (m.client - m.dv1.right)) <= 1.5, device + ' 初始居中不居中: ' + JSON.stringify([m.dv1.left, m.client - m.dv1.right]));
      assert.ok(Math.abs(m.dv2.width - m.client * 0.5) <= 1.5, device + ' 初始兜底半宽不对: ' + m.dv2.width);
      assert.ok(m.scroll <= m.client + 1, device + ' 初始横向滚动');
      console.log('INITIAL-OK ' + device + ' client=' + m.client + ' dv1.center.delta=' + Math.abs(m.dv1.left - (m.client - m.dv1.right)).toFixed(2));
    }

    // 对齐是单值字段：只在桌面写一次，三端必须一致。
    await switchDevice('desktop', 'edit-align');
    await editOption('dv1', 'style', 'align', 'right', '右对齐', 'dv1 对齐=右');

    // 宽度是分端字段：桌面改一次，平板/手机保持文档里的分端值。
    await openTab('dv1', 'layout');
    {
      const before = {node: await nodeOf('dv1'), undo: await undoLen()};
      await typeInto('#wb-inspector [data-wb-slot="advanced.width"] .wb-size-value', '70%');
      const after = {node: await nodeOf('dv1'), undo: await undoLen()};
      await recordHistory('dv1', 'dv1 宽度=70%', before, after);
      assert.equal(after.node.props.advanced.width.desktop, '70%');
      assert.equal(after.node.props.advanced.width.tablet, '55%', '分端宽度被写串');
    }

    // 嵌入文案（单值）与位置（单值）。
    await editText('dv2', 'content', 'inset.text', '或者或者', 'dv2 嵌入文案');
    await editOption('dv2', 'layout', 'inset.position', 'left', '靠左', 'dv2 嵌入位置=靠左');
    {
      const m = await measure();
      assert.deepEqual(m.lineGrow, ['0.5', '1.5'], '嵌入位置没有改变两段线的比例: ' + JSON.stringify(m.lineGrow));
      console.log('INSET-POSITION-OK ' + JSON.stringify(m.lineGrow));
    }

    // 平板：作者外边距 32px → 44px，对齐仍必须赢（历史缺陷的现场复现）。
    await switchDevice('tablet', 'edit-margin');
    await openTab('dv1', 'layout');
    {
      const before = {node: await nodeOf('dv1'), undo: await undoLen()};
      await editMarginSide('dv1', '左', '44', 'dv1 平板外边距');
      const after = {node: await nodeOf('dv1'), undo: await undoLen()};
      await recordHistory('dv1', 'dv1 平板外边距=44px', before, after);
      assert.equal(after.node.props.advanced.margin.tablet.left, '44px');
      // 解除联动后只写单边：其余三边与另外两端保持原样。
      assert.ok(!after.node.props.advanced.margin.tablet.right, '联通改动写到了右边');
      assert.equal(after.node.props.advanced.margin.desktop.left, '40px', '改动串到桌面端');
      assert.equal(after.node.props.advanced.margin.mobile.left, '24px', '改动串到手机端');
      const m = await measure();
      assert.notEqual(m.dv1.ml, '44px', '平板端对齐被作者外边距吃掉');
      assert.ok(Math.abs(m.dv1.right - m.client) <= 1, '平板端加外边距后不再贴右: ' + m.dv1.right + ' vs ' + m.client);
      console.log('MARGIN-VS-ALIGN-OK tablet ml=' + m.dv1.ml + ' right=' + m.dv1.right + ' author=44px');
    }

    // 长文案：单值字段，桌面写一次，三端一致。
    await switchDevice('desktop', 'edit-long');
    await editText('dv2', 'content', 'inset.text', LONG_INSET, 'dv2 嵌入长文案');
    await editText('bd1', 'content', 'text', LONG_BADGE, 'badge 长文案');

    const doc = await docOf();
    // 单值字段不许按端写：文档里必须是字符串，不是 {desktop,tablet,mobile}。
    assert.equal(typeof doc.root.find((n) => n.id === 'dv2').props.inset.text, 'string', '嵌入文案被写成分端对象');
    assert.equal(typeof doc.root.find((n) => n.id === 'bd1').props.text, 'string', '徽章文案被写成分端对象');
    assert.equal(doc.root.find((n) => n.id === 'dv1').props.align, 'right', '对齐被写成分端对象');

    for (const device of ['desktop', 'tablet', 'mobile']) {
      await switchDevice(device, 'audit-' + device);
      await audit('audit-' + device, doc, {insetText: LONG_INSET, badgeText: LONG_BADGE});
    }

    // 保存重开：逐字一致。
    for (const device of ['desktop', 'tablet', 'mobile']) {
      await switchDevice(device, 'save-' + device);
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

    const publishedDoc = await docOf();
    for (const [device, width] of [['desktop', 1440], ['tablet', 768], ['mobile', 375]]) {
      await page.setViewport({width, height: 1000, isMobile: width === 375, hasTouch: width === 375});
      const r = await page.goto(base + '/published');
      assert.equal(r.status(), 200);
      assert.equal(r.headers()['x-compile-delta'], '0', device + ' 静态回读触发了重新编译');
      const view = await page.evaluate(() => {
        const page = document.documentElement;
        const box = (el) => {
          if (!el) return null;
          const r = el.getBoundingClientRect();
          const s = getComputedStyle(el);
          return {left: r.left, right: r.right, width: r.width, ml: s.marginLeft, mr: s.marginRight};
        };
        const rects = (el) => {
          if (!el) return 0;
          const range = document.createRange();
          range.selectNodeContents(el);
          return [...range.getClientRects()].filter((x) => x.width > 1).length;
        };
        const bd1 = document.querySelector('.sky-c-bd1');
        return {
          client: page.clientWidth,
          scroll: page.scrollWidth,
          bodyW: document.body.getBoundingClientRect().width,
          dv1: box(document.querySelector('.sky-c-dv1')),
          dv2: box(document.querySelector('.sky-c-dv2')),
          dv3: box(document.querySelector('.sky-c-dv3')),
          bd1: box(bd1),
          insetText: (document.querySelector('.sky-c-dv2 .dt-inset') || {}).textContent || '',
          insetLines: rects(document.querySelector('.sky-c-dv2 .dt-inset')),
          badgeText: bd1 ? bd1.textContent.trim() : '',
          badgeLines: rects(bd1),
          badgeRole: bd1 ? bd1.getAttribute('role') : 'missing',
          badgeLabel: bd1 ? bd1.getAttribute('aria-label') : null,
          bridge: document.querySelectorAll('[data-wb-field],[data-wb-bridge],#wb-inspector').length,
        };
      });
      records.push({label: 'published-' + width, ...view});
      assert.equal(view.bridge, 0, device + ' 发布页残留编辑器桥');
      assert.ok(view.scroll <= view.client + 1, device + ' 发布页横向滚动');
      assert.equal(view.insetText.trim(), LONG_INSET, device + ' 发布页嵌入文案丢失');
      assert.equal(view.badgeText, LONG_BADGE, device + ' 发布页徽章文案丢失');
      if (view.client <= 400) assert.ok(view.badgeLines > 1, device + ' 发布页徽章没有折行');
      assert.equal(view.badgeRole, null, device + ' 发布页徽章仍是 live region');
      assert.equal(view.badgeLabel, LONG_BADGE, device + ' 发布页徽章可访问名称丢失');
      const ratio = parseFloat(publishedDoc.root.find((n) => n.id === 'dv1').props.advanced.width[device]);
      assert.ok(Math.abs(view.dv1.right - view.client) <= 1, device + ' 发布页 dv1 没贴右: ' + view.dv1.right + ' vs ' + view.client);
      assert.ok(Math.abs(view.dv1.width - view.client * ratio / 100) <= 1.5, device + ' 发布页 dv1 宽度不对');
      const foot = publishedDoc.root.find((n) => n.id === 'dv3').props.advanced.margin[device];
      assert.equal(view.dv3.ml, foot.left, device + ' 发布页 dv3 左外边距被吃掉');
      assert.equal(view.dv3.mr, foot.right, device + ' 发布页 dv3 右外边距被吃掉');
      await page.screenshot({path: out + '/published-' + width + '.png'});
      console.log('PUBLISHED-OK ' + device + ' client=' + view.client + ' dv1=' + Math.round(view.dv1.width) + ' badge=' + Math.round(view.bd1.width));
    }

    assert.deepEqual(errors, [], '控制台错误');
    assert.deepEqual(network, [], '网络错误');
    console.log('NETWORK-ERRORS []');
    console.log('DIVIDER-BADGE-POLISH2-OK');
  } finally {
    fs.writeFileSync(out + '/records.json', JSON.stringify({records, errors, network}, null, 2));
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});