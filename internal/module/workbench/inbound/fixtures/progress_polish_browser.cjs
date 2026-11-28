'use strict';
// 进度条验收：轨道底色走主题令牌（两套变量对照）、超长标签下轨道保底 40%，
// 三端真实设备 + 真实字段历史 + 保存重开 + 发布静态回读。
const {assert, openSession, editor, dump} = require('./basic_polish_common.cjs');

const OUT = process.env.GOWP_POLISH_SHOTS || '/home/sky/project/go/wp/tmp/polish-progress-20261128/shots';

const readProgress = (rootSel) => {
  const root = document.querySelector(rootSel);
  if (!root) return {found: false};
  const track = root.querySelector('.sky-progress-track');
  const bar = root.querySelector('.sky-progress-bar');
  const label = root.querySelector('.sky-progress-label');
  const rr = root.getBoundingClientRect();
  const tr = track.getBoundingClientRect();
  const br = bar.getBoundingClientRect();
  const lr = label.getBoundingClientRect();
  return {
    found: true,
    container: rr.width,
    track: tr.width,
    bar: br.width,
    label: lr.width,
    ratio: rr.width ? tr.width / rr.width : 0,
    fill: tr.width ? br.width / tr.width : 0,
    bg: getComputedStyle(track).backgroundColor,
    minWidth: getComputedStyle(track).minWidth,
    labelWrap: getComputedStyle(label).overflowWrap,
    visible: track.checkVisibility({checkOpacity: true, checkVisibilityCSS: true}),
    overflow: document.documentElement.scrollWidth - innerWidth,
  };
};

const themeProbe = () => {
  const root = document.querySelector('.sky-c-editable.sky-progress');
  const track = root.querySelector('.sky-progress-track');
  const docEl = document.documentElement;
  const read = () => getComputedStyle(track).backgroundColor;
  const parse = (c) => {
    const m = c.match(/rgba?\(([^)]+)\)/);
    const p = m[1].split(',').map(Number);
    return {r: p[0], g: p[1], b: p[2], a: p.length > 3 ? p[3] : 1};
  };
  const over = (fg, bg) => ({r: fg.r * fg.a + bg.r * (1 - fg.a), g: fg.g * fg.a + bg.g * (1 - fg.a), b: fg.b * fg.a + bg.b * (1 - fg.a)});
  const lum = (c) => {
    const f = (v) => {
      const x = v / 255;
      return x <= 0.03928 ? x / 12.92 : Math.pow((x + 0.055) / 1.055, 2.4);
    };
    return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b);
  };
  const contrast = (fg, bg) => {
    const a = lum(over(parse(fg), parse(bg)));
    const b = lum(parse(bg));
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
  };
  const base = read();
  // 两套主题：深底 + 浅色令牌（暗色站）、白底 + 深色令牌（浅色站），各自都必须可分辨。
  docEl.style.backgroundColor = '#111827';
  docEl.style.setProperty('--sky-c-surface-alt', 'rgba(255, 255, 255, 0.22)');
  const darkPage = getComputedStyle(docEl).backgroundColor;
  const light = read();
  const lightContrast = contrast(light, darkPage);
  docEl.style.backgroundColor = '#ffffff';
  docEl.style.setProperty('--sky-c-surface-alt', 'rgba(0, 0, 0, 0.24)');
  const lightPage = getComputedStyle(docEl).backgroundColor;
  const dark = read();
  const darkContrast = contrast(dark, lightPage);
  docEl.style.removeProperty('--sky-c-surface-alt');
  docEl.style.removeProperty('background-color');
  return {base, light, dark, lightContrast, darkContrast, restored: read()};
};

const readPublished = (rootSel) => {
  const root = document.querySelector(rootSel);
  if (!root) return {found: false};
  const track = root.querySelector('.sky-progress-track');
  const bar = root.querySelector('.sky-progress-bar');
  const label = root.querySelector('.sky-progress-label');
  const rr = root.getBoundingClientRect();
  const tr = track.getBoundingClientRect();
  return {
    found: true,
    container: rr.width,
    track: tr.width,
    ratio: rr.width ? tr.width / rr.width : 0,
    fill: tr.width ? bar.getBoundingClientRect().width / tr.width : 0,
    bg: getComputedStyle(track).backgroundColor,
    labelLines: Math.round(label.getBoundingClientRect().height),
    visible: track.checkVisibility({checkOpacity: true, checkVisibilityCSS: true}),
    overflow: document.documentElement.scrollWidth - innerWidth,
    editorBridge: typeof window.__wb,
    chrome: !!document.querySelector('#wb-canvas, .wb-toolbar, .wb-inspector'),
  };
};

(async () => {
  const session = await openSession(process.argv[2]);
  const {page, records, errors, network, base} = session;
  const ed = editor(page, {nodeId: 'editable', rootSelector: '.sky-c-editable.sky-progress', records});
  try {
    await page.goto(base + '/editor');
    await ed.settled();

    for (const [device, width] of [['desktop', 1440], ['tablet', 768], ['mobile', 375]]) {
      await ed.switchDevice(device, 'device-' + device);
      const long = await ed.frameEval(readProgress, '.sky-c-long.sky-progress');
      records.push({label: 'long-label-' + device, ...long});
      assert.ok(long.found && long.container > 0, device + ' 长标签节点缺失');
      assert.ok(long.ratio >= 0.4 - 0.005, device + ' 长标签把轨道挤到 40% 以下: ' + JSON.stringify(long));
      assert.ok(long.track > 0 && long.visible, device + ' 轨道不可见: ' + JSON.stringify(long));
      assert.ok(long.overflow <= 1, device + ' 页面横向溢出: ' + long.overflow);
      assert.equal(long.labelWrap, 'anywhere', device + ' 标签未开启任意折行');
      assert.ok(Math.abs(long.fill - 0.25) < 0.02, device + ' 填充比例不是 25%: ' + long.fill);
      console.log('TRACK-FLOOR-OK ' + device + ' ' + long.track.toFixed(1) + '/' + long.container.toFixed(1) + '=' + (long.ratio * 100).toFixed(1) + '%');

      const theme = await ed.frameEval(themeProbe);
      records.push({label: 'theme-' + device, ...theme});
      assert.equal(theme.base, 'rgba(0, 0, 0, 0.05)', device + ' 缺省轨道底色不是令牌兜底值');
      assert.equal(theme.light, 'rgba(255, 255, 255, 0.22)', device + ' 主题变量未驱动轨道底色');
      assert.equal(theme.dark, 'rgba(0, 0, 0, 0.24)', device + ' 第二套主题变量未驱动轨道底色');
      assert.notEqual(theme.light, theme.dark, device + ' 两套主题轨道同色（令牌没生效）');
      assert.equal(theme.restored, theme.base, device + ' 移除变量后未回到兜底值');
      assert.ok(theme.lightContrast >= 1.5 && theme.darkContrast >= 1.5, device + ' 轨道与页面底色不可分辨: ' + JSON.stringify(theme));
      console.log('THEME-TOKEN-OK ' + device + ' base=' + theme.base + ' light=' + theme.light + ' dark=' + theme.dark);
    }

    // 手机端把标签改成超长串：轨道仍保底 40%，且一次编辑恰好一条历史。
    await ed.switchDevice('mobile', 'before-long-label-edit');
    await ed.editField('标签', 'MOBILELABEL0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcdefghijklmnop', 'content');
    const edited = await ed.frameEval(readProgress, '.sky-c-editable.sky-progress');
    records.push({label: 'after-label-edit-mobile', ...edited});
    assert.ok(edited.ratio >= 0.4 - 0.005, '编辑后长标签把轨道挤到 40% 以下: ' + JSON.stringify(edited));
    assert.ok(edited.overflow <= 1, '编辑后页面横向溢出');
    console.log('LONG-LABEL-EDIT-OK mobile ratio=' + (edited.ratio * 100).toFixed(1) + '%');

    await ed.saveReopen('mobile');

    await ed.publishDoc();
    for (const width of [1440, 768, 375]) {
      await ed.openPublished(width);
      const long = await page.evaluate(readPublished, '.sky-c-long.sky-progress');
      const edited = await page.evaluate(readPublished, '.sky-c-editable.sky-progress');
      records.push({label: 'published-' + width, long, edited});
      assert.ok(long.found && long.visible, width + ' 发布页缺长标签节点');
      assert.ok(long.ratio >= 0.4 - 0.005, width + ' 发布页轨道不足 40%: ' + JSON.stringify(long));
      assert.equal(long.bg, 'rgba(0, 0, 0, 0.05)', width + ' 发布页轨道底色不是令牌兜底值: ' + long.bg);
      assert.ok(edited.ratio >= 0.4 - 0.005, width + ' 发布页编辑后的长标签把轨道挤没了: ' + JSON.stringify(edited));
      assert.ok(long.overflow <= 1 && edited.overflow <= 1, width + ' 发布页横向溢出');
      assert.equal(long.editorBridge, 'undefined', width + ' 发布页残留编辑器桥');
      assert.equal(long.chrome, false, width + ' 发布页残留编辑器壳');
      const theme = await page.evaluate(themeProbe);
      assert.notEqual(theme.light, theme.dark, width + ' 发布页主题令牌未生效');
      console.log('PUBLISHED-OK ' + width + ' ratio=' + (long.ratio * 100).toFixed(1) + '% bg=' + long.bg);
    }

    assert.deepEqual(errors, [], '控制台错误');
    assert.deepEqual(network, [], '网络错误');
    console.log('PROGRESS-POLISH-OK');
  } finally {
    dump(session, OUT);
    await session.browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
