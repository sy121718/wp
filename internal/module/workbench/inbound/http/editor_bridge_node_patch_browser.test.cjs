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
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const BRIDGE_JS = path.join(__dirname, 'scripts/assets/editor_bridge.js');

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
  const browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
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
      window.dispatchEvent(new MessageEvent('message', { origin: location.origin, data }));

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
