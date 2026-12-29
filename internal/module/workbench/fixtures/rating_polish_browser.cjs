'use strict';
// 评分验收：半星门槛（4.2 → 4 满 + 1 空）、同页两实例的 clipPath id 唯一且引用自洽。
const {assert, openSession, editor, dump} = require('./basic_polish_common.cjs');
const {canvasFrame} = require('./canvas-frame.cjs');

const OUT = process.env.GOWP_POLISH_SHOTS || '/home/sky/project/go/wp/tmp/polish-rating-20261128/shots';

const readRating = (sel) => {
  const root = document.querySelector(sel);
  if (!root) return {found: false};
  const stars = [...root.querySelectorAll('.sky-star')];
  const forms = stars.map((s) => {
    const svg = s.querySelector('svg');
    if (!svg) return 'none';
    if (svg.querySelector('clipPath')) return 'half';
    return svg.getAttribute('fill') === 'currentColor' ? 'full' : 'empty';
  });
  const clips = [...root.querySelectorAll('clipPath')].map((c) => {
    const rect = c.querySelector('rect');
    return {
      id: c.id,
      rectW: rect ? rect.getAttribute('width') : null,
      rectH: rect ? rect.getAttribute('height') : null,
      viewBox: c.ownerSVGElement ? c.ownerSVGElement.getAttribute('viewBox') : null,
    };
  });
  const refs = [...root.querySelectorAll('[clip-path]')].map((p) => p.getAttribute('clip-path'));
  const allIds = [...document.querySelectorAll('[id^="sky-star-half-"]')].map((e) => e.id);
  const rect = root.getBoundingClientRect();
  return {
    found: true,
    count: stars.length,
    forms,
    full: forms.filter((f) => f === 'full').length,
    half: forms.filter((f) => f === 'half').length,
    empty: forms.filter((f) => f === 'empty').length,
    starW: stars.map((s) => s.getBoundingClientRect().width),
    rootW: rect.width,
    rootH: rect.height,
    aria: root.getAttribute('aria-label'),
    clips,
    refs,
    allIds,
    uniqueIds: new Set(allIds).size === allIds.length,
    visible: root.checkVisibility({checkOpacity: true, checkVisibilityCSS: true}),
    overflow: document.documentElement.scrollWidth - innerWidth,
  };
};

// page.evaluate 只序列化传进去的函数本身，所以发布页的环境探测单独一发。
const PAGE_ENV = () => ({
  editorBridge: typeof window.__wb,
  chrome: !!document.querySelector('#wb-canvas, .wb-toolbar, .wb-inspector'),
});

(async () => {
  const session = await openSession(process.argv[2]);
  const {page, records, errors, network, base} = session;
  const ed = editor(page, {nodeId: 'editable', rootSelector: '.sky-c-editable.sky-rating', records});
  try {
    await page.goto(base + '/editor');
    await ed.settled();

    for (const [device] of [['desktop'], ['tablet'], ['mobile']]) {
      await ed.switchDevice(device, 'device-' + device);
      const editable = await ed.frameEval(readRating, '.sky-c-editable.sky-rating');
      records.push({label: 'rating-editable-' + device, ...editable});
      assert.ok(editable.found && editable.visible, device + ' 评分节点缺失');
      assert.equal(editable.count, 5, device + ' 星数不对');
      assert.deepEqual(editable.forms, ['full', 'full', 'full', 'full', 'half'], device + ' 4.5 的星形组合不对: ' + JSON.stringify(editable.forms));
      assert.ok(editable.starW.every((w) => w > 0), device + ' 星宽为 0: ' + JSON.stringify(editable.starW));
      assert.ok(Math.abs(editable.starW[0] - editable.starW[4]) < 0.5, device + ' 星宽不一致');
      assert.ok(editable.rootW >= editable.starW[0] * 5 - 1, device + ' 评分整体宽度不足五颗星');
      assert.ok(editable.aria && editable.aria.indexOf('4.5') >= 0, device + ' aria 文案未带分值: ' + editable.aria);
      assert.ok(editable.overflow <= 1, device + ' 页面横向溢出');
      console.log('STAR-FORMS-OK ' + device + ' ' + editable.forms.join(',') + ' star=' + editable.starW[0].toFixed(1) + 'px');
    }

    // 两个实例的半星 clipPath：id 互不相同，且各自 clip-path 指向自己的 defs。
    const pair = await ed.frameEval(() => {
      const a = document.querySelector('.sky-c-halfa.sky-rating');
      const b = document.querySelector('.sky-c-halfb.sky-rating');
      const info = (el) => {
        const cp = el.querySelector('clipPath');
        const filled = el.querySelector('[clip-path]');
        return {
          clipId: cp ? cp.id : null,
          ref: filled ? filled.getAttribute('clip-path') : null,
          rectW: cp && cp.querySelector('rect') ? cp.querySelector('rect').getAttribute('width') : null,
          insideSvg: !!(cp && cp.ownerSVGElement && el.contains(cp.ownerSVGElement)),
          half: [...el.querySelectorAll('.sky-star')].filter((s) => s.querySelector('clipPath')).length,
        };
      };
      const ids = [...document.querySelectorAll('[id^="sky-star-half-"]')].map((e) => e.id);
      return {a: info(a), b: info(b), ids, unique: new Set(ids).size === ids.length};
    });
    records.push({label: 'clip-ids', ...pair});
    assert.ok(pair.a.half === 1 && pair.b.half === 1, '两个实例都应各有一颗半星');
    assert.ok(pair.a.clipId && pair.b.clipId, '半星缺少 clipPath');
    assert.notEqual(pair.a.clipId, pair.b.clipId, '同页两个实例的 clipPath id 重复: ' + pair.a.clipId);
    assert.equal(pair.a.ref, 'url(#' + pair.a.clipId + ')', '实例 A 的 clip-path 引用错');
    assert.equal(pair.b.ref, 'url(#' + pair.b.clipId + ')', '实例 B 的 clip-path 引用错');
    assert.ok(pair.a.insideSvg && pair.b.insideSvg, 'clipPath 不在各自的 svg 内');
    assert.equal(pair.a.rectW, '12', '半星裁剪宽度不是 12/24');
    assert.ok(pair.unique, '页面存在重复的 clipPath id: ' + JSON.stringify(pair.ids));
    console.log('CLIP-ID-OK ' + pair.a.clipId + ' != ' + pair.b.clipId);

    // 4.5 → 4.2：半星消失，变成 4 满 + 1 空；一次编辑恰好一条历史。
    await ed.switchDevice('mobile', 'before-value-edit');
    const props = await ed.editField('评分值', '4.2', 'content');
    assert.equal(props.value, 4.2, '评分值未写进文档: ' + JSON.stringify(props));
    // 重做后整页预览异步重建，旧画布里的星级组件仍然存在。
    await (await canvasFrame(page)).waitForSelector('.sky-c-editable.sky-rating[aria-label*="4.2"]');
    const after = await ed.frameEval(readRating, '.sky-c-editable.sky-rating');
    records.push({label: 'after-value-edit-mobile', ...after});
    assert.deepEqual(after.forms, ['full', 'full', 'full', 'full', 'empty'], '4.2 仍被画成半星: ' + JSON.stringify(after.forms));
    assert.equal(after.half, 0, '4.2 不该出现半星');
    assert.ok(after.aria && after.aria.indexOf('4.2') >= 0, '4.2 的 aria 文案不对: ' + after.aria);
    console.log('HALF-THRESHOLD-OK 4.2 -> ' + after.forms.join(','));

    await ed.saveReopen('mobile');

    await ed.publishDoc();
    for (const width of [1440, 768, 375]) {
      await ed.openPublished(width);
      const env = await page.evaluate(PAGE_ENV);
      const editable = Object.assign(await page.evaluate(readRating, '.sky-c-editable.sky-rating'), env);
      const halfa = Object.assign(await page.evaluate(readRating, '.sky-c-halfa.sky-rating'), env);
      const halfb = Object.assign(await page.evaluate(readRating, '.sky-c-halfb.sky-rating'), env);
      records.push({label: 'published-' + width, editable, halfa, halfb});
      assert.ok(editable.found && editable.visible, width + ' 发布页缺评分节点');
      assert.deepEqual(editable.forms, ['full', 'full', 'full', 'full', 'empty'], width + ' 发布页 4.2 仍画半星: ' + JSON.stringify(editable.forms));
      assert.equal(halfa.half, 1);
      assert.equal(halfb.half, 1);
      assert.notEqual(halfa.clips[0].id, halfb.clips[0].id, width + ' 发布页 clipPath id 重复');
      assert.equal(halfa.refs[0], 'url(#' + halfa.clips[0].id + ')', width + ' 发布页实例 A 引用错');
      assert.equal(halfb.refs[0], 'url(#' + halfb.clips[0].id + ')', width + ' 发布页实例 B 引用错');
      assert.ok(editable.uniqueIds && halfa.uniqueIds && halfb.uniqueIds, width + ' 发布页存在重复 clipPath id');
      assert.equal(editable.editorBridge, 'undefined', width + ' 发布页残留编辑器桥');
      assert.equal(editable.chrome, false, width + ' 发布页残留编辑器壳');
      assert.ok(editable.overflow <= 1, width + ' 发布页横向溢出');
      console.log('PUBLISHED-OK ' + width + ' ' + editable.forms.join(','));
    }

    assert.deepEqual(errors, [], '控制台错误');
    assert.deepEqual(network, [], '网络错误');
    console.log('RATING-POLISH-OK');
  } finally {
    dump(session, OUT);
    await session.browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
