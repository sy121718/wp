const test = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');

const chromePath = process.env.GOWP_CHROME || '/usr/bin/google-chrome';
const puppeteerModule = process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core';
const puppeteer = require(puppeteerModule);

const repoRoot = path.resolve(__dirname, '../../../../..');
const adminJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/admin.js'), 'utf8');
const listJs = ['_util', 'table-labels', 'list-view', 'index'].map(name => fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui', name + '.js'), 'utf8')).join('\n');
const uiCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/ui.min.css'), 'utf8');
const themeCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/theme.min.css'), 'utf8');

function pageHtml({ withCheck = true, withActions = true, lang = 'zh' } = {}) {
    const labels = lang === 'en'
        ? { name: 'Product', status: 'Status', price: 'Price', stock: 'Stock', actions: 'Actions' }
        : { name: '商品', status: '状态', price: '价格', stock: '库存', actions: '操作' };
    return `<!doctype html><html><head><meta charset="utf-8">
<style>${themeCss}\n${uiCss}</style></head>
<body data-list-col-group="显示列" data-list-density-group="表格密度" data-list-density-comfort="舒适" data-list-density-compact="紧凑" data-list-col-reset="重置列设置" data-list-col-resize="调整列宽" data-list-filter-summary="已选条件" data-list-filter-clear-all="清空筛选" data-list-filter-remove="移除">
<div class="stack">
<section class="card filter-card"><div class="filter-bar">
  <form method="get" action="/admin/products" data-auto-filter id="flt">
    <input type="hidden" name="project" value="p-1">
    <input type="hidden" name="attrKey" value="color" data-filter-label="属性" data-filter-clear-pair='input[name="attrValue"]'>
    <input type="hidden" name="attrValue" value="red">
    <div class="filter-field"><label for="kw">关键词</label><input id="kw" name="keyword" value="杯子"></div>
    <div class="filter-field"><span class="filter-axis-label">状态</span><label><input type="checkbox" name="status" value="published" checked>已上架</label></div>
    <div class="filter-actions"><a data-filter-reset href="/admin/products?project=p-1">重置</a></div>
  </form>
</div></section>
<section class="card list-card">
  <header class="card-header list-card-head"><div class="list-card-actions">
    <div class="list-card-tools">
      <button type="button" class="list-tool-btn" data-list-view-toggle><span class="list-tool-label">卡片</span></button>
      <button type="button" class="list-tool-btn" data-list-columns-toggle>列</button>
      <button type="button" class="list-tool-btn" data-list-refresh>刷新</button>
    </div>
  </div></header>
  <div class="table-wrap table-scroll">
    <table class="data-table" data-list-key="products" data-selectable data-list-view-table>
      <thead><tr>
        ${withCheck ? '<th class="col-check"><input type="checkbox" data-check-all aria-label="全选"></th>' : ''}
        <th data-col-key="name">${labels.name}</th>
        <th data-col-key="status">${labels.status}</th>
        <th data-col-key="price">${labels.price}</th>
        <th data-col-key="stock">${labels.stock}</th>
        ${withActions ? `<th class="col-actions">${labels.actions}</th>` : ''}
      </tr></thead>
      <tbody>
        <tr>
          ${withCheck ? '<td class="col-check"><input type="checkbox" name="ids" value="1" data-check-item></td>' : ''}
          <td>陶瓷杯</td><td>已上架</td><td>99</td><td>12</td>
          ${withActions ? '<td class="col-actions"><a href="#1">编辑</a></td>' : ''}
        </tr>
        <tr>
          ${withCheck ? '<td class="col-check"><input type="checkbox" name="ids" value="2" data-check-item></td>' : ''}
          <td>玻璃杯</td><td>草稿</td><td>59</td><td>0</td>
          ${withActions ? '<td class="col-actions"><a href="#2">编辑</a></td>' : ''}
        </tr>
      </tbody>
    </table>
  </div>
</section>
<section class="card list-card" id="complex-card">
  <div class="table-wrap table-scroll">
    <table class="data-table" data-list-key="matrix" data-list-view-table>
      <thead><tr><th colspan="2">分组</th><th data-col-key="s">状态</th></tr></thead>
      <tbody><tr><td>A</td><td>B</td><td>OK</td></tr></tbody>
    </table>
  </div>
</section>
</div>
<script>${adminJs}</script><script>${listJs}</script>
</body></html>`;
}

test('Group A: 稳定列标识、权限/语言切换、列宽键盘/取消、密度、复位、存储不可用降级与筛选摘要', async () => {
    let currentHtml = pageHtml({ withCheck: true, withActions: true, lang: 'zh' });
    const server = http.createServer((req, res) => {
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(currentHtml);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const baseUrl = `http://127.0.0.1:${server.address().port}`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 1440, height: 900 });
        await page.goto(`${baseUrl}/admin/products`, { waitUntil: 'domcontentloaded' });

        // 预先注入旧版位置索引缓存，确认新版严格忽略数字索引。
        await page.evaluate(() => {
            localStorage.setItem('admin_list_columns:/admin/products|products', JSON.stringify([1, 2]));
            localStorage.setItem('admin_list_columns_v2:/admin/products|products', JSON.stringify([1, 2]));
        });
        await page.reload({ waitUntil: 'domcontentloaded' });

        // 1. 旧位置索引被忽略，所有业务列均可见；控制列与复杂表头无调整手柄。
        const initial = await page.evaluate(() => {
            const table = document.querySelector('table[data-list-key="products"]');
            const hiddenKeys = Array.from(table.querySelectorAll('thead th.is-col-hidden')).map(th => th.getAttribute('data-col-key'));
            const ctrlHandles = table.querySelectorAll('th.col-check .col-resize-handle, th.col-actions .col-resize-handle').length;
            const bizHandles = table.querySelectorAll('th[data-col-key] .col-resize-handle').length;
            const complexHandles = document.querySelectorAll('#complex-card .col-resize-handle').length;
            return { hiddenKeys, ctrlHandles, bizHandles, complexHandles };
        });
        assert.deepEqual(initial.hiddenKeys, []);
        assert.equal(initial.ctrlHandles, 0, '控制列不得挂列宽手柄');
        assert.equal(initial.bizHandles, 4, '4 个业务列应挂列宽手柄');
        assert.equal(initial.complexHandles, 0, '复杂合并表头不得挂列宽手柄');

        // 2. 隐藏 status 列，通过键盘调整 name 列宽，切换到紧凑密度。
        await page.click('[data-list-columns-toggle]');
        await page.click('[data-col-vis="status"]');
        await page.click('[data-table-density-opt="compact"]');
        await page.keyboard.press('Escape');

        const nameHandle = await page.$('[data-col-resize="name"]');
        await nameHandle.focus();
        await page.keyboard.press('ArrowRight');
        await page.keyboard.down('Shift');
        await page.keyboard.press('ArrowRight');
        await page.keyboard.up('Shift');

        const afterEdit = await page.evaluate(() => {
            const table = document.querySelector('table[data-list-key="products"]');
            return {
                statusHidden: table.querySelector('th[data-col-key="status"]').classList.contains('is-col-hidden'),
                statusCellHidden: table.querySelector('tbody tr td:nth-child(3)').classList.contains('is-col-hidden'),
                density: table.getAttribute('data-table-density'),
                nameWidth: parseInt(table.querySelector('th[data-col-key="name"]').style.width, 10),
                savedCols: JSON.parse(localStorage.getItem('admin_list_columns_v2:/admin/products|products') || '[]'),
            };
        });
        assert.equal(afterEdit.statusHidden, true);
        assert.equal(afterEdit.statusCellHidden, true);
        assert.equal(afterEdit.density, 'compact');
        assert.ok(afterEdit.nameWidth >= 72 && afterEdit.nameWidth <= 640);
        assert.deepEqual(afterEdit.savedCols, ['status']);

        // 3. 模拟权限变化（去除多选列与操作列）+ 语言切换（中文 → 英文），验证偏好无错位。
        currentHtml = pageHtml({ withCheck: false, withActions: false, lang: 'en' });
        await page.reload({ waitUntil: 'domcontentloaded' });
        const afterPermLang = await page.evaluate(() => {
            const table = document.querySelector('table[data-list-key="products"]');
            return {
                nameHidden: table.querySelector('th[data-col-key="name"]').classList.contains('is-col-hidden'),
                statusHidden: table.querySelector('th[data-col-key="status"]').classList.contains('is-col-hidden'),
                priceHidden: table.querySelector('th[data-col-key="price"]').classList.contains('is-col-hidden'),
                density: table.getAttribute('data-table-density'),
                nameWidth: parseInt(table.querySelector('th[data-col-key="name"]').style.width, 10),
            };
        });
        assert.equal(afterPermLang.nameHidden, false);
        assert.equal(afterPermLang.statusHidden, true, '权限与语言变化后隐藏列仍准确命中 status');
        assert.equal(afterPermLang.priceHidden, false);
        assert.equal(afterPermLang.density, 'compact');
        assert.equal(afterPermLang.nameWidth, afterEdit.nameWidth);

        // 4. 拖动列宽后按 Escape 取消，宽度恢复为拖动前数值。
        const box = await (await page.$('[data-col-resize="name"]')).boundingBox();
        await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
        await page.mouse.down();
        await page.mouse.move(box.x + 120, box.y + box.height / 2);
        await page.keyboard.press('Escape');
        await page.mouse.up();
        const afterCancelWidth = await page.evaluate(() =>
            parseInt(document.querySelector('table[data-list-key="products"] th[data-col-key="name"]').style.width, 10)
        );
        assert.equal(afterCancelWidth, afterEdit.nameWidth, 'Escape 取消拖动后应恢复拖动前宽度');

        // 5. Home 键复位单列宽度；一键复位清空隐藏、密度、宽度偏好。
        await (await page.$('[data-col-resize="name"]')).focus();
        await page.keyboard.press('Home');
        assert.equal(await page.evaluate(() =>
            document.querySelector('table[data-list-key="products"] th[data-col-key="name"]').style.width
        ), '');

        await page.click('[data-list-columns-toggle]');
        await page.click('[data-col-reset]');
        const afterReset = await page.evaluate(() => {
            const table = document.querySelector('table[data-list-key="products"]');
            return {
                hiddenCount: table.querySelectorAll('thead th.is-col-hidden').length,
                density: table.getAttribute('data-table-density'),
            };
        });
        assert.equal(afterReset.hiddenCount, 0);
        assert.equal(afterReset.density, null);

        // 6. 筛选摘要渲染 + 单项移除保留 project=p-1。
        const summaryInfo = await page.evaluate(() => {
            const chips = Array.from(document.querySelectorAll('.filter-chip')).map(el => el.textContent.replace('×', '').trim());
            const clearHref = document.querySelector('.filter-summary-clear')?.getAttribute('href') || '';
            return { chips, clearHref };
        });
        assert.ok(summaryInfo.chips.some(c => c.includes('杯子')));
        assert.ok(summaryInfo.chips.some(c => c.includes('已上架')));
        assert.ok(summaryInfo.chips.some(c => c.includes('color')));
        assert.ok(summaryInfo.clearHref.includes('project=p-1'), '清空链接必须保留 project 范围');

        // 拦截 form.submit 观察单项移除属性筛选时同时清 attrKey 和 attrValue 且保留 project。
        const removedAttr = await page.evaluate(() => {
            const form = document.getElementById('flt');
            let submitted = false;
            form.requestSubmit = () => { submitted = true; };
            const btn = Array.from(document.querySelectorAll('.filter-chip-remove')).find(b => b.getAttribute('aria-label').includes('color'));
            btn.click();
            return {
                submitted,
                attrKey: form.querySelector('[name="attrKey"]').value,
                attrValue: form.querySelector('[name="attrValue"]').value,
                project: form.querySelector('[name="project"]').value,
                keyword: form.querySelector('[name="keyword"]').value,
            };
        });
        assert.equal(removedAttr.submitted, true);
        assert.equal(removedAttr.attrKey, '');
        assert.equal(removedAttr.attrValue, '');
        assert.equal(removedAttr.project, 'p-1');
        assert.equal(removedAttr.keyword, '杯子');

        // 7. localStorage 不可用时本页仍可正常操作列显隐与密度。
        currentHtml = pageHtml({ withCheck: true, withActions: true, lang: 'zh' });
        const page2 = await browser.newPage();
        await page2.evaluateOnNewDocument(() => {
            Object.defineProperty(window, 'localStorage', {
                get() { throw new DOMException('blocked', 'SecurityError'); }
            });
        });
        await page2.goto(`${baseUrl}/admin/products`, { waitUntil: 'domcontentloaded' });
        await page2.click('[data-list-columns-toggle]');
        await page2.click('[data-col-vis="price"]');
        await page2.click('[data-table-density-opt="compact"]');
        const memFallback = await page2.evaluate(() => {
            const table = document.querySelector('table[data-list-key="products"]');
            return {
                priceHidden: table.querySelector('th[data-col-key="price"]').classList.contains('is-col-hidden'),
                density: table.getAttribute('data-table-density'),
            };
        });
        assert.equal(memFallback.priceHidden, true, '存储不可用时本页仍可隐藏列');
        assert.equal(memFallback.density, 'compact', '存储不可用时本页仍可切换密度');
    } finally {
        await browser.close();
        server.close();
    }
});

test('只读表格、动态列表和首次导出分开加载，退出卡片视图丢弃迟到页', async t => {
    const ui = path.join(repoRoot, 'pkg/view/ui/assets/js/ui');
    const scripts = [];
    const server = http.createServer((req, res) => {
        const url = new URL(req.url, 'http://localhost');
        if (/^\/static\/js\/ui\/(table-labels|list-view|list-export)\.js$/.test(url.pathname)) {
            const name = path.basename(url.pathname);
            scripts.push(name);
            res.writeHead(200, {'Content-Type': 'text/javascript'});
            return res.end(fs.readFileSync(path.join(ui, name)));
        }
        res.writeHead(200, {'Content-Type':'text/html; charset=utf-8'});
        res.end('<!doctype html><div data-table-labels-only><table class="data-table"><thead><tr><th>名称</th></tr></thead><tbody><tr><td>只读</td></tr></tbody></table></div>');
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    t.after(() => server.close());
    const browser = await puppeteer.launch({executablePath:chromePath, headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(4000);
    await page.setViewport({width:390,height:840});
    await page.goto('http://127.0.0.1:' + server.address().port);
    for (const file of ['_util', 'lazy-controls', 'index']) await page.addScriptTag({path:path.join(ui,file+'.js')});
    await page.waitForSelector('td[data-label="名称"]');
    assert.deepEqual(scripts, ['table-labels.js']);
    await page.evaluate(() => {
        window.fetch = (url, init) => new Promise(resolve => {
            window.signal = init.signal;
            window.deliver = () => resolve(new Response('<table class="data-table"><tbody><tr><td>迟到</td></tr></tbody></table>'));
        });
        document.body.insertAdjacentHTML('beforeend', `<section class="list-card">
           <template data-export-url="/export">
              <button type="button" class="list-tool-btn" data-list-export title="Export">Export</button>
              <button type="button" class="bulk-export-btn" data-list-export>Export</button>
             <dialog class="export-dialog"><form method="dialog">
               <input name="exportField" value="name" type="checkbox" checked>
               <button type="button" data-export-none>Clear</button><button type="submit">Export</button>
               <p data-export-err hidden>Select a field</p>
             </form></dialog>
           </template>
           <div data-bulk-bar hidden><button data-bulk-clear type="button">Clear</button></div>
           <table class="data-table"><tbody><tr><td>首页</td></tr></tbody></table>
           <nav class="pagination"><div class="pagination-pages"><a href="/next">下一页</a></div></nav></section>`);
    });
    await page.waitForSelector('[data-list-export]');
    assert.deepEqual(scripts, ['table-labels.js', 'list-view.js']);
    await page.evaluate(() => { WBUI.scan(document); WBUI.scan(document); });
    assert.equal((await page.$$('[data-bulk-bar] .bulk-export-btn[data-list-export] + [data-bulk-clear]')).length, 1);
    assert.equal((await page.$$('[data-list-export]')).length, 2);
    await page.click('.list-tool-btn[data-list-export]');
    await page.waitForSelector('dialog.export-dialog[open]');
    assert.equal(await page.$eval('.list-tool-btn[data-list-export]', el => el.title), 'Export');
    await page.click('[data-export-none]');
    await page.click('.export-dialog [type=submit]');
    await page.waitForSelector('[data-export-err]:not([hidden])');
    await page.keyboard.press('Escape');
    await page.waitForSelector('dialog[open]', {hidden:true});
    assert.deepEqual(scripts, ['table-labels.js', 'list-view.js', 'list-export.js']);
    await page.evaluate(() => {
        const toggle = document.querySelector('[data-list-view-toggle]');
        toggle.click();
        toggle.click();
        window.deliver();
    });
    assert.equal(await page.evaluate(() => window.signal.aborted), true);
    assert.equal(await page.$$eval('.list-card tbody tr', rows => rows.length), 1);
});

test('嵌套列表手机面板只预览真实总数，确认时提交一次并保留工程级联', async () => {
    const auto = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui/auto_filter.js'), 'utf8');
    const requests = [];
    const server = http.createServer((req, res) => {
        const url = new URL(req.url, 'http://localhost');
        if (url.pathname === '/items') requests.push(url.searchParams);
        res.writeHead(200, {'Content-Type': 'text/html; charset=utf-8'});
        res.end(`<!doctype html><style>${themeCss}\n${uiCss}</style>
        <main id="adminMainContent"><div class="stack">
          <div class="stack"><div class="filter-card"></div><div id="other">独立区域</div></div>
          <div class="stack"><section class="filter-card"><div class="filter-bar">
            <form action="/items" data-auto-filter data-filter-total="${url.searchParams.has('q') ? 9 : 47}" class="filter-fields" data-filter-scope="project" data-filter-dependent="siteId tag">
              <select name="project"><option>A</option><option>B</option></select>
              <input type="hidden" name="siteId" value="s1"><input type="hidden" name="tag" value="t1">
              <div data-wb-search data-debounce="40"><input type="search" name="q" aria-label="关键词"></div>
              <input disabled name="hiddenField" value="禁用">
              <select name="status" data-wb-search="auto" aria-label="状态">
                <option value="ready" selected>可用</option><option value="">全部</option>
              </select>
              <a data-filter-reset href="/items?project=A&siteId=s1">重置</a>
            </form></div></section>
            <section class="list-card"><div class="list-card-actions"></div><p id="result">${url.searchParams.has('q') ? '已刷新' : '初始'}</p></section>
          </div></div></main><script>${listJs + '\n' + auto}</script>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const browser = await puppeteer.launch({executablePath:chromePath, headless:true, args:['--no-sandbox']});
    try {
        const page = await browser.newPage();
        await page.setViewport({width:375,height:800});
        const href = 'http://127.0.0.1:' + server.address().port + '/items';
        await page.goto(href);
        await page.click('[data-mobile-filter-toggle]');
        await page.evaluate(() => { document.querySelector('#other').dataset.keep = '1'; });
        // 一次粘贴对应一次输入事件，不依赖三个按键能否在防抖时间内完成。
        await page.focus('[name=q]');
        await page.keyboard.sendCharacter('cup');
        await page.waitForFunction(() => document.querySelector('[data-mobile-filter-apply]')?.textContent === '查看 9 个结果', {timeout:4000});
        assert.equal(await page.$eval('#result', el => el.textContent), '初始');
        assert.equal(page.url(),href);
        assert.equal(await page.$eval('#other', el => el.dataset.keep), '1');
        assert.deepEqual(await page.$$eval('.filter-chip', els => els.map(el => el.firstChild.textContent)), ['关键词：cup','状态：可用']);
        await page.click('.filter-chip:last-of-type button');
        await Promise.all([page.waitForNavigation({timeout:4000}),page.click('[data-mobile-filter-apply]')]);
        assert.deepEqual(Object.fromEntries(requests.at(-1)), {project:'A',siteId:'s1',tag:'t1',q:'cup'});
        await page.click('[data-mobile-filter-toggle]');
        await page.select('[name=project]', 'B');
        await Promise.all([page.waitForNavigation({timeout:4000}),page.click('[data-mobile-filter-apply]')]);
        assert.deepEqual(Object.fromEntries(requests.at(-1)), {project:'B',status:'ready'});
        assert.equal(requests.length,4);
    } finally {
        await browser.close();
        server.close();
    }
});

test('手机快捷搜索局部刷新保留吸顶筛选栏、同步总数和价格链接', async () => {
    const auto = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui/auto_filter.js'), 'utf8');
    const server = http.createServer((req, res) => {
        const filtered = new URL(req.url, 'http://localhost').searchParams.get('q') === 'cup';
        res.writeHead(200, {'Content-Type': 'text/html; charset=utf-8'});
        res.end(`<!doctype html><style>${themeCss}\n${uiCss}</style><header style="height:68px">工具栏</header>
        <main id="adminMainContent" class="admin-content" style="height:520px">
          <div class="stack"><section class="card filter-card"><div class="filter-bar">
            <form action="/items" data-auto-filter class="filter-fields" data-filter-total="${filtered ? 0 : 11}">
              <div class="filter-field"><div data-wb-search data-debounce="30"><input class="form-input" type="search" name="q" aria-label="关键词"></div></div>
              <a data-price-toggle class="btn btn-sm" href="/items?sort=priceAsc${filtered ? '&q=cup' : ''}">价格 ↑</a>
            </form></div></section>
            <section class="list-card" style="min-height:1400px"><p id="result">${filtered ? '已刷新' : '初始'}</p></section>
          </div></main><script>${listJs + '\n' + auto}</script>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const browser = await puppeteer.launch({executablePath:chromePath, headless:true, args:['--no-sandbox']});
    try {
        const page = await browser.newPage();
        await page.setViewport({width:375,height:800});
        await page.goto('http://127.0.0.1:' + server.address().port + '/items');
        await page.focus('[name=q]');
        await page.keyboard.sendCharacter('cup');
        await page.waitForFunction(() => document.querySelector('#result')?.textContent === '已刷新', {timeout:4000});
        assert.equal(await page.evaluate(() => document.activeElement.name), 'q');
        assert.equal(await page.$eval('[data-price-toggle]', el => el.search), '?sort=priceAsc&q=cup');
        assert.equal(await page.$eval('.mobile-filter-count', el => el.textContent), '1');
        await page.$eval('#adminMainContent', el => { el.scrollTop = 360; });
        assert.ok(await page.$eval('#adminMainContent', el => el.scrollTop > 300 &&
            Math.abs(el.querySelector('.filter-card').getBoundingClientRect().top - el.getBoundingClientRect().top) < 1));
        await page.click('[data-mobile-filter-toggle]');
        assert.equal(await page.$eval('[data-mobile-filter-apply]', el => el.textContent), '查看 0 个结果');
    } finally {
        await browser.close();
        server.close();
    }
});

test('手机报表、独立范围与商品多选各占一行，展开和切回桌面保留原表单', async () => {
    const controls = ['primitives', 'select'].map(name =>
        fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui', name + '.js'), 'utf8')).join('\n');
    const select = (name, label) => `<div class="filter-field"><label for="${name}">${label}</label>
        <select name="${name}" id="${name}"><option value="a">访问统计测试工程 (default)</option><option value="b">另一选项</option></select></div>`;
    const multi = name => `<div class="filter-field"><label for="${name}">${name}</label>
        <div class="wbms wbms--filter" data-ui-multiselect data-placeholder="${name}">
            <button type="button" class="wbms-trigger" id="${name}"><span data-wbms-chips class="wbms-chips"></span><span class="wbs-caret"></span></button>
            <div class="wbms-panel" data-wbms-panel hidden><div class="wbms-list">
                <label class="wbms-option" data-wbms-option><input type="checkbox" name="${name}" value="1"><span class="wbms-option-label">启用</span></label>
            </div></div>
        </div></div>`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        const errors = [];
        page.on('pageerror', err => errors.push(err.message));
        await page.setViewport({ width: 320, height: 760 });
        await page.setContent(`<!doctype html><style>${themeCss}\n${uiCss}</style><div class="stack" style="margin:10px">
            <section class="card filter-card"><div class="filter-bar"><form class="filter-fields" data-auto-filter>
                ${select('project', 'Project')}${select('siteId', 'Site')}<a class="btn" href="/overview">Go to traffic overview</a>
            </form></div></section>
            <section class="card card-body"><form class="filter-fields"><div class="filter-field"><label>路径</label>
                <input type="search" name="path" class="form-input"></div><button type="submit">查看</button></form></section>
            <div class="action-row"><form class="page-context">${select('projectId', '工程')}</form>
                <form class="page-context">${select('site', '站点')}</form></div>
            <section class="card filter-card" id="goods"><div class="filter-bar"><form class="filter-fields" id="products">
                <a href="?sort=priceAsc" data-price-toggle class="btn btn-sm btn-ghost">价格 ↑</a>
                ${multi('status')}${multi('category')}${multi('brand')}
            </form></div></section>
        </div><script>${listJs}\n${controls}</script>`);
        await page.waitForSelector('#goods [data-mobile-filter-toggle]');
        assert.deepEqual(await page.$$eval('.mobile-filter-toolbar', rows => rows.map(row =>
            row.offsetHeight <= 52 && row.scrollWidth <= row.clientWidth && row.getBoundingClientRect().right <= innerWidth)), [true,true,true,true]);
        assert.deepEqual(await page.$$eval('.mobile-filter-shortcuts select', els =>
            els.map(el => [el.getAttribute('aria-label'),el.name])), [['Project',''],['Site',''],['工程',''],['站点','']]);
        assert.ok(await page.$eval('[name=path]', el => el.offsetWidth > 0));
        assert.deepEqual(await page.$$eval('.wbms-trigger', els => els.map(el => el.offsetWidth > 0)), [true,false,false]);
        const checkPopup = async selector => {
            await page.click(selector);
            await page.waitForFunction(() => {
                const pop = document.querySelector('.wbms-panel:popover-open');
                if (!pop) return false;
                const r = pop.getBoundingClientRect();
                return pop.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
            }, {timeout: 3000});
            await page.click('.wbms-panel:popover-open .wbms-option');
            await page.keyboard.press('Escape');
        };
        assert.ok(await page.$eval('#goods [data-price-toggle]', el => el.nextElementSibling.hasAttribute('data-mobile-filter-toggle') && el.offsetWidth > 0));
        await checkPopup('#status');
        assert.ok(await page.$eval('#status .wbms-chip-text', el => el.offsetWidth > 20 && el.textContent === '启用'));
        assert.ok(await page.$eval('#goods', el => el.offsetHeight <= 54));
        await page.setViewport({ width: 390, height: 760 });
        await page.waitForFunction(() => document.querySelector('#category').offsetWidth > 0, {timeout: 3000});
        await page.click('#goods [data-mobile-filter-toggle]');
        await checkPopup('.mobile-filter-body #brand');
        await page.setViewport({ width: 1100, height: 760 });
        await page.waitForFunction(() => !document.querySelector('.mobile-filter-toolbar'), {timeout: 3000});
        assert.deepEqual(await page.$eval('#goods #products', form => [...new FormData(form)]), [['status','1']]);
        assert.equal(await page.$eval('#products [data-price-toggle]', el => el.getAttribute('href')), '?sort=priceAsc');
        assert.equal(await page.$$eval('.action-row > form', forms => forms.length), 2);
        assert.deepEqual(errors, []);
    } finally {
        await browser.close();
    }
});
