'use strict';
// 图标验收：根元素本身就是 svg，后代 svg 规则永不命中；删掉后尺寸只剩几何层一个来源。
const {assert, openSession, editor, dump} = require('./basic_polish_common.cjs');

const OUT = process.env.GOWP_POLISH_SHOTS || '/home/sky/project/go/wp/tmp/polish-icon-20261128/shots';

// readIcon 必须在页面里自包含：page.evaluate / frame.evaluate 只序列化函数本身。
const readIcon = (sel) => {
  const root = document.querySelector(sel);
  if (!root) return {found: false};
  const cs = getComputedStyle(root);
  const classes = [...root.classList].filter((c) => c.indexOf('sky-c-') === 0);
  const cls = classes.length ? '.' + classes[0] : null;
  const rules = [];
  const walk = (r, media) => {
    if (r.cssRules) for (const c of r.cssRules) walk(c, c.conditionText || media);
    if (!r.selectorText || !cls || r.selectorText.indexOf(cls) < 0) return;
    if (!r.style.width && !r.style.height) return;
    rules.push({
      sel: r.selectorText,
      width: r.style.width,
      height: r.style.height,
      media: media || '',
      applied: !media || matchMedia(media).matches,
      descendant: r.selectorText !== cls,
    });
  };
  if (cls) for (const sheet of document.styleSheets) {
    let list;
    try {
      list = sheet.cssRules;
    } catch (e) {
      continue;
    }
    for (const rule of list) walk(rule, '');
  }
  return {
    found: true,
    tag: root.tagName.toLowerCase(),
    hasNestedSvg: !!root.querySelector('svg'),
    width: cs.width,
    height: cs.height,
    display: cs.display,
    color: cs.color,
    cls,
    rules,
    applied: rules.filter((r) => r.applied),
    nonRoot: rules.filter((r) => r.descendant),
    visible: root.checkVisibility({checkOpacity: true, checkVisibilityCSS: true}),
    overflow: document.documentElement.scrollWidth - innerWidth,
  };
};

const PAGE_ENV = () => ({
  editorBridge: typeof window.__wb,
  chrome: !!document.querySelector('#wb-canvas, .wb-toolbar, .wb-inspector'),
});

const verify = (m, prefix, w, h) => {
  assert.ok(m.found && m.visible, prefix + ' 图标不可见');
  assert.equal(m.tag, 'svg', prefix + ' 根元素不是 svg');
  assert.equal(m.hasNestedSvg, false, prefix + ' 出现了后代 svg');
  assert.equal(m.width, w + 'px', prefix + ' computed 宽度不是 ' + w + 'px: ' + m.width);
  assert.equal(m.height, h + 'px', prefix + ' computed 高度不是 ' + h + 'px: ' + m.height);
  assert.equal(m.nonRoot.length, 0, prefix + ' 尺寸规则落到了非根选择器: ' + JSON.stringify(m.nonRoot));
  assert.ok(m.applied.length >= 1, prefix + ' 没有生效的根类尺寸声明: ' + JSON.stringify(m.rules));
  assert.equal(m.applied[0].sel, m.cls, prefix + ' 生效的尺寸规则不是根类选择器: ' + JSON.stringify(m.applied));
  assert.ok(m.overflow <= 1, prefix + ' 页面横向溢出');
};

(async () => {
  const session = await openSession(process.argv[2]);
  const {page, records, errors, network, base} = session;
  const ed = editor(page, {nodeId: 'editable', rootSelector: '.sky-c-editable.sky-icon', records});
  try {
    await page.goto(base + '/editor');
    await ed.settled();

    for (const [device] of [['desktop'], ['tablet'], ['mobile']]) {
      await ed.switchDevice(device, 'device-' + device);
      for (const [id, px] of [['editable', 24], ['custom', 40]]) {
        // 图标是独立的两轴尺寸：编辑宽度不动高度。
        const m = await ed.frameEval(readIcon, '.sky-c-' + id + '.sky-icon');
        records.push({label: 'icon-' + id + '-' + device, ...m});
        assert.ok(m.found && m.visible, device + ' ' + id + ' 图标不可见');
        verify(m, device + ' ' + id, px, px);
        assert.equal(m.rules.length, 1, device + ' ' + id + ' 尺寸声明不是单一来源: ' + JSON.stringify(m.rules));
        console.log('SIZE-SOT-OK ' + device + ' ' + id + ' ' + m.width + 'x' + m.height + ' rule=' + m.rules[0].sel);
      }
    }

    // 几何层的宽度是唯一来源：改宽度立刻反映到 computed 尺寸，一次编辑恰好一条历史。
    await ed.switchDevice('mobile', 'before-width-edit');
    const props = await ed.editField('宽度', '32px', 'layout');
    assert.equal(props.advanced.width.mobile, '32px', '宽度未写进 props.advanced.width.mobile: ' + JSON.stringify(props.advanced.width));
    assert.equal(props.advanced.width.desktop, '24px', '桌面断点不该被移动端编辑改写: ' + JSON.stringify(props.advanced.width));
    const edited = await ed.frameEval(readIcon, '.sky-c-editable.sky-icon');
    records.push({label: 'after-width-edit-mobile', ...edited});
    verify(edited, 'after-width-edit-mobile', 32, 24);
    console.log('GEOMETRY-EDIT-OK mobile ' + edited.width + ' rules=' + JSON.stringify(edited.rules.map((r) => r.sel + '@' + (r.media || 'base'))));

    await ed.saveReopen('mobile');

    await ed.publishDoc();
    // 移动端覆盖 32px 只在 <=767px 生效，桌面/平板仍走 24px。
    const PUBLISHED_PX = {1440: {editable: [24, 24], custom: [40, 40]}, 768: {editable: [24, 24], custom: [40, 40]}, 375: {editable: [32, 24], custom: [40, 40]}};
    for (const width of [1440, 768, 375]) {
      await ed.openPublished(width);
      const env = await page.evaluate(PAGE_ENV);
      for (const id of ['editable', 'custom']) {
        const m = Object.assign(await page.evaluate(readIcon, '.sky-c-' + id + '.sky-icon'), env);
        records.push({label: 'published-' + id + '-' + width, ...m});
        verify(m, width + ' 发布页 ' + id, PUBLISHED_PX[width][id][0], PUBLISHED_PX[width][id][1]);
        assert.equal(m.editorBridge, 'undefined', width + ' 发布页残留编辑器桥');
        assert.equal(m.chrome, false, width + ' 发布页残留编辑器壳');
      }
      console.log('PUBLISHED-OK ' + width + ' editable=' + PUBLISHED_PX[width].editable.join('x'));
    }

    assert.deepEqual(errors, [], '控制台错误');
    assert.deepEqual(network, [], '网络错误');
    console.log('ICON-POLISH-OK');
  } finally {
    dump(session, OUT);
    await session.browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});