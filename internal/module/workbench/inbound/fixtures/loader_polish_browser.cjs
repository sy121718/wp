'use strict';
// 加载指示验收：三档尺寸（24px / 40px / 50%）在三端都必须是可见非零盒子，
// 50% 必须换算成稳定 px（父级高度 auto 时百分比没有基准）；aria 文案来自模板取词。
const {assert, openSession, editor, dump} = require('./basic_polish_common.cjs');

const OUT = process.env.GOWP_POLISH_SHOTS || '/home/sky/project/go/wp/tmp/polish-loader-20261128/shots';
const ARIA_FALLBACK = '\u52a0\u8f7d\u4e2d';

const readLoader = (sel) => {
  const root = document.querySelector(sel);
  if (!root) return {found: false};
  const shape = root.querySelector('[aria-hidden="true"]');
  const rr = root.getBoundingClientRect();
  const sr = shape ? shape.getBoundingClientRect() : {width: 0, height: 0};
  return {
    found: true,
    sizeVar: getComputedStyle(root).getPropertyValue('--sky-loader-size').trim(),
    shapeW: sr.width,
    shapeH: sr.height,
    rootW: rr.width,
    rootH: rr.height,
    aria: root.getAttribute('aria-label'),
    role: root.getAttribute('role'),
    display: getComputedStyle(root).display,
    visible: root.checkVisibility({checkOpacity: true, checkVisibilityCSS: true}),
    overflow: document.documentElement.scrollWidth - innerWidth,
  };
};

const readPublished = (sel) => {
  const root = document.querySelector(sel);
  if (!root) return {found: false};
  const shape = root.querySelector('[aria-hidden="true"]');
  const sr = shape ? shape.getBoundingClientRect() : {width: 0, height: 0};
  return {
    found: true,
    sizeVar: getComputedStyle(root).getPropertyValue('--sky-loader-size').trim(),
    shapeW: sr.width,
    shapeH: sr.height,
    rootW: root.getBoundingClientRect().width,
    rootH: root.getBoundingClientRect().height,
    aria: root.getAttribute('aria-label'),
    role: root.getAttribute('role'),
    visible: root.checkVisibility({checkOpacity: true, checkVisibilityCSS: true}),
    overflow: document.documentElement.scrollWidth - innerWidth,
    editorBridge: typeof window.__wb,
    chrome: !!document.querySelector('#wb-canvas, .wb-toolbar, .wb-inspector'),
  };
};

(async () => {
  const session = await openSession(process.argv[2]);
  const {page, records, errors, network, base} = session;
  const ed = editor(page, {nodeId: 'percent', rootSelector: '.sky-c-percent', records});
  const edEdit = editor(page, {nodeId: 'editable', rootSelector: '.sky-c-editable', records});
  // [变量值, 根盒子边长]；dots/bars 是分体形态，只有单片尺寸，根盒子按形态各不相同。
  const EXPECT = {editable: ['32px', 32], small: ['24px', 0], medium: ['40px', 0], percent: ['16px', 16]};
  try {
    await page.goto(base + '/editor');
    await ed.settled();

    for (const [device] of [['desktop'], ['tablet'], ['mobile']]) {
      await ed.switchDevice(device, 'device-' + device);
      for (const id of ['editable', 'small', 'medium', 'percent']) {
        const [wantVar, wantBox] = EXPECT[id];
        const m = await ed.frameEval(readLoader, '.sky-c-' + id);
        records.push({label: 'loader-' + id + '-' + device, ...m});
        assert.ok(m.found, device + ' 缺少 ' + id + ' 节点');
        assert.equal(m.sizeVar, wantVar, device + ' ' + id + ' 的尺寸变量不是 ' + wantVar + ': ' + m.sizeVar);
        assert.ok(m.shapeW > 0 && m.shapeH > 0, device + ' ' + id + ' 盒子塌陷: ' + JSON.stringify(m));
        if (wantBox) {
          // 50% 换算成稳定 px 后，盒子由根 span 撑起；spinner 自身旋转，bbox 会大于边长。
          assert.ok(Math.abs(m.rootW - wantBox) < 0.6 && Math.abs(m.rootH - wantBox) < 0.6, device + ' ' + id + ' 根盒子不是 ' + wantBox + 'px: ' + JSON.stringify(m));
        } else {
          assert.ok(m.shapeW >= 4 && m.shapeH >= 4, device + ' ' + id + ' 盒子过小: ' + JSON.stringify(m));
        }
        assert.ok(m.visible, device + ' ' + id + ' 不可见');
        assert.equal(m.role, 'status', device + ' ' + id + ' 缺少 role=status');
        assert.equal(m.aria, ARIA_FALLBACK, device + ' ' + id + ' aria 文案不是模板兜底取词: ' + m.aria);
        assert.ok(m.overflow <= 1, device + ' 页面横向溢出');
        console.log('SIZE-OK ' + device + ' ' + id + ' var=' + m.sizeVar + ' box=' + m.shapeW.toFixed(1) + 'x' + m.shapeH.toFixed(1));
      }
    }

    // editable 的 32px 改成 50%：预览里立刻换算成 16px，一次编辑恰好一条历史；
    // percent 节点继续保持 50%，发布回读时验证存量百分比同样稳定。
    await edEdit.switchDevice('mobile', 'before-size-edit');
    const props = await edEdit.editField('尺寸', '50%', 'style');
    assert.equal(props.size, '50%', '尺寸字段没有写进 props.size: ' + JSON.stringify(props));
    const edited = await ed.frameEval(readLoader, '.sky-c-editable');
    records.push({label: 'after-size-edit-mobile', ...edited});
    assert.equal(edited.sizeVar, '16px', '编辑 50% 后没有换算成 16px: ' + edited.sizeVar);
    assert.ok(Math.abs(edited.rootW - 16) < 0.6 && Math.abs(edited.rootH - 16) < 0.6, '编辑 50% 后根盒子不是 16px: ' + JSON.stringify(edited));
    assert.ok(edited.shapeW > 0 && edited.shapeH > 0 && edited.visible, '编辑 50% 后盒子塌陷: ' + JSON.stringify(edited));
    console.log('PERCENT-EDIT-OK mobile var=' + edited.sizeVar + ' box=' + edited.rootW.toFixed(1) + 'x' + edited.rootH.toFixed(1));

    await ed.saveReopen('mobile');

    await ed.publishDoc();
    for (const width of [1440, 768, 375]) {
      await ed.openPublished(width);
      for (const id of ['editable', 'small', 'medium', 'percent']) {
        const [, wantBox] = EXPECT[id];
        const wantVar = id === 'editable' ? '16px' : EXPECT[id][0]; // 编辑后 editable 也是 50% → 16px
        const m = await page.evaluate(readPublished, '.sky-c-' + id);
        records.push({label: 'published-' + id + '-' + width, ...m});
        assert.ok(m.found && m.visible, width + ' 发布页缺少 ' + id);
        assert.equal(m.sizeVar, wantVar, width + ' 发布页 ' + id + ' 尺寸变量错: ' + m.sizeVar);
        assert.ok(m.shapeW > 0 && m.shapeH > 0, width + ' 发布页 ' + id + ' 盒子塌陷: ' + JSON.stringify(m));
        if (wantBox) {
          const box = id === 'editable' ? 16 : wantBox;
          assert.ok(Math.abs(m.rootW - box) < 0.6 && Math.abs(m.rootH - box) < 0.6, width + ' 发布页 ' + id + ' 根盒子不是 ' + box + 'px: ' + JSON.stringify(m));
        }
        assert.equal(m.role, 'status');
        assert.equal(m.aria, ARIA_FALLBACK, width + ' 发布页 ' + id + ' aria 文案不对: ' + m.aria);
        assert.ok(m.overflow <= 1, width + ' 发布页横向溢出');
        assert.equal(m.editorBridge, 'undefined', width + ' 发布页残留编辑器桥');
        assert.equal(m.chrome, false, width + ' 发布页残留编辑器壳');
      }
      console.log('PUBLISHED-OK ' + width);
    }

    assert.deepEqual(errors, [], '控制台错误');
    assert.deepEqual(network, [], '网络错误');
    console.log('LOADER-POLISH-OK');
  } finally {
    dump(session, OUT);
    await session.browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});