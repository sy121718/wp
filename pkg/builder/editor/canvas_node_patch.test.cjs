// 画布节点级热更新的客户端契约：revision 防乱序、节点样式随节点替换/删除同步。
//
// 用真实 Chromium 跑（DOMParser 与 postMessage 都是浏览器行为，桩不出来），
// 但不起服务：iframe 用 srcdoc 里的最小文档，postMessage 目标就是它自己。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const test = require('node:test');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const EDITOR_JS = path.join(__dirname, 'assets/js/editor');

// canvas.js 是 ESM 片段：去掉 import/type-only export，只留可执行部分。
function canvasSource() {
  return fs
    .readFileSync(path.join(EDITOR_JS, 'methods/canvas.js'), 'utf8')
    .replace(/\bimport\s*(?:\{[^}]*\}|\*\s*as\s+\w+|\w+(?:\s*,\s*\{[^}]*\})?)?\s*from\s*[\"'][^\"']+[\"']\s*;?/g, '')
    .replace(/^export\s*\{[\s\S]*?\};?$/gm, '')
    .replace(/\bexport\s+const\s+/g, 'const ');
}

// 预览响应：h1 有节点样式，h2 没有；h3 不存在（模拟节点已被删）。
const PREVIEW_HTML = `<!doctype html><html><head>
<style>.global-a{color:red}</style>
<style data-node-style="h1">.sky-c-h1{color:blue}</style>
<style data-node-style="h2">.sky-c-h2{color:green}</style>
</head><body>
<div class="sky-c-h1" data-sky-id="h1">标题一</div>
<div class="sky-c-h2" data-sky-id="h2">标题二</div>
</body></html>`;

test('draw/rewrite: revision 丢弃迟到响应，样式按节点同步', async (t) => {
  const browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
  t.after(() => browser.close());
  // 必须有一个真实 origin：postMessage 的 targetOrigin 取 location.origin，
  // about:blank 下它是 "null"，浏览器会直接拒绝发送。
  const pageHTML = `<!doctype html><meta charset="utf-8">
<iframe id="wb-canvas" srcdoc="<!doctype html><body><div class='sky-c-h1' data-sky-id='h1'>old</div><div class='sky-c-h2' data-sky-id='h2'>old2</div></body>"></iframe>
<script>window.__patches = [];</script>`;
  const server = http.createServer((req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(pageHTML);
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise((resolve) => server.close(resolve)));
  const origin = `http://127.0.0.1:${server.address().port}`;
  const page = await browser.newPage();
  await page.goto(origin, { waitUntil: 'load' });

  const result = await page.evaluate(async (source, previewHTML) => {
    // 桩：画布 iframe 收到 postMessage 后记录，不做真实替换。
    const frame = document.getElementById('wb-canvas');
    frame.contentWindow.addEventListener('message', (ev) => {
      if (ev.data && ev.data.type === 'wb-patch') window.__patches.push(ev.data);
    });

    const pending = [];
    const ctx = {
      console,
      location,
      setTimeout,
      clearTimeout,
      CustomEvent,
      window,
      document,
      DOMParser,
      JSON,
    };
    ctx.getHost = () => ({
      submitPreview() {},
      fetchPreview() {
        return new Promise((resolve) => pending.push(resolve));
      },
    });
    const self = {
      refreshCanvas() { (this.refreshes = this.refreshes || 0); this.refreshes++; },
      _geometryPendingPatch: undefined,
    };
    // 在页面作用域里执行 canvas.js（去掉 import/export 后就是一段普通代码）。
    const fn = new Function('ctx', 'self', 'source', `
      with (ctx) { ${source}; return canvasMethods; }
    `);
    const methods = fn(ctx, self, source);
    self.patchCanvas = methods.patchCanvas.bind(self);
    self.bumpCanvasRevision = methods.bumpCanvasRevision.bind(self);
    self.latestCanvasRevision = methods.latestCanvasRevision.bind(self);
    self.fetchCanvasHTML = methods.fetchCanvasHTML.bind(self);

    // 连续两次请求同一个节点：只有第二次（rev2）能落地。
    self.patchCanvas('h2');
    self.patchCanvas('h2');
    const firstRev = self.latestCanvasRevision('h2');
    pending[pending.length - 1](previewHTML); // 先满足 rev2
    await new Promise((r) => setTimeout(r, 30));
    pending[0](previewHTML); // rev1 迟到
    await new Promise((r) => setTimeout(r, 30));

    const survived = window.__patches.map((p) => p.revision);
    const last = window.__patches[window.__patches.length - 1];

    // 节点已被删除：只带 removed 标记 + 样式清单，不替换 DOM。
    pending.length = 0;
    self.patchCanvas('h3');
    pending[0](previewHTML);
    await new Promise((r) => setTimeout(r, 30));
    const removedMsg = window.__patches[window.__patches.length - 1];

    return {
      firstRev,
      patchCount: window.__patches.length,
      survived,
      lastStyles: last ? last.styles : null,
      lastHtml: last ? last.html : '',
      lastCss: last ? last.css : null,
      removedFlag: removedMsg ? removedMsg.removed : null,
      removedStyles: removedMsg ? removedMsg.styles : null,
      refreshes: self.refreshes || 0,
    };
  }, canvasSource(), PREVIEW_HTML);

  // rev2 落地、rev1 被丢弃：只有一次 patch，且 revision 是最后那次。
  assert.equal(result.survived.length, 1, `迟到响应应被丢弃，实际收到 ${JSON.stringify(result.survived)}`);
  assert.equal(result.lastHtml.includes('sky-c-h2'), true);
  assert.equal(result.lastCss, '.sky-c-h2{color:green}');
  assert.deepEqual(
    result.lastStyles.map((s) => s.id),
    ['h1', 'h2'],
    '样式清单应覆盖所有节点样式块',
  );
  // 节点不存在时不换 DOM，只让 iframe 清样式。
  assert.equal(result.removedFlag, true);
  assert.equal(result.removedStyles.length, 2);
  assert.equal(result.refreshes, 0, '节点删除不应触发整页刷新');
});
