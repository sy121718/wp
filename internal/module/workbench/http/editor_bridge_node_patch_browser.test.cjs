// 画布桥接的节点替换契约（真实 Chromium）：
//   替换前派发 wb:node-dispose、替换后派发 wb:node-ready 并重增强，
//   选中态与滚动位置保持，节点样式按 data-node-style 同步/删除。
//
// 桥接脚本运行在画布 iframe 自己的文档里，因此直接在当前页面加载它，
// 用 dispatchEvent 派发 message 事件即可（等价父窗口 postMessage 到本窗口）。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const test = require('node:test');
const {launch}=require('../fixtures/puppeteer.cjs');

const BRIDGE_JS = path.join(__dirname, '../../../templates/static/js/workbench/editor_bridge.js');

function bridgeSource() {
  // 词条占位符（{{Name}}）在 Go 侧被替换成译文；这里保留原样即可执行。
  return fs.readFileSync(BRIDGE_JS, 'utf8');
}

const PAGE = `<!doctype html><html><head><meta charset="utf-8">
<style id="wb-live-css">.global{color:red}</style>
<style data-node-style="n1">.sky-c-n1{color:blue}</style>
<style data-node-style="stale">.sky-c-stale{color:green}</style>
</head><body style="height:4000px">
<div id="host">
  <div class="sky-c-n1" data-sky-id="n1" style="height:200px">旧内容</div>
</div>
<script>window.__ev = [];</script>
</body></html>`;

test('bridge: 替换保留选中态与滚动、派发生命周期事件、同步节点样式', async (t) => {
  const browser = await launch();
  t.after(() => browser.close());
  const server = http.createServer((req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(PAGE);
  });
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  t.after(() => new Promise((r) => server.close(r)));
  const page = await browser.newPage();
  await page.goto(`http://127.0.0.1:${server.address().port}`, { waitUntil: 'load' });
  await page.addScriptTag({ content: bridgeSource() });

  const out = await page.evaluate(() => {
    const el = document.querySelector('[data-sky-id="n1"]');
    el.classList.add('wb-selected');
    el.addEventListener('wb:node-dispose', () => window.__ev.push('dispose'));
    document.addEventListener('wb:node-ready', () => window.__ev.push('ready'));
    window.scrollTo(0, 120);

    const send = (data) =>
      window.dispatchEvent(new MessageEvent('message', { origin: location.origin, source: window, data: {wb:'editor-bridge',v:1,token:'node-test',...data} }));

    send({type:'wb-bridge-init'});
    send({
      type: 'wb-patch',
      id: 'n1',
      html: '<div class="sky-c-n1" data-sky-id="n1" style="height:120px">新内容</div>',
      css: '.global{color:black}',
      styles: [{ id: 'n1', css: '.sky-c-n1{color:orange}' }],
      revision: 3,
    });
    const fresh = document.querySelector('[data-sky-id="n1"]');
    const afterReplace = {
      text: fresh.textContent,
      selected: fresh.classList.contains('wb-selected'),
      scrollY: window.scrollY,
      nodeStyle: document.querySelector('style[data-node-style="n1"]').textContent,
      liveCSS: document.getElementById('wb-live-css').textContent,
      staleStillThere: !!document.querySelector('style[data-node-style="stale"]'),
      events: window.__ev.slice(),
    };

    // 节点已删除：只清样式，不动 DOM。
    send({ type: 'wb-patch', id: 'n1', removed: true, styles: [{ id: 'n1', css: '.x{}' }], revision: 4 });
    return {
      ...afterReplace,
      nodeStillInDOM: !!document.querySelector('[data-sky-id="n1"]'),
      nodeStyleAfterRemove: !!document.querySelector('style[data-node-style="n1"]'),
    };
  });

  assert.equal(out.text, '新内容');
  assert.equal(out.selected, true, '选中态必须在替换后保留');
  assert.equal(out.scrollY, 120, '局部替换不能改变画布滚动位置');
  assert.deepEqual(out.events, ['dispose', 'ready'], '替换前后各派发一次生命周期事件');
  assert.equal(out.nodeStyle, '.sky-c-n1{color:orange}');
  assert.equal(out.liveCSS, '.global{color:black}');
  assert.equal(out.staleStillThere, true, '未在 styles 清单里的节点样式不该被动');
  // removed 分支：DOM 不动，样式块清掉。
  assert.equal(out.nodeStillInDOM, true);
  assert.equal(out.nodeStyleAfterRemove, false);
});

test('bridge: 首次开启筛选、分页和指针效果分别补入公共资源，保留当前节点直到刷新', async t => {
  const browser = await launch();
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.setContent(PAGE);
  await page.addScriptTag({ content: bridgeSource() });
  const result = await page.evaluate(async () => {
    const send = data => window.dispatchEvent(new MessageEvent('message', {
      origin: location.origin, source: window, data: {wb:'editor-bridge', v:1, token:'node-test', ...data},
    }));
    send({type:'wb-bridge-init'});
    const patch = {type:'wb-patch', id:'n1', css:'.new{}',
      html:'<div class="sky-c-n1"><label><span class="btn btn-secondary">筛选</span></label></div>'};
    const misses = [];
    window.addEventListener('message', e => {
      if (e.data?.type === 'wb-patch-miss') misses.push(e.data.id);
    });
    send(patch);
    const before = document.querySelector('#host').textContent.trim();
    const css = document.querySelector('#wb-live-css').textContent;
    // 同页已有按钮时，后续修改仍可只替换节点。
    document.body.insertAdjacentHTML('beforeend', '<button class="btn">搜索</button>');
    send(patch);
    const after = document.querySelector('#host').textContent.trim();
    // 已经有按钮也不能替代公共分页。单页时先显示隐藏宿主，以便筛选后扩为多页。
    const pager = { ...patch, html:'<div class="sky-c-n1">商品<nav class="pagination-pages" hidden></nav></div>' };
    send(pager);
    const beforePager = document.querySelector('#host').textContent.trim();
    document.body.insertAdjacentHTML('beforeend', '<nav class="pagination-pages" hidden></nav>');
    send(pager);
    const afterPager = document.querySelector('#host').textContent.trim();
    // 表单基础样式按整段裁剪。首次任一类要整页补齐，有一类后新增其它输入不应再重载。
    const fields = ['form-input','form-select','form-textarea','checkbox','radio','wb-stepper','wb-seg'];
    for (const cls of fields) {
      send({...patch, html:'<div class="sky-c-n1 '+cls+'">首个表单</div>'});
      assertNotReplaced();
    }
    function assertNotReplaced() {
      if (document.querySelector('#host').textContent.trim() !== afterPager) throw new Error('缺少公共样式时提前替换了节点');
    }
    document.body.insertAdjacentHTML('beforeend','<input class="form-input">');
    send({...patch, html:'<div class="sky-c-n1"><textarea class="form-textarea">说明</textarea></div>'});
    const pointer = {...patch, html:'<div class="sky-c-n1 sky-pointer sky-pointer-magnet">磁吸</div>'};
    send(pointer);
    const wave = {...patch, html:'<div class="sky-c-n1"><button data-ip-waveglass disabled>波面</button></div>'};
    send(wave);
    send({...patch, html:'<div class="sky-c-n1" data-interactivepad>普通画板</div>'});
    const afterForm = document.querySelector('#host').textContent.trim();
    // 画布已加载过脚本，即使当前没有效果节点，重新启用也只需局部替换。
    document.documentElement.dataset.skyWaveglassBound = '1';
    send(wave);
    if (document.querySelector('#host').textContent.trim() !== '波面') throw new Error('波面脚本已加载时应允许局部更新');
    document.documentElement.dataset.skyPointerBound = '1';
    send(pointer);
    await new Promise(resolve => {
      window.addEventListener('message', e => { if (e.data === 'done') resolve(); });
      window.postMessage('done', '*');
    });
    return {before, css, misses, after, beforePager, afterPager, afterForm, afterPointer:document.querySelector('#host').textContent.trim()};
  });
  assert.deepEqual(result, {before:'旧内容', css:'.global{color:red}', misses:Array(12).fill('n1'), after:'筛选', beforePager:'筛选', afterPager:'商品', afterForm:'说明', afterPointer:'磁吸'});
});
