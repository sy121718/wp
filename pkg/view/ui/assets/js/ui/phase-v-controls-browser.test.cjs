const test = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');

const chromePath = process.env.GOWP_CHROME || '/usr/bin/google-chrome';
const puppeteerModule = process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core';
const puppeteer = require(puppeteerModule);

const repoRoot = path.resolve(__dirname, '../../../../../..');
const bundleJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/admin-ui.bundle.min.js'), 'utf8');
const uiCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/ui.min.css'), 'utf8');
const themeCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/theme.min.css'), 'utf8');

const lazyAssets = {
    '/static/js/ui/table_sort.js': fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui/table_sort.js'), 'utf8'),
    '/static/js/ui/tree_select.js': fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui/tree_select.js'), 'utf8'),
    '/static/js/ui/sortable.js': fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui/sortable.js'), 'utf8'),
    '/static/js/ui/sse_timeline.js': fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui/sse_timeline.js'), 'utf8'),
};

function buildPageHtml() {
    return `<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}\n${uiCss}</style></head>
<body>
<!-- 1. 表格排序 -->
<div class="table-wrap">
  <table id="sort-tbl" class="data-table">
    <thead>
      <tr>
        <th class="col-check"><input type="checkbox" aria-label="全选"></th>
        <th scope="col" data-col-key="name" data-sort-type="text"><button type="button" class="btn btn-sm btn-ghost wb-sort-btn" data-wb-sort-btn id="sort-name"><span>商品</span><span class="wb-sort-icon" aria-hidden="true"></span></button></th>
        <th scope="col" data-col-key="price" data-sort-type="number" aria-sort="ascending"><button type="button" class="btn btn-sm btn-ghost wb-sort-btn" data-wb-sort-btn id="sort-price"><span>单价</span><span class="wb-sort-icon" aria-hidden="true"></span></button></th>
        <th scope="col" data-col-key="srv"><a class="btn btn-sm btn-ghost wb-sort-btn" href="#srv-sort" id="sort-srv"><span>服务端</span><span class="wb-sort-icon" aria-hidden="true"></span></a></th>
      </tr>
    </thead>
    <tbody>
      <tr data-row-id="r1"><td><input type="checkbox" name="ids" value="r1" checked></td><td>玻璃壶</td><td data-value="128">¥128.00</td><td>A</td></tr>
      <tr data-row-id="r2"><td><input type="checkbox" name="ids" value="r2"></td><td>白瓷杯</td><td data-value="59">¥59.00</td><td>B</td></tr>
      <tr data-row-id="r3"><td><input type="checkbox" name="ids" value="r3"></td><td>胡桃盘</td><td data-value="268">¥268.00</td><td>C</td></tr>
    </tbody>
  </table>
</div>

<!-- 2. TreeSelect & Cascader -->
<form id="tree-form">
  <label for="cat-tree">商品分类</label>
  <select id="cat-tree" name="cat" class="form-select" data-wb-tree-select="tree" data-placeholder="请选择分类">
    <option value="">请选择分类</option>
    <option value="home" data-parent="" data-label="家居">家居</option>
    <option value="tea" data-parent="home" data-label="茶具">　├ 茶具</option>
    <option value="cup" data-parent="tea" data-label="茶杯" selected>　　├ 茶杯</option>
    <option value="pot" data-parent="tea" data-label="茶壶">　　└ 茶壶</option>
  </select>

  <label for="reg-casc">仓库区域</label>
  <select id="reg-casc" name="region" class="form-select" data-wb-tree-select="cascader" data-placeholder="请选择区域">
    <option value="">请选择区域</option>
    <option value="east" data-parent="" data-label="华东">华东</option>
    <option value="zj" data-parent="east" data-label="浙江">　├ 浙江</option>
    <option value="hz" data-parent="zj" data-label="杭州">　　├ 杭州</option>
    <option value="nb" data-parent="zj" data-label="宁波">　　└ 宁波</option>
  </select>
</form>

<!-- 3. Sortable 无障碍拖拽与键盘重排 -->
<form id="sort-form">
  <div class="wb-sortable-wrap">
    <ul id="nav-sortable" class="wb-sortable" data-wb-sortable="vertical">
      <li class="wb-sortable-item" data-wb-sortable-item="n1" data-wb-item-label="首页"><button type="button" class="btn btn-sm btn-ghost wb-drag-handle" data-wb-drag-handle aria-pressed="false" aria-label="重排 首页">⋮⋮</button><input type="hidden" name="ord" value="n1"><div class="wb-sortable-body">首页</div></li>
      <li class="wb-sortable-item" data-wb-sortable-item="n2" data-wb-item-label="商品"><button type="button" class="btn btn-sm btn-ghost wb-drag-handle" data-wb-drag-handle aria-pressed="false" aria-label="重排 商品">⋮⋮</button><input type="hidden" name="ord" value="n2"><div class="wb-sortable-body">商品</div></li>
      <li class="wb-sortable-item" data-wb-sortable-item="n3" data-wb-item-label="关于"><button type="button" class="btn btn-sm btn-ghost wb-drag-handle" data-wb-drag-handle aria-pressed="false" aria-label="重排 关于">⋮⋮</button><input type="hidden" name="ord" value="n3"><div class="wb-sortable-body">关于</div></li>
    </ul>
    <p class="sr-only" role="status" data-wb-sortable-status id="sort-live"></p>
  </div>
</form>

<!-- 4. AI 工作台 SSE 结构化时间线 -->
<section id="ai-tl" class="wb-tl" data-sse-timeline="/api/mock-sse" data-tl-manual="1" data-tl-reset-on-replay="1" data-tl-state="idle">
  <header class="wb-tl-head">
    <div class="wb-tl-head-main">
      <strong class="wb-tl-title">AI 诊断</strong>
      <span class="badge badge-mute" data-tl-badge>就绪</span>
      <span class="wb-tl-meta" data-tl-meta></span>
    </div>
    <div class="wb-tl-actions">
      <button type="button" class="btn btn-sm btn-ghost" data-tl-stop hidden>中断</button>
      <button type="button" class="btn btn-sm btn-ghost" data-tl-reconnect>运行 / 重连</button>
    </div>
  </header>
  <ol class="wb-tl-list" data-tl-list></ol>
  <pre class="wb-tl-stream" data-tl-stream hidden></pre>
  <p class="sr-only" role="status" data-tl-status></p>
</section>

<script>${bundleJs}</script>
</body></html>`;
}

test('Phase V 四大新公共组件：表格排序、树形/级联选择器、无障碍拖拽重排、AI SSE 时间线', async () => {
    let sseHold = false;
    let openSseRes = null;
    const loadedLazy = new Set();

    const server = http.createServer((req, res) => {
        const u = new URL(req.url, 'http://127.0.0.1');
        if (lazyAssets[u.pathname]) {
            loadedLazy.add(u.pathname);
            res.writeHead(200, { 'Content-Type': 'application/javascript; charset=utf-8' });
            res.end(lazyAssets[u.pathname]);
            return;
        }
        if (u.pathname === '/api/mock-sse') {
            res.writeHead(200, {
                'Content-Type': 'text/event-stream; charset=utf-8',
                'Cache-Control': 'no-cache',
                'Connection': 'keep-alive',
            });
            const send = obj => res.write(`data: ${JSON.stringify(obj)}\n\n`);
            send({ type: 'step', id: 's1', title: '分析区块 <img src=x onerror=window.__xss=1>', status: 'running', meta: '10ms' });
            send({ type: 'tool', id: 't1', stepId: 's1', name: 'read_manifest', summary: '读取中', detail: '{"ok":true}' });
            send({ type: 'delta', stepId: 's1', text: '第一段流式输出\n' });
            if (sseHold) {
                openSseRes = res;
                return;
            }
            setTimeout(() => {
                send({ type: 'tool', id: 't1', stepId: 's1', summary: '命中 3 项' });
                send({ type: 'delta', stepId: 's1', text: '第二段完成' });
                send({ type: 'step', id: 's1', status: 'done', meta: '42ms' });
                send({ type: 'done', summary: '全部完成' });
                res.end();
            }, 60);
            return;
        }
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(buildPageHtml());
    });

    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const baseUrl = `http://127.0.0.1:${server.address().port}`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });

    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 1280, height: 900 });
        await page.goto(`${baseUrl}/`, { waitUntil: 'networkidle0' });

        // 验证四个按需模块均通过 WBUI.lazy 自动发现并加载。
        assert.equal(loadedLazy.has('/static/js/ui/table_sort.js'), true);
        assert.equal(loadedLazy.has('/static/js/ui/tree_select.js'), true);
        assert.equal(loadedLazy.has('/static/js/ui/sortable.js'), true);
        assert.equal(loadedLazy.has('/static/js/ui/sse_timeline.js'), true);

        // ── 1. 表格列头排序：数值 data-value 降序、唯一 aria-sort、行内勾选与焦点保持 ──
        await page.click('#sort-price');
        const sortDesc = await page.evaluate(() => {
            const rows = Array.from(document.querySelectorAll('#sort-tbl tbody tr')).map(r => r.dataset.rowId);
            const ariaCols = Array.from(document.querySelectorAll('#sort-tbl thead th[aria-sort]')).map(th => `${th.dataset.colKey}:${th.getAttribute('aria-sort')}`);
            const r1Checked = document.querySelector('#sort-tbl input[value="r1"]').checked;
            const status = document.querySelector('[data-wb-sort-status]')?.textContent || '';
            return { rows, ariaCols, r1Checked, focused: document.activeElement?.id, status };
        });
        assert.deepEqual(sortDesc.rows, ['r3', 'r1', 'r2'], '268 > 128 > 59 数值降序');
        assert.deepEqual(sortDesc.ariaCols, ['price:descending'], '仅当前激活列拥有 aria-sort');
        assert.equal(sortDesc.r1Checked, true, '原地重排必须保留行内已勾选状态');
        assert.equal(sortDesc.focused, 'sort-price', '排序后焦点保持在列头按钮');
        assert.equal(sortDesc.status.includes('3'), true);

        // 切换到文本列默认从 ascending 开始。
        await page.click('#sort-name');
        const sortNameAsc = await page.evaluate(() => ({
            ariaCols: Array.from(document.querySelectorAll('#sort-tbl thead th[aria-sort]')).map(th => `${th.dataset.colKey}:${th.getAttribute('aria-sort')}`),
        }));
        assert.deepEqual(sortNameAsc.ariaCols, ['name:ascending']);

        // ── 2. TreeSelect & Cascader：不被普通 select 重复包裹、路径展示、搜索直达与级联键盘跨列 ──
        const treeInit = await page.evaluate(() => ({
            wrapperCount: document.querySelectorAll('#tree-form .wbts').length,
            plainSelectLeaks: document.querySelectorAll('#tree-form .wbs:not(.wbts)').length,
            treeText: document.querySelector('#cat-tree').parentElement.querySelector('.wbts-value').textContent,
        }));
        assert.equal(treeInit.wrapperCount, 2);
        assert.equal(treeInit.plainSelectLeaks, 0, 'data-wb-tree-select 不得被普通 select.ts 重复包裹');
        assert.equal(treeInit.treeText, '家居 / 茶具 / 茶杯');

        // 打开 TreeSelect 并通过搜索词直达选中「茶壶」，再验证 form reset 还原为「茶杯」。
        await page.click('#cat-tree ~ .wbts-trigger');
        await page.waitForSelector('.wbts--tree.is-open .wbts-search');
        await page.type('.wbts--tree.is-open .wbts-search', '茶壶');
        await page.keyboard.press('Enter');
        assert.equal(await page.evaluate(() => document.getElementById('cat-tree').value), 'pot');
        await page.evaluate(() => document.getElementById('tree-form').reset());
        await new Promise(r => setTimeout(r, 30));
        assert.equal(await page.evaluate(() => document.querySelector('#cat-tree').parentElement.querySelector('.wbts-value').textContent), '家居 / 茶具 / 茶杯');

        // 打开 Cascader 并用键盘 ArrowRight 逐列展开选中「宁波」。
        await page.click('#reg-casc ~ .wbts-trigger');
        await page.waitForSelector('.wbts-columns');
        await page.keyboard.press('ArrowRight'); // 进入第 2 列（浙江）
        await page.keyboard.press('ArrowRight'); // 进入第 3 列（杭州）
        await page.keyboard.press('ArrowDown');  // 切换到宁波
        await page.keyboard.press('Enter');
        const cascPicked = await page.evaluate(() => ({
            val: document.getElementById('reg-casc').value,
            txt: document.querySelector('#reg-casc').parentElement.querySelector('.wbts-value').textContent,
        }));
        assert.equal(cascPicked.val, 'nb');
        assert.equal(cascPicked.txt, '华东 / 浙江 / 宁波');

        // ── 3. Sortable：键盘 Grab-Move-Drop、Esc 还原与指针拖拽落点线 ──
        await page.focus('#nav-sortable [data-wb-sortable-item="n1"] [data-wb-drag-handle]');
        await page.keyboard.press('Space'); // 拾起 n1
        assert.equal(await page.evaluate(() => document.querySelector('[data-wb-sortable-item="n1"] [data-wb-drag-handle]').getAttribute('aria-pressed')), 'true');
        await page.keyboard.press('ArrowDown'); // n1 移到第 2 位
        await page.keyboard.press('Space'); // 放下
        const orderAfterKbd = await page.evaluate(() => Array.from(new FormData(document.getElementById('sort-form')).getAll('ord')));
        assert.deepEqual(orderAfterKbd, ['n2', 'n1', 'n3'], '真实 DOM 重排后 FormData 顺序同步更新');

        // 再次拾起 n1 下移后按 Escape 取消，必须还原为 ['n2', 'n1', 'n3']。
        await page.keyboard.press('Space');
        await page.keyboard.press('ArrowDown');
        assert.deepEqual(await page.evaluate(() => Array.from(new FormData(document.getElementById('sort-form')).getAll('ord'))), ['n2', 'n3', 'n1']);
        await page.keyboard.press('Escape');
        assert.deepEqual(await page.evaluate(() => Array.from(new FormData(document.getElementById('sort-form')).getAll('ord'))), ['n2', 'n1', 'n3'], 'Esc 取消必须还原拾起前的 DOM 位置');

        // 指针拖拽：结束进行中的过渡动画后测量坐标，把末尾 n3 拖到首位 n2 上方。
        const dragBoxes = await page.evaluate(() => {
            document.querySelectorAll('#nav-sortable [data-wb-sortable-item]').forEach(el => {
                if (el.getAnimations) el.getAnimations().forEach(a => a.finish());
            });
            const h3 = document.querySelector('[data-wb-sortable-item="n3"] [data-wb-drag-handle]').getBoundingClientRect();
            const i2 = document.querySelector('[data-wb-sortable-item="n2"]').getBoundingClientRect();
            return {
                startX: h3.left + h3.width / 2,
                startY: h3.top + h3.height / 2,
                endX: h3.left + h3.width / 2,
                endY: i2.top + 2,
            };
        });
        await page.mouse.move(dragBoxes.startX, dragBoxes.startY);
        await page.mouse.down();
        await page.mouse.move(dragBoxes.endX, dragBoxes.endY, { steps: 4 });
        const midDrag = await page.evaluate(() => ({
            dropLineVisible: !document.querySelector('#nav-sortable .wb-drop-line').hidden,
            domOrderDuringDrag: Array.from(new FormData(document.getElementById('sort-form')).getAll('ord')),
        }));
        assert.equal(midDrag.dropLineVisible, true, '拖拽至新间隙时显示落点指示线');
        assert.deepEqual(midDrag.domOrderDuringDrag, ['n2', 'n1', 'n3'], '拖拽途中不抖动重排兄弟节点');
        await page.mouse.up();
        assert.deepEqual(await page.evaluate(() => Array.from(new FormData(document.getElementById('sort-form')).getAll('ord'))), ['n3', 'n2', 'n1'], '松手时一次性完成原子移动');

        // ── 4. AI SSE 结构化时间线：中断控制、重连完成、用户展开态保留与 XSS 免疫 ──
        sseHold = true;
        await page.click('#ai-tl [data-tl-reconnect]');
        await page.waitForSelector('#ai-tl [data-tl-tool="t1"]');
        // 用户手动展开工具调用 <details>
        await page.click('#ai-tl [data-tl-tool="t1"] summary');
        assert.equal(await page.evaluate(() => document.querySelector('#ai-tl [data-tl-tool="t1"]').open), true);
        // 点击中断
        await page.click('#ai-tl [data-tl-stop]');
        assert.equal(await page.evaluate(() => document.getElementById('ai-tl').getAttribute('data-tl-state')), 'stopped');
        if (openSseRes) { try { openSseRes.end(); } catch (_) {} openSseRes = null; }

        // 放开服务端流并点击重连（reset-on-replay=1），走完全流程。
        sseHold = false;
        await page.click('#ai-tl [data-tl-reconnect]');
        await page.waitForFunction(() => document.getElementById('ai-tl').getAttribute('data-tl-state') === 'done');
        const tlFinal = await page.evaluate(() => ({
            xss: Boolean(window.__xss),
            stepTitle: document.querySelector('#ai-tl [data-tl-step-title]').textContent,
            toolNote: document.querySelector('#ai-tl [data-tl-tool-summary]').textContent,
            output: document.querySelector('#ai-tl [data-tl-step-output]').textContent,
            meta: document.querySelector('#ai-tl [data-tl-meta]').textContent,
        }));
        assert.equal(tlFinal.xss, false, '帧文本必须纯 textContent 渲染，免疫 HTML/XSS 注入');
        assert.equal(tlFinal.stepTitle.includes('<img'), true);
        assert.equal(tlFinal.toolNote, '命中 3 项');
        assert.equal(tlFinal.output, '第一段流式输出\n第二段完成');
        assert.equal(tlFinal.meta, '全部完成');
    } finally {
        await browser.close();
        server.close();
    }
});
