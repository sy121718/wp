// 只在脚本创建的独立桌面中发送系统按键，浏览器请求限制在本地渲染样本。
const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(
    process.env.GOWP_PUPPETEER_MODULE ||
        require.resolve('puppeteer-core', {
            paths: [process.cwd(), path.join(require('node:os').homedir(), '.dsh/profiles/desktop')],
        }),
);
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const root = process.env.GOWP_DESKTOP_FIXTURES;
const x = (...args) => execFileSync('xdotool', args);
const origin = 'http://127.0.0.1:19248';
const assets = ['pkg/view/ui/assets', 'pkg/builder/editor/assets', 'internal/templates/static'];
async function run() {
    assert.ok(process.env.GOWP_TEST_DISPLAY && process.env.DISPLAY === process.env.GOWP_TEST_DISPLAY);
    const width = Number(process.env.GOWP_DESKTOP_WIDTH || 1500);
    assert.ok(Number.isInteger(width) && width >= 800 && width <= 1560 && width % 2 === 0);
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: false,
        defaultViewport: null,
        args: [
            '--ozone-platform=x11',
            `--window-size=${width},990`,
            '--no-first-run',
            '--disable-background-networking',
        ],
    });
    try {
        const page = await browser.newPage();
        await page.setRequestInterception(true);
        let current;
        const queries = [];
        const missing = new Set();
        page.on('request', (req) => {
            const url = new URL(req.url());
            if (url.origin !== origin) return req.abort();
            if (url.pathname.startsWith('/static/')) {
                const name = url.pathname.slice(8);
                const target = assets
                    .map((dir) => path.join(dir, name))
                    .find((file) => fs.existsSync(file) && fs.statSync(file).isFile());
                if (target)
                    return req.respond({
                        contentType: name.endsWith('.css')
                            ? 'text/css'
                            : name.endsWith('.js')
                              ? 'text/javascript'
                              : 'application/octet-stream',
                        body: fs.readFileSync(target),
                    });
                missing.add(name);
            }
            if (url.pathname === '/admin/comments') queries.push(url.searchParams.get('keyword'));
            if (url.pathname === '/admin/comments' || url.pathname === '/sample') {
                return req.respond({ contentType: 'text/html; charset=utf-8', body: current });
            }
            return req.respond({ status: 204 });
        });
        async function load(file) {
            current = fs.readFileSync(path.join(root, file));
            await page.goto(origin + '/sample', { waitUntil: 'load', timeout: 10000 });
            await page.evaluate(
                () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))),
            );
        }
        const comments = 'admin/comment/comments.html/allow.html';
        await load(comments);
        await page.bringToFront();
        const size = () => page.evaluate(() => [innerWidth, devicePixelRatio, visualViewport.scale]);
        const before = await size();
        assert.equal(before[0], width);
        x('key', '--delay', '75', ...Array(5).fill('ctrl+plus'));
        await wait(400);
        const after = await size();
        console.log('原生缩放', before, after);
        assert.deepEqual(after, [before[0] / 2, before[1] * 2, 1]);
        // 用台账核对范围，防止某页丢失 doctype 后被两边同时跳过。
        const docs = fs
            .readFileSync('docs/ui-business-migration/当前模板.tsv', 'utf8')
            .trim()
            .split('\n')
            .map((line) => line.split('\t'))
            .filter(([, kind]) => kind === '整页')
            .map(([name]) => name.replace(/^internal\/templates\//, ''));
        docs.push('admin/layout.html', 'admin/errors/page.html');
        const pages = docs.flatMap((doc) => ['allow.html', 'deny.html'].map((name) => doc + '/' + name)).sort();
        assert.deepEqual(
            fs
                .readdirSync(root, { recursive: true })
                .filter((f) => f.endsWith('.html'))
                .filter((f) => fs.statSync(path.join(root, f)).isFile())
                .sort(),
            pages,
        );
        const bad = [];
        for (const file of pages) {
            await load(file);
            const result = await page.evaluate(() => [
                innerWidth,
                devicePixelRatio,
                document.documentElement.scrollWidth,
                document.styleSheets.length,
            ]);
            if (result[0] !== after[0] || result[1] !== after[1] || result[2] > result[0] + 1 || !result[3]) {
                console.log(file, result);
                bad.push(file);
            }
        }
        console.log('文档', pages.length, '异常', bad.length, '缺失资产', Array.from(missing).slice(0, 8));
        assert.equal(missing.size, 0);
        await load(comments);
        const field = '#cm-f-keyword';
        // 组字和放弃输入都等待超过模板声明的防抖时间，避免漏检迟到的请求。
        const debounce = await page.$eval(field, (e) => Number(e.closest('[data-wb-search]').dataset.debounce));
        assert.ok(debounce > 0);
        if (!(await page.$eval(field, (e) => e.offsetWidth > 0))) await page.click('[data-mobile-filter-toggle]');
        await wait(300);
        await page.click(field);
        await page.evaluate((sel) => {
            window.events = [];
            for (const name of ['compositionstart', 'compositionend', 'compositionupdate'])
                document
                    .querySelector(sel)
                    .addEventListener(name, (e) => window.events.push([name, e.data, e.isTrusted]));
        }, field);
        x('key', 'ctrl+space');
        await wait(200);
        x('type', '--delay', '65', 'nihao');
        await wait(debounce + 300);
        assert.deepEqual(queries, []);
        assert.ok(
            await page.evaluate(() => events.some(([type, , trusted]) => type === 'compositionupdate' && trusted)),
        );
        x('key', 'Escape');
        await wait(debounce + 200);
        assert.deepEqual(queries, []);
        assert.equal(await page.$eval(field, (e) => e.value), '');
        await page.click(field);
        x('type', '--delay', '65', 'zhongguo');
        await wait(debounce + 300);
        console.log('组字', await page.evaluate(() => events.slice(-2)), queries);
        assert.equal(queries.length, 0);
        x('key', 'space');
        await wait(debounce + 600);
        console.log('上屏', await page.evaluate(() => events.slice(-2)), queries);
        assert.deepEqual(queries, ['中国']);
        assert.ok(
            await page.evaluate(() => events.some(([type, data]) => type === 'compositionend' && data === '中国')),
        );
        assert.equal(await page.$eval(field, (e) => e.value), '中国');
        assert.equal(bad.length, 0);
    } finally {
        await browser.close();
    }
}
run().catch((err) => {
    console.error(err);
    process.exitCode = 1;
});
