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
const mediaFieldJs = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui/mediafield.js'), 'utf8');
const uiCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/ui.min.css'), 'utf8');
const themeCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/theme.min.css'), 'utf8');

function pageHtml() {
    return `<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}\n${uiCss}</style></head>
<body>
<form id="f">
  <div class="form-field">
    <label for="cat-sel">分类</label>
    <select id="cat-sel" name="categoryId" class="form-select" data-wb-search="always">
      <option value="1">陶瓷杯</option>
      <option value="2">玻璃杯</option>
      <option value="3">不锈钢杯</option>
      <option value="4">茶具套装</option>
    </select>
  </div>
  <div class="wbms" data-ui-multiselect data-wb-search="always" data-placeholder="请选择标签">
    <button type="button" class="wbms-trigger" aria-haspopup="listbox" aria-expanded="false">
      <span class="wbms-chips" data-wbms-chips></span>
    </button>
    <div class="wbms-panel" data-wbms-panel hidden>
      <div class="wbs-search-wrap"><input type="search" class="form-input wbs-search" data-wbms-search></div>
      <div class="wbms-list" role="listbox" aria-multiselectable="true">
        <label class="wbms-option" data-wbms-option><input type="checkbox" name="tagId" value="t1"><span class="wbms-option-label">新品</span></label>
        <label class="wbms-option" data-wbms-option><input type="checkbox" name="tagId" value="t2"><span class="wbms-option-label">热卖</span></label>
      </div>
      <div class="wbs-empty" data-wbms-empty hidden>无匹配</div>
    </div>
  </div>
  <div data-media-field id="mf">
    <input type="text" name="image" data-media-input value="/orig.png">
    <button type="button" data-media-pick id="pick-single">选择图片</button>
    <button type="button" data-media-clear id="clear-single">清除</button>
  </div>
  <button type="button" id="pick-multi">多选图片</button>
</form>
<script>${bundleJs}</script>
</body></html>`;
}

function listPayload(items) {
    return JSON.stringify({
        code: 200,
        message: 'ok',
        data: {
            list: items,
            pagination: { Total: items.length, Page: 1, Limit: 24, Pages: 1, PrevPage: 1, NextPage: 1, HasPrev: false, HasNext: false },
        },
    });
}

test('Group C: 搜索 select/multiselect IME 保护、媒体选择失败重试、过期请求丢弃、取消焦点恢复与多选摘要清空', async () => {
    let failNext = false;
    let slowResolve = null;
    let reqCount = 0;
    let mfLoaded = false;
    const server = http.createServer((req, res) => {
        const u = new URL(req.url, 'http://127.0.0.1');
        if (u.pathname === '/static/js/ui/mediafield.js') {
            mfLoaded = true;
            res.writeHead(200, { 'Content-Type': 'application/javascript; charset=utf-8' });
            res.end(mediaFieldJs);
            return;
        }
        if (u.pathname === '/api/media/category/tree') {
            res.writeHead(200, { 'Content-Type': 'application/json' });
            res.end(JSON.stringify({ code: 200, message: 'ok', data: [] }));
            return;
        }
        if (u.pathname === '/api/media/list') {
            reqCount++;
            const search = u.searchParams.get('search') || '';
            if (failNext) {
                failNext = false;
                res.writeHead(500, { 'Content-Type': 'application/json' });
                res.end(JSON.stringify({ code: 500, message: 'fail', data: null }));
                return;
            }
            if (search === 'slow') {
                slowResolve = () => {
                    res.writeHead(200, { 'Content-Type': 'application/json' });
                    res.end(listPayload([{ id: '9', url: '/slow.png', file_name: 'slow.png', file_size: 100, mime_type: 'image/png', extra_info: '' }]));
                };
                return;
            }
            if (search === 'empty') {
                res.writeHead(200, { 'Content-Type': 'application/json' });
                res.end(listPayload([]));
                return;
            }
            res.writeHead(200, { 'Content-Type': 'application/json' });
            res.end(listPayload([
                { id: '1', url: '/cup.png', file_name: 'cup.png', file_size: 1200, mime_type: 'image/png', extra_info: '' },
                { id: '2', url: '/tea.png', file_name: 'tea.png', file_size: 2400, mime_type: 'image/png', extra_info: '' },
            ]));
            return;
        }
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(pageHtml());
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const url = `http://127.0.0.1:${server.address().port}/`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        await page.goto(url, { waitUntil: 'domcontentloaded' });
        await new Promise(r => setTimeout(r, 300));
        assert.equal(mfLoaded, true, 'mediafield.js 应通过 WBUI.lazy 自动按需加载');

        // 1. 单选搜索型 select：IME 组合输入期间不筛选、Enter 不误选；提交后展示名与 ID 分离。
        await page.click('.wbs-trigger');
        const imeResult = await page.evaluate(() => {
            const s = document.querySelector('.wbs-search');
            s.dispatchEvent(new Event('compositionstart'));
            s.value = '玻璃';
            s.dispatchEvent(new Event('input', { bubbles: true }));
            const duringHidden = document.querySelectorAll('.wbs-option[hidden]').length;
            s.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', isComposing: true, bubbles: true }));
            const valDuring = document.getElementById('cat-sel').value;
            s.dispatchEvent(new Event('compositionend'));
            const afterVisible = Array.from(document.querySelectorAll('.wbs-option:not([hidden])')).map(el => el.textContent.trim());
            return { duringHidden, valDuring, afterVisible };
        });
        assert.equal(imeResult.duringHidden, 0, '组合输入期间不得过早过滤选项');
        assert.equal(imeResult.valDuring, '1', '组合输入期间 Enter 不得误选');
        assert.deepEqual(imeResult.afterVisible, ['玻璃杯']);

        await page.keyboard.press('Escape');
        assert.equal(await page.evaluate(() => document.activeElement.classList.contains('wbs-trigger')), true, 'Escape 应恢复焦点到触发器');

        // 2. 媒体选择单选模式：隐藏多选条，失败后展示重试按钮并可恢复。
        failNext = true;
        await page.click('#pick-single');
        await page.waitForSelector('[data-pick-retry]');
        assert.equal(await page.evaluate(() => document.querySelector('[data-pick-multi]').hidden), true, '单选模式应隐藏多选条');

        await page.click('[data-pick-retry]');
        await page.waitForSelector('[data-pick-url="/cup.png"]');

        // 3. 组合输入不提前发起搜索请求；空结果提示正确。
        const beforeImeReqs = reqCount;
        await page.evaluate(() => {
            const s = document.querySelector('[data-pick-search]');
            s.dispatchEvent(new Event('compositionstart'));
            s.value = 'shuibei';
            s.dispatchEvent(new Event('input', { bubbles: true }));
        });
        await new Promise(r => setTimeout(r, 320));
        assert.equal(reqCount, beforeImeReqs, '组合输入期间不得提前发搜索请求');

        await page.evaluate(() => {
            const s = document.querySelector('[data-pick-search]');
            s.value = 'empty';
            s.dispatchEvent(new Event('compositionend'));
        });
        await page.waitForFunction(() => document.querySelector('[data-pick-grid]').textContent.includes('没有匹配的媒体'));

        // 4. 切换查询中止/丢弃慢过期请求。
        await page.evaluate(() => {
            const s = document.querySelector('[data-pick-search]');
            s.value = 'slow';
            s.dispatchEvent(new Event('input', { bubbles: true }));
        });
        await new Promise(r => setTimeout(r, 320));
        await page.evaluate(() => {
            const s = document.querySelector('[data-pick-search]');
            s.value = 'cup';
            s.dispatchEvent(new Event('input', { bubbles: true }));
        });
        await page.waitForSelector('[data-pick-url="/cup.png"]');
        if (slowResolve) {
            try { slowResolve(); } catch (_) {}
        }
        await new Promise(r => setTimeout(r, 120));
        assert.equal(await page.evaluate(() => !!document.querySelector('[data-pick-url="/slow.png"]')), false, '过期请求结果不得覆盖最新结果');

        // 5. Escape 取消弹窗，保留原值并恢复焦点到打开按钮。
        await page.keyboard.press('Escape');
        const cancelState = await page.evaluate(() => ({
            hidden: document.querySelector('.media-pick-mask').hidden,
            val: document.querySelector('[data-media-input]').value,
            focused: document.activeElement.id,
        }));
        assert.equal(cancelState.hidden, true);
        assert.equal(cancelState.val, '/orig.png', '取消不得改动原字段值');
        assert.equal(cancelState.focused, 'pick-single', '取消应恢复焦点到打开按钮');

        // 6. 多选模式：显示计数、清空按钮生效、确定禁用/启用正确。
        await page.evaluate(() => {
            window.WBUI.openMediaPickerMulti(() => {}, { fileType: 'image' });
        });
        await page.waitForSelector('[data-pick-url="/cup.png"]');
        await page.click('[data-pick-url="/cup.png"]');
        await page.click('[data-pick-url="/tea.png"]');
        assert.equal(await page.evaluate(() => document.querySelector('[data-pick-count]').textContent), '2');
        assert.equal(await page.evaluate(() => document.querySelector('[data-pick-confirm]').disabled), false);
        await page.evaluate(() => document.querySelector('[data-pick-clear]').click());
        assert.equal(await page.evaluate(() => document.querySelector('[data-pick-count]').textContent), '0');
        assert.equal(await page.evaluate(() => document.querySelector('[data-pick-confirm]').disabled), true);
    } finally {
        await browser.close();
        server.close();
    }
});
