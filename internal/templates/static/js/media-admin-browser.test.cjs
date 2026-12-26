const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');

// 媒体库脚本的属主就在本目录；公共基座在 pkg/view/ui。
const APP_SRC = __dirname;
const UI_CSS = path.join(__dirname, '../../../../pkg/view/ui/assets/css/ui.css');
const PUPPETEER_MODULE = process.env.GOWP_PUPPETEER_MODULE
    || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core');
const CHROME = process.env.GOWP_CHROME || '/usr/bin/google-chrome';

let puppeteer = null;
try {
    puppeteer = require(PUPPETEER_MODULE);
} catch (e) {
    puppeteer = null;
}
const skipReason = !puppeteer
    ? `缺少 puppeteer 模块（${PUPPETEER_MODULE}）`
    : (!fs.existsSync(CHROME) ? `缺少 Chrome（${CHROME}）` : false);

// 真实 Network 观察 loading="lazy"：请求数、滚动后加载与无图时占位尺寸
// 都不是 DOM 桩能证明的（懒加载由浏览器决定何时取图）。
test('媒体缩略图：非首屏原生懒加载、滚动后可见、无图不塌', { skip: skipReason }, async t => {
    const TOTAL = 200;
    const state = { imageRequests: [], broken: new Set(['9']) };
    const items = Array.from({ length: TOTAL }, (_, i) => ({
        id: String(i + 1),
        file_name: `photo-${i + 1}.jpg`,
        file_type: 'image',
        mime_type: 'image/jpeg',
        url: `/img/${i + 1}.png`,
        storage_type: 'local',
        file_size: 1024,
        create_time: '2026-11-18T10:00:00Z',
        category_id: 0,
        extra_info: '{}',
    }));

    // 1x1 透明 PNG（失败路由把 ID 记下来，用于「无图不塌」的对照）。
    const PNG = Buffer.from(
        'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
        'base64');

    function mediaPage() {
        return `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<link rel="stylesheet" href="/static/css/ui.css">
<link rel="stylesheet" href="/static/css/media-lib.css">
</head><body>
<div class="media-lib" id="media-lib" data-page="1" data-type="all" data-category="0">
  <aside class="media-tree-panel">
    <div class="media-tree-head"><strong>分类</strong>
      <button type="button" id="ml-category-add">＋ 新建</button></div>
    <input type="search" class="form-input" id="ml-tree-search">
    <div class="media-tree" id="ml-tree"><div class="media-tree-node is-root" data-id="0">
      <span class="media-tree-label" data-id="0">全部</span><span class="media-tree-count" id="ml-count-all"></span>
    </div></div>
  </aside>
  <section class="media-main card list-card">
    <div class="filter-bar"><div class="filter-field"><label for="ml-search">文件名</label>
      <input type="search" class="form-input media-search" id="ml-search"></div></div>
    <header class="card-header list-card-head">
      <h1 class="card-title">媒体库</h1>
      <div class="list-card-actions">
        <button type="button" class="btn btn-primary" id="ml-upload-btn">上传文件</button>
        <div class="media-view-toggle" data-list-custom-view>
          <button type="button" class="is-active" id="ml-view-grid" aria-pressed="true">▦</button>
          <button type="button" id="ml-view-list" aria-pressed="false">☰</button>
        </div>
      </div>
    </header>
    <div class="bulk-bar" id="ml-bulk-bar" hidden>
      <span class="bulk-count" id="ml-bulk-count" role="status">已选 0 项</span>
      <button type="button" class="btn btn-secondary btn-sm" id="ml-batch-download">批量下载</button>
      <button type="button" class="btn btn-danger btn-sm" id="ml-batch-delete">批量删除</button>
    </div>
    <div class="media-grid-select"><label><input type="checkbox" id="ml-check-all-grid"> 全选当前页</label></div>
    <div class="media-grid" id="ml-grid"></div>
    <div class="media-table-wrap table-wrap table-scroll" id="ml-table" hidden tabindex="0" role="region">
      <table class="data-table"><thead><tr><th class="col-check"><input type="checkbox" id="ml-check-all-table"></th>
      <th>文件</th><th>分类</th><th>类型</th><th>大小</th><th>上传时间</th><th class="col-actions">操作</th></tr></thead>
      <tbody id="ml-table-body"></tbody></table>
    </div>
    <p class="media-empty" id="ml-empty" hidden>还没有文件</p>
    <nav class="pagination" id="ml-pager" hidden>
      <div class="pagination-info" id="ml-page-info"></div>
      <div class="pagination-pages">
        <button type="button" class="pagination-btn" id="ml-prev">上一页</button>
        <button type="button" class="pagination-btn" id="ml-next">下一页</button>
      </div>
    </nav>
  </section>
  <aside class="media-detail" id="ml-detail" hidden>
    <div class="media-detail-head"><strong>附件详情</strong>
      <button type="button" class="btn btn-icon" id="ml-detail-close" aria-label="关闭详情">×</button></div>
    <div class="media-detail-body" id="ml-detail-body"></div>
  </aside>
</div>
<dialog class="wb-modal" id="ml-upload-modal" data-modal><div class="wb-modal-inner">
  <header class="wb-modal-head"><strong>上传文件</strong></header>
  <div class="wb-modal-body"><div class="wb-media-drop" id="ml-drop" role="button" tabindex="0">拖拽文件到此处</div>
  <input type="file" id="ml-file-input" multiple hidden>
  <div class="media-upload-list" id="ml-upload-list"></div>
  <select id="ml-upload-category" class="form-select media-select"></select></div></div></dialog>
<dialog class="wb-modal" id="ml-cat-modal" data-modal><div class="wb-modal-inner">
  <header class="wb-modal-head"><strong id="ml-cat-title">新建分类</strong></header>
  <div class="wb-modal-body"><input type="hidden" id="ml-cat-id">
  <select id="ml-cat-parent" class="form-select media-select"></select>
  <input type="text" id="ml-cat-name" class="form-input media-select"></div>
  <footer class="wb-modal-foot"><button type="button" class="btn btn-primary" id="ml-cat-save">保存</button></footer></div></dialog>
<script src="/static/js/ui/admin-ui.bundle.min.js"></script>
<script src="/static/js/media-lib.js"></script>
<script src="/static/js/media-admin.js"></script>
</body></html>`;
    }

    const server = http.createServer((req, res) => {
        const url = new URL(req.url, 'http://localhost');
        if (url.pathname === '/') {
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end(mediaPage());
            return;
        }
        if (url.pathname === '/static/css/ui.css') {
            res.setHeader('Content-Type', 'text/css; charset=utf-8');
            res.end(fs.readFileSync(UI_CSS));
            return;
        }
        if (url.pathname === '/static/css/media-lib.css') {
            res.setHeader('Content-Type', 'text/css; charset=utf-8');
            res.end(fs.readFileSync(path.join(APP_SRC, '../css/media-lib.css')));
            return;
        }
        if (url.pathname === '/static/js/ui/admin-ui.bundle.min.js') {
            res.setHeader('Content-Type', 'text/javascript; charset=utf-8');
            res.end(fs.readFileSync(path.join(APP_SRC, 'ui/admin-ui.bundle.min.js')));
            return;
        }
        if (url.pathname === '/static/js/media-lib.js' || url.pathname === '/static/js/media-admin.js') {
            res.setHeader('Content-Type', 'text/javascript; charset=utf-8');
            res.end(fs.readFileSync(path.join(APP_SRC, path.basename(url.pathname))));
            return;
        }
        const img = url.pathname.match(/^\/img\/(\d+)\.png$/);
        if (img) {
            state.imageRequests.push(Number(img[1]));
            if (state.broken.has(img[1])) {
                res.statusCode = 404;
                res.end();
                return;
            }
            // 300ms 让「滚动前 / 滚动后」的请求差异可观察，避免全部预取。
            setTimeout(() => {
                res.setHeader('Content-Type', 'image/png');
                res.setHeader('Cache-Control', 'no-store');
                res.end(PNG);
            }, 300);
            return;
        }
        if (url.pathname === '/api/media/category/tree') {
            res.setHeader('Content-Type', 'application/json; charset=utf-8');
            res.end(JSON.stringify({ code: 200, message: 'ok', data: [] }));
            return;
        }
        if (url.pathname === '/api/media/list') {
            res.setHeader('Content-Type', 'application/json; charset=utf-8');
            // 大页专门验证滚动加载。与 media.ListResp 一致，网格和分页共用服务端分页事实。
            const pagination = {
                Page: 1, Limit: TOTAL, Total: TOTAL, Pages: 1,
                HasPagination: false, HasPrev: false, HasNext: false,
            };
            res.end(JSON.stringify({ code: 200, message: 'ok', data: {
                total: TOTAL, page: 1, limit: TOTAL, pagination, list: items,
            } }));
            return;
        }
        res.statusCode = 404;
        res.end();
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const origin = `http://127.0.0.1:${server.address().port}`;
    const browser = await puppeteer.launch({ executablePath: CHROME, headless: true,
        args: ['--no-sandbox', '--disable-gpu'] });
    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 375, height: 700 });
        await page.goto(origin, { waitUntil: 'networkidle0' });
        const grid = await page.$eval('#ml-grid', node => ({
            count: node.querySelectorAll('.media-card').length,
            message: node.textContent.slice(0, 120),
        }));
        assert.equal(grid.count, TOTAL, `媒体网格渲染失败：${grid.message}`);

        const first = await page.$eval('#ml-grid .media-card img', node => ({
            loading: node.getAttribute('loading'),
            alt: node.alt,
            src: new URL(node.src).pathname,
        }));
        assert.equal(first.loading, 'lazy', '非首屏网格缩略图必须用原生懒加载');
        assert.equal(first.alt, 'photo-1.jpg', '替代文本必须保留');
        assert.equal(first.src, '/img/1.png', 'URL 不得被懒加载改写');
        assert.equal(await page.$$eval('#ml-grid .media-card img[loading="lazy"]', nodes => nodes.length), TOTAL);

        // 占位尺寸由 aspect-ratio 给出：图片未加载时卡片已有高度。
        const thumbs = await page.$$eval('#ml-grid .media-card-thumb', nodes => nodes.slice(0, 3).map(node => {
            const rect = node.getBoundingClientRect();
            return { w: rect.width, h: rect.height };
        }));
        for (const box of thumbs) {
            assert.ok(box.h > 0 && box.w > 0, '无图时缩略框不能塌成 0');
            assert.ok(Math.abs(box.w / box.h - 4 / 3) < 0.05,
                `占位比例应为 4:3，实际 ${box.w}x${box.h}`);
        }

        // 滚动前只取首屏附近的图，滚动到底后其余才请求。
        const before = state.imageRequests.length;
        assert.ok(before < TOTAL, `滚动前不应请求全部 ${TOTAL} 张，实际 ${before}`);
        const firstCardHeight = await page.$eval('#ml-grid .media-card', node => node.getBoundingClientRect().height);
        await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
        await page.waitForFunction(() => {
            const imgs = Array.from(document.querySelectorAll('#ml-grid .media-card img'));
            const last = imgs[imgs.length - 1];
            return last && last.complete && last.naturalWidth > 0;
        }, { timeout: 5000 });
        assert.ok(state.imageRequests.length > before, '滚动后应继续加载后续缩略图');

        // 图片加载完成前后，卡片高度一致（比例占位，不是靠图撑开）。
        const afterHeight = await page.$eval('#ml-grid .media-card', node => node.getBoundingClientRect().height);
        assert.ok(Math.abs(afterHeight - firstCardHeight) < 1, `图片加载前后卡片高度应一致：${firstCardHeight} -> ${afterHeight}`);

        // 无图（404）时布局不塌：该卡片的缩略框仍保持 4:3 占位。
        const broken = await page.$$eval('#ml-grid .media-card', nodes => {
            const card = nodes[8];
            const thumb = card.querySelector('.media-card-thumb');
            const img = thumb.querySelector('img');
            const rect = thumb.getBoundingClientRect();
            return { loaded: img.complete && img.naturalWidth === 0, w: rect.width, h: rect.height };
        });
        assert.equal(broken.loaded, true, '第 9 张应加载失败');
        assert.ok(broken.h > 0 && Math.abs(broken.w / broken.h - 4 / 3) < 0.05,
            `无图卡片占位不能塌，实际 ${broken.w}x${broken.h}`);

        await page.close();
    } finally {
        await browser.close();
        await new Promise(resolve => server.close(resolve));
    }
});

const ids = [
  'ml-tree', 'ml-tree-search', 'ml-search', 'ml-grid', 'ml-table-body',
  'ml-table', 'ml-empty', 'ml-pager', 'ml-page-info', 'ml-prev', 'ml-next',
  'ml-view-grid', 'ml-view-list', 'ml-bulk-bar', 'ml-bulk-count',
  'ml-check-all-grid', 'ml-check-all-table', 'ml-batch-download', 'ml-batch-delete',
  'ml-upload-btn', 'ml-file-input', 'ml-drop', 'ml-upload-category',
  'ml-category-add', 'ml-cat-save', 'ml-detail', 'ml-detail-close',
];

test('媒体库：网格与表格共享选择，确认删除前复核选择', { skip: skipReason }, async () => {
  const script = fs.readFileSync(path.join(APP_SRC, 'media-admin.js'), 'utf8');
  const browser = await puppeteer.launch({
    executablePath: CHROME, headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
  try {
    const page = await browser.newPage();
    const html = ids.map((id) => {
      if (id === 'ml-table-body') return '<table class="media-table-wrap"><tbody id="ml-table-body"></tbody></table>';
      if (id === 'ml-grid') return '<div id="ml-grid"></div>';
      if (id === 'ml-check-all-grid' || id === 'ml-check-all-table') return `<input type="checkbox" id="${id}">`;
      if (id.startsWith('ml-view-') || id.startsWith('ml-batch-')) return `<button id="${id}">${id}</button>`;
      return `<div id="${id}"></div>`;
    }).join('');
    await page.setContent(`<div id="media-lib" data-can-bulk="1" data-can-delete="1"><div class="media-grid-select"></div>${html}</div>`);
    await page.setJavaScriptEnabled(true);
    await page.addScriptTag({ path: path.join(APP_SRC, 'media-lib.js') });
    await page.evaluate(() => {
      window.calls = [];
      window.listCount = 0;
      window.fetch = async (url, opts) => {
        const ok = data => Response.json({code: 200, message: 'ok', data});
        if (url === '/api/media/category/tree') return ok([]);
        if (url.startsWith('/api/media/list?')) {
          window.listCount++;
          return ok({list: [
            { id: '1', file_name: 'a.png', file_type: 'image', storage_type: 'local' },
            { id: '9007199254740993', file_name: 'b.png', file_type: 'image', storage_type: 'local' },
          ], total: 2, pagination: { Page: 1, Limit: 2, Total: 2, Pages: 1, HasPagination: false, HasPrev: false, HasNext: false }});
        }
        window.calls.push([url, opts.method, JSON.parse(opts.body)]);
        if (window.calls.length === 1) return Response.json({code: 409, message: '无法删除',
          data: {items: [{id: '9007199254740993', name: 'b.png', message: '附件仍被引用'}]}}, {status: 409});
        return ok(null);
      };
      window.WBUI = {
        ready: (fn) => fn(),
        pageToken: () => 'test-csrf',
        writeBase: { readJSON: r => r.json() },
        confirm: (message, callback) => { window.promptText = message; window.confirmAction = callback; },
        toast: (message) => { window.notice = message; },
        // notifyError 走模态 alert；mock 必须接住它 —— 否则回落到原生 window.alert，
        // headless 里原生对话框会永久阻塞页面事件循环，后续 evaluate 全部超时。
        alert: (message) => { window.alertShown = message; },
        busy: (button) => { button.disabled = true; return () => { button.disabled = false; }; },
      };
    });
    await page.addScriptTag({ content: script });
    await page.waitForFunction(() => document.querySelectorAll('#ml-grid .media-card').length === 2, { timeout: 3000 }).catch(async (err) => {
      throw new Error(`${err.message}; init=${await page.evaluate(() => window.__mediaInitError)}; ready=${await page.evaluate(() => document.readyState)}; cards=${await page.$eval('#ml-grid', (e) => e.innerHTML)}`);
    });

    await page.click('#ml-check-all-grid');
    assert.equal(await page.$eval('#ml-bulk-count', (e) => e.textContent), '已选 2 项');
    await page.click('#ml-view-list');
    await page.waitForFunction(() => document.querySelectorAll('#ml-table-body tr').length === 2);
    assert.equal(await page.$eval('#ml-check-all-table', (e) => e.checked), true);
    const listCount = await page.evaluate(() => window.listCount);
    await page.click('#ml-batch-delete');
    assert.match(await page.evaluate(() => window.promptText), /整批都不会删除/);
    await page.evaluate(() => window.confirmAction());
    await page.waitForFunction(() => window.alertShown);
    const batch = ['/api/media/delete', 'POST', {ids: ['1', '9007199254740993']}];
    assert.deepEqual(await page.evaluate(() => window.calls), [batch]);
    assert.match(await page.evaluate(() => window.alertShown), /b.png #9007199254740993 · 附件仍被引用/);
    assert.equal(await page.evaluate(() => window.listCount), listCount);
    assert.equal(await page.$eval('#ml-check-all-table', e => e.checked), true);
    await page.click('#ml-batch-delete');
    await page.evaluate(() => window.confirmAction());
    await page.waitForFunction(n => window.listCount === n + 1, {}, listCount);
    assert.deepEqual(await page.evaluate(() => window.calls), [batch, batch]);
    assert.equal(await page.$eval('#ml-bulk-bar', (e) => e.hidden), true);
    assert.equal(await page.evaluate(() => window.__mediaInitError || ''), '');
    await page.click('#ml-check-all-table');
    await page.click('#ml-batch-delete');
    await page.evaluate(() => document.getElementById('ml-check-all-table').click());
    await page.evaluate(() => window.confirmAction());
    assert.deepEqual(await page.evaluate(() => window.calls), [batch, batch]);
    await page.click('#ml-table-body tr:last-child .btn-danger');
    assert.match(await page.evaluate(() => window.promptText), /确定删除该文件/);
    await page.evaluate(() => window.confirmAction());
    await page.waitForFunction(n => window.listCount === n + 2, {}, listCount);
    assert.deepEqual(await page.evaluate(() => window.calls), [batch, batch,
      ['/api/media/delete', 'POST', {ids: ['9007199254740993']}]]);
    await page.click('#ml-table-body input[data-ml-check-item="1"]');
    assert.equal(await page.$eval('#ml-bulk-count', e => e.textContent), '已选 1 项');
    assert.equal(await page.$eval('#ml-check-all-table', e => e.indeterminate), true);
  } finally {
    await browser.close();
  }
});
