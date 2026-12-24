// 发布历史「加载更多」的真实浏览器判据。
//
// 片段里的按钮必须自替换（data-read-target="this" + outerHTML）：如果按 beforeend 追加，
// 旧按钮会继续留在 DOM，下一次点击会把同一页再插一遍。这里用仓内原生请求基座跑真实
// Chrome，连续加载两页，锁定行序、按钮数量和请求次数。
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const puppeteer = require('/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');

function row(page) {
    return `<div class="ph-row" data-row data-page="${page}">
      <span class="ph-time">第 ${page} 页</span>
    </div>`;
}

function moreButton(page) {
    return `<button type="button" class="btn btn-sm load-more" data-next="${page}"
      data-read-src="/api/product/publish-attempts?project=p1&amp;productId=prod-1&amp;page=${page}"
      data-read-target="this" data-read-swap="outerHTML">加载更多</button>`;
}

function payload(page) {
    return row(page) + (page < 3 ? moreButton(page + 1) : '');
}

const hostHTML = `<div class="ph-box" id="ph-box-prod-1">
  ${row(1)}
  ${moreButton(2)}
</div>`;

function startServer() {
    const calls = [];
    const server = http.createServer((req, res) => {
        const url = new URL(req.url, 'http://localhost');
        if (url.pathname === '/') {
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end(`<!doctype html><html lang="zh-CN"><body>${hostHTML}
${['_util','primitives','request','tabs','read','index'].map(name => `<script>${fs.readFileSync(path.join(UI_SRC, name + '.js'), 'utf8')}</script>`).join('\n')}
</body></html>`);
            return;
        }
        if (url.pathname === '/api/product/publish-attempts') {
            const page = Number(url.searchParams.get('page'));
            calls.push({ page, url: req.url });
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end(payload(page));
            return;
        }
        res.statusCode = 404;
        res.end('not found');
    });
    return new Promise(resolve => {
        server.listen(0, '127.0.0.1', () => {
            resolve({ server, calls, origin: `http://127.0.0.1:${server.address().port}` });
        });
    });
}

async function snapshot(page) {
    return page.evaluate(() => ({
        pages: Array.from(document.querySelectorAll('[data-row]')).map(node => Number(node.dataset.page)),
        buttons: Array.from(document.querySelectorAll('.load-more')).map(node => Number(node.dataset.next)),
        boxConnected: document.getElementById('ph-box-prod-1')?.isConnected === true,
        duplicateIds: new Set(Array.from(document.querySelectorAll('[id]')).map(node => node.id)).size
            !== document.querySelectorAll('[id]').length,
    }));
}

test('加载更多自替换：连续两页不重复、旧按钮不残留', async () => {
    const { server, calls, origin } = await startServer();
    const browser = await puppeteer.launch({
        executablePath: '/usr/bin/google-chrome', headless: true,
        args: ['--no-sandbox', '--disable-gpu'],
    });
    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 1280, height: 900 });
        await page.goto(origin);
        assert.equal(await page.evaluate(() => typeof window.htmx), 'undefined');

        const initial = await snapshot(page);
        assert.deepEqual(initial.pages, [1]);
        assert.deepEqual(initial.buttons, [2], '初始只有一个指向第 2 页的按钮');

        await page.evaluate(() => {
            const button = document.querySelector('.load-more');
            button.click();
            button.click();
        });
        await page.waitForFunction(() => document.querySelectorAll('[data-row]').length === 2
            && document.querySelector('.load-more')?.dataset.next === '3', { timeout: 4000 });
        const second = await snapshot(page);
        assert.deepEqual(second.pages, [1, 2], '第二页只追加一次');
        assert.deepEqual(second.buttons, [3], '旧按钮必须被替换，不能留下两个按钮');
        assert.equal(second.boxConnected, true);
        assert.equal(second.duplicateIds, false);

        await page.click('.load-more');
        await page.waitForFunction(() => document.querySelectorAll('[data-row]').length === 3
            && !document.querySelector('.load-more'), { timeout: 4000 });
        const third = await snapshot(page);
        assert.deepEqual(third.pages, [1, 2, 3], '第三页只追加一次，行序保持');
        assert.deepEqual(third.buttons, [], '没有下一页时按钮消失');
        assert.equal(third.boxConnected, true);
        assert.equal(third.duplicateIds, false);

        assert.deepEqual(calls.map(call => call.page), [2, 3], '每次点击只发一次请求');
        await page.close();
    } finally {
        await browser.close();
        await new Promise(resolve => server.close(resolve));
    }
});
