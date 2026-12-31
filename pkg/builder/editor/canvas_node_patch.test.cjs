// 画布节点级热更新的客户端契约：revision 防乱序、节点样式随节点替换/删除同步。
//
// 用真实 Chromium 跑（DOMParser 与 postMessage 都是浏览器行为，桩不出来），
// 本地服务只提供编辑器模块和最小 iframe 文档。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const test = require('node:test');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const EDITOR_JS = path.join(__dirname, 'assets/js/editor');

// 预览响应：h1 和 h2 均有节点样式；h3 不存在（模拟节点已被删）。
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
  const pageHTML = `<!doctype html><meta charset="utf-8">
<iframe id="wb-canvas" srcdoc="<!doctype html><body><div class='sky-c-h1' data-sky-id='h1'>old</div><div class='sky-c-h2' data-sky-id='h2'>old2</div></body>"></iframe>
<script>window.__patches = [];</script>`;
  const server = http.createServer((req, res) => {
    if (/^\/(?:[\w-]+\/)*[\w-]+\.js$/.test(req.url)) {
      return fs.readFile(path.join(EDITOR_JS, req.url), (error, js) => {
        res.writeHead(error ? 404 : 200, { 'Content-Type': 'text/javascript; charset=utf-8' });
        res.end(js);
      });
    }
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(pageHTML);
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise((resolve) => server.close(resolve)));
  const origin = `http://127.0.0.1:${server.address().port}`;
  const page = await browser.newPage();
  await page.goto(origin, { waitUntil: 'load' });

  const result = await page.evaluate(async (previewHTML) => {
    // 桩：画布 iframe 收到 postMessage 后记录，不做真实替换。
    const frame = document.getElementById('wb-canvas');
    frame.contentWindow.addEventListener('message', (ev) => {
      if (ev.data && ev.data.type === 'wb-patch') window.__patches.push(ev.data);
    });

    // 向同一 iframe 追加标记，收到标记时，前面排队的 patch 均已投递。
    const pending = [];
    async function respond(index) {
      pending[index](previewHTML);
      await Promise.resolve();
      await new Promise((resolve) => {
        function onMessage(ev) {
          if (ev.data !== 'patch-flushed') return;
          frame.contentWindow.removeEventListener('message', onMessage);
          resolve();
        }
        frame.contentWindow.addEventListener('message', onMessage);
        frame.contentWindow.postMessage('patch-flushed', location.origin);
      });
    }

    const { configureHost } = await import('/core.js');
    const { canvasMethods: methods } = await import('/methods/canvas.js');
    configureHost({
      submitPreview() {},
      fetchPreview() {
        return new Promise((resolve) => pending.push(resolve));
      },
    });
    const self = {
      findParent() { return null; },
      refreshCanvas() { (this.refreshes = this.refreshes || 0); this.refreshes++; },
      _geometryPendingPatch: undefined,
      _patchSeq: 0, device: 'desktop', doc: { root: [] },
    };
    self.patchCanvas = methods.patchCanvas.bind(self);
    self.fetchCanvasHTML = methods.fetchCanvasHTML.bind(self);

    // 连续两次请求同一个节点：只有第二次（rev2）能落地。
    self.patchCanvas('h2');
    self.patchCanvas('h2');
    const latestRev = self._patchSeq;
    await respond(1); // 先满足 rev2
    await respond(0); // rev1 迟到

    const survived = window.__patches.map((p) => p.revision);
    const last = window.__patches[window.__patches.length - 1];

    // 节点已被删除：只带 removed 标记 + 样式清单，不替换 DOM。
    pending.length = 0;
    self.patchCanvas('h3');
    await respond(0);
    const removedMsg = window.__patches[window.__patches.length - 1];

    const patchCount = window.__patches.length;
    // 不同节点并行，后发的先返回也不能提前清空 pending 或让迟到的全页样式回滚兄弟节点。
    pending.length = 0;
    self.patchCanvas('h1');
    self.patchCanvas('h2');
    await respond(1);
    const waiting = !!self._geometryPendingPatch;
    await respond(0);
    const parallel = window.__patches.slice(patchCount);
    const complete = !self._geometryPendingPatch;

    // 旧请求跨越整页提交后不能写回，或把新请求的 pending 错清掉。
    pending.length = 0;
    self.patchCanvas('h1');
    methods.submitCanvas.call(self);
    self._canvasBridgeAlive = true;
    self.patchCanvas('h2');
    const current = self._patchSeq;
    await respond(0);
    const pendingAfterStale = self._geometryPendingPatch;
    await respond(1);
    const afterReload = window.__patches.slice(patchCount + parallel.length);

    // 手势开始立即淘汰未完成的请求，避免拖动中的节点被旧样式覆盖。
    pending.length = 0;
    self.patchCanvas('h2');
    methods.applyBridgeEditorOp.call(self, { op: 'geometry-gesture-begin' });
    await respond(0);
    const countAfterGesture = window.__patches.length;
    const pendingAfterGesture = self._geometryPendingPatch;

    // 单节点端点迟到失败时不能再请求整页。当前请求两层编译都失败才允许重载。
    const { patchCanvasNode } = await import('/canvas-patch.js');
    const nodeRequests = [];
    let fallbacks = 0;
    configureHost({
      fetchNodePreview() {
        return new Promise((resolve, reject) => nodeRequests.push({resolve, reject}));
      },
      fetchPreview() {
        fallbacks++;
        throw Error('页面编译失败');
      }
    });
    const stale = patchCanvasNode(self, 'h1');
    const fresh = patchCanvasNode(self, 'h1');
    nodeRequests[0].reject(Error('旧请求失败'));
    await stale;
    const pendingFresh = self._geometryPendingPatch === self._patchSeq;
    const diagnostics = [];
    const originalError = console.error;
    try {
      console.error = (_, detail) => diagnostics.push([detail.id, detail.nodeError.message, detail.error.message]);
      nodeRequests[1].reject(Error('节点编译失败'));
      await fresh;
    } finally {
      console.error = originalError;
    }
    return {
      latestRev, patchCount, parallel, waiting, complete, afterReload,
      current, pendingAfterStale, countAfterGesture, pendingAfterGesture, fallbacks, pendingFresh, diagnostics,
      finished: !self._geometryPendingPatch, needsFull: self._canvasNeedsFull,
      survived,
      lastStyles: last ? last.styles : null,
      lastHtml: last ? last.html : '',
      lastCss: last ? last.css : null,
      removedFlag: removedMsg ? removedMsg.removed : null,
      removedStyles: removedMsg ? removedMsg.styles : null,
      refreshes: self.refreshes || 0,
    };
  }, PREVIEW_HTML);

  // rev2 落地、rev1 被丢弃：只有一次 patch，且 revision 是最后那次。
  assert.equal(result.survived.length, 1, `迟到响应应被丢弃，实际收到 ${JSON.stringify(result.survived)}`);
  assert.deepEqual(result.survived, [result.latestRev]);
  assert.equal(result.lastHtml.includes('sky-c-h2'), true);
  assert.equal(result.lastCss, '.sky-c-h2{color:green}');
  assert.deepEqual(
    result.lastStyles.map((s) => s.id),
    ['h1', 'h2'],
    '样式清单应覆盖所有节点样式块',
  );
  // 节点不存在时不换 DOM，只让 iframe 清样式。
  assert.equal(result.patchCount, 2);
  assert.equal(result.waiting, true);
  assert.equal(result.complete, true);
  assert.deepEqual(result.parallel.map(p => p.id), ['h2','h1']);
  assert.ok(result.parallel[0].revision > result.parallel[1].revision);
  assert.equal(result.parallel[0].model, undefined);
  assert.deepEqual(result.parallel[1].model, { root: [] });
  assert.deepEqual(result.parallel[1].styles.map(s => s.id), ['h1']);
  assert.equal(result.parallel[1].fullStyles, false);
  assert.equal(result.pendingAfterStale, result.current);
  assert.deepEqual(result.afterReload.map(p => p.id), ['h2']);
  assert.equal(result.countAfterGesture, 5);
  assert.equal(result.pendingAfterGesture, undefined);
  assert.equal(result.removedFlag, true);
  assert.equal(result.removedStyles.length, 2);
  assert.equal(result.pendingFresh, true);
  assert.equal(result.fallbacks, 1);
  assert.equal(result.refreshes, 1, '只有当前节点和整页编译都失败才需要重载');
  assert.equal(result.finished, true);
  assert.equal(result.needsFull, true);
  assert.deepEqual(result.diagnostics, [['h1', '节点编译失败', '页面编译失败']]);
});
