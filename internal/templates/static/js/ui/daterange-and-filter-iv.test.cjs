const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const UI_DIR = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');

test('C 组：UTC 正负时区下日历日期零偏移、月末与闰日正确', () => {
    const script = `
        const fs = require('node:fs');
        const vm = require('node:vm');
        const path = require('node:path');
        const dir = ${JSON.stringify(UI_DIR)};
        const s = { console, Intl, Date, WeakMap, Event: function(){} };
        s.window = s;
        s.document = { addEventListener(){}, documentElement: { getAttribute: () => 'zh-CN' } };
        vm.createContext(s);
        vm.runInContext(fs.readFileSync(path.join(dir, '_util.js'), 'utf8'), s);
        vm.runInContext(fs.readFileSync(path.join(dir, 'daterange.js'), 'utf8'), s);
        const r = s.WBUI.daterange.rangeOf;
        console.log(JSON.stringify({
            tz: process.env.TZ,
            leapLastMonth: Array.from(r('lastMonth', { y: 2024, m: 3, d: 31 })),
            commonLastMonth: Array.from(r('lastMonth', { y: 2026, m: 3, d: 31 })),
            leapHalfYear: Array.from(r('halfYear', { y: 2024, m: 8, d: 31 })),
            today: Array.from(r('today', { y: 2026, m: 12, d: 31 })),
            yesterday: Array.from(r('yesterday', { y: 2026, m: 1, d: 1 }))
        }));
    `;
    for (const tz of ['Pacific/Kiritimati', 'America/Los_Angeles']) {
        const out = JSON.parse(execFileSync(process.execPath, ['-e', script], {
            env: { ...process.env, TZ: tz },
            encoding: 'utf8'
        }).trim());
        assert.deepEqual(out.leapLastMonth, ['2024-02-01', '2024-02-29'], tz);
        assert.deepEqual(out.commonLastMonth, ['2026-02-01', '2026-02-28'], tz);
        assert.deepEqual(out.leapHalfYear, ['2024-02-29', '2024-08-31'], tz);
        assert.deepEqual(out.today, ['2026-12-31', '2026-12-31'], tz);
        assert.deepEqual(out.yesterday, ['2025-12-31', '2025-12-31'], tz);
    }
});

test('C 组：非法日期顺序明确提示并保留输入、多语言切换更新日历标签、双实例隔离、auto_filter 旧响应不覆盖新结果', async () => {
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true,
        args: ['--no-sandbox']
    });
    try {
        const page = await browser.newPage();
        await page.setContent(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"></head><body>
            <main id="adminMainContent">
                <div class="stack">
                    <div class="filter-card">
                        <form id="flt" data-auto-filter action="/items">
                            <div data-wb-search data-debounce="10">
                                <input id="q" type="search" name="q" value="">
                                <button type="button" data-wb-search-clear hidden>×</button>
                            </div>
                            <div id="dr1" data-wb-daterange data-wb-placeholder="区间一" data-wb-sep="至" data-wb-clear="清除" data-wb-invalid-msg="开始日期不能晚于结束日期">
                                <label for="d1f">起</label><input id="d1f" type="date" name="from" value="2026-05-20">
                                <input id="d1t" type="date" name="to" value="2026-05-10">
                                <div class="wbd-presets" data-wb-presets hidden><button type="button" data-preset="today">今天</button></div>
                            </div>
                            <div id="dr2" data-wb-daterange data-wb-placeholder="区间二" data-wb-sep="至" data-wb-clear="清除">
                                <label for="d2f">另一区间</label><input id="d2f" type="date" name="other_from" value="2024-02-29">
                                <input id="d2t" type="date" name="other_to" value="2024-02-29">
                            </div>
                        </form>
                    </div>
                    <div id="result-box">initial</div>
                </div>
            </main>
        </body></html>`);

        for (const f of ['_util.js', 'daterange.js', 'auto_filter.js']) {
            await page.addScriptTag({ path: path.join(UI_DIR, f) });
        }

        const res = await page.evaluate(async () => {
            WBUI.scan(document);
            const dr1 = document.getElementById('dr1');
            const dr2 = document.getElementById('dr2');
            const d1f = document.getElementById('d1f');
            const d1t = document.getElementById('d1t');
            const d2f = document.getElementById('d2f');
            const d2t = document.getElementById('d2t');

            // 1. 触发非法顺序 reload：保留原输入，明确提示并标记 aria-invalid。
            d1f.dispatchEvent(new Event('change', { bubbles: true }));
            const err1 = dr1.querySelector('[data-wbd-error]');
            const invalidShown = dr1.getAttribute('data-wbd-invalid') === '1'
                && dr1.querySelector('.wbd-trigger').getAttribute('aria-invalid') === 'true'
                && err1 && !err1.hidden && err1.textContent.includes('开始日期不能晚于结束日期')
                && d1f.value === '2026-05-20' && d1t.value === '2026-05-10';

            // 2. 双实例隔离：dr2 正常且为闰日。
            const dr2Healthy = dr2.getAttribute('data-wbd-invalid') === null
                && d2f.value === '2024-02-29' && d2t.value === '2024-02-29';

            // 3. 修复顺序后错误消失。
            d1t.value = '2026-05-25';
            d1t.dispatchEvent(new Event('change', { bubbles: true }));
            const invalidCleared = dr1.getAttribute('data-wbd-invalid') === null
                && dr1.querySelector('.wbd-trigger').getAttribute('aria-invalid') === null
                && err1.hidden;

            // 4. 多语言动态切换：zh-CN → en-US，月标题缓存按 locale 隔离。
            const dr1Trigger = dr1.querySelector('.wbd-trigger');
            dr1Trigger.click();
            const zhMonth = dr1.querySelector('.wbd-month').getAttribute('aria-label');
            document.documentElement.setAttribute('lang', 'en-US');
            dr1Trigger.click();
            dr1Trigger.click();
            const enMonth = dr1.querySelector('.wbd-month').getAttribute('aria-label');
            dr1Trigger.click();

            // 5. auto_filter 旧响应不覆盖新结果（mock 故意忽略 AbortSignal）。
            const pending = [];
            window.fetch = (url) => new Promise(resolve => {
                pending.push({ url, resolve });
            });
            const q = document.getElementById('q');
            q.value = 'first';
            q.dispatchEvent(new Event('input', { bubbles: true }));
            await new Promise(r => setTimeout(r, 25));
            q.value = 'second';
            q.dispatchEvent(new Event('input', { bubbles: true }));
            await new Promise(r => setTimeout(r, 25));
            const reqCount = pending.length;

            const makeResp = (label) => ({
                ok: true,
                status: 200,
                text: async () => `<main id="adminMainContent"><div class="stack"><div class="filter-card"></div><div id="result-box">${label}</div></div></main>`
            });
            // 先让新请求回来，再让旧请求迟到回来。
            pending[1].resolve(makeResp('NEW'));
            await new Promise(r => setTimeout(r, 20));
            const afterNew = document.getElementById('result-box').textContent;
            pending[0].resolve(makeResp('STALE'));
            await new Promise(r => setTimeout(r, 20));
            const afterStale = document.getElementById('result-box').textContent;

            return { invalidShown, dr2Healthy, invalidCleared, zhMonth, enMonth, reqCount, afterNew, afterStale };
        });

        assert.equal(res.invalidShown, true);
        assert.equal(res.dr2Healthy, true);
        assert.equal(res.invalidCleared, true);
        assert.ok(res.zhMonth.includes('年'), 'zh month: ' + res.zhMonth);
        assert.ok(/May/i.test(res.enMonth), 'en month: ' + res.enMonth);
        assert.equal(res.reqCount, 2);
        assert.equal(res.afterNew, 'NEW');
        assert.equal(res.afterStale, 'NEW');
    } finally {
        await browser.close();
    }
});

test('搜索输入立即废弃旧响应，组字、改回原词、清空和回车各自按需提交', async () => {
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true, args: ['--no-sandbox']
    });
    try {
        const page = await browser.newPage();
        await page.setRequestInterception(true);
        const navigations = [];
        page.on('request', req => {
            if (req.isNavigationRequest()) navigations.push(req.url());
            return req.respond({ contentType: 'text/html', body: `<!doctype html><meta charset="utf-8">
                <main id="adminMainContent"><div class="stack"><div class="filter-card">
                <form data-auto-filter action="/items"><div data-wb-search data-debounce="80">
                <input type="search" name="q"><button type="button" data-wb-search-clear>清空</button>
                </div></form></div><div id="result">初始</div></div></main>` });
        });
        await page.goto('http://filter.test/items');
        for (const file of ['_util.js', 'auto_filter.js']) {
            await page.addScriptTag({ path: path.join(UI_DIR, file) });
        }
        await page.evaluate(() => {
            WBUI.scan(document);
            const q = document.querySelector('input');
            window.pending = [];
            // 故意忽略取消，让旧响应仍能完成，检查交换前的时序保护。
            window.fetch = (url, { signal }) => new Promise(resolve => {
                pending.push({ url, signal, finish(label) {
                    resolve({ ok: true, text: async () => '<main id="adminMainContent"><div class="stack"><div class="filter-card"></div><div id="result">' + label + '</div></div></main>' });
                } });
            });
            window.typeQuery = value => {
                q.value = value;
                q.dispatchEvent(new Event('input', { bubbles: true }));
            };
            typeQuery('咖啡');
        });
        const waitCount = n => page.waitForFunction(count => pending.length === count, { timeout: 2000 }, n);
        await waitCount(1);
        const before = await page.evaluate(async () => {
            typeQuery('咖啡豆');
            pending[0].finish('旧结果');
            await new Promise(resolve => setTimeout(resolve, 0));
            return [document.querySelector('#result').textContent, location.search, pending[0].signal.aborted];
        });
        assert.deepEqual(before, ['初始', '', true]);
        await page.evaluate(() => typeQuery('咖啡'));
        await waitCount(2);
        assert.equal(await page.evaluate(() => pending[1].url === pending[0].url), true);
        const composing = await page.evaluate(async () => {
            const q = document.querySelector('input');
            q.dispatchEvent(new CompositionEvent('compositionstart'));
            pending[1].finish('组字前');
            typeQuery('咖啡豆');
            await new Promise(resolve => setTimeout(resolve, 120));
            const state = [document.querySelector('#result').textContent, location.search, pending.length];
            q.dispatchEvent(new CompositionEvent('compositionend'));
            return state;
        });
        assert.deepEqual(composing, ['初始', '', 2]);
        await waitCount(3);
        await page.click('[data-wb-search-clear]');
        await waitCount(4);
        assert.equal(await page.evaluate(() => {
            pending[2].finish('清空前');
            pending[3].finish('全部');
            return pending[3].url;
        }), '/items');
        await page.waitForFunction(() => document.querySelector('#result').textContent === '全部' && !location.search);
        await page.evaluate(() => typeQuery('回车'));
        await Promise.all([page.waitForNavigation(), page.keyboard.press('Enter')]);
        assert.deepEqual(navigations, ['http://filter.test/items', 'http://filter.test/items?q=' + encodeURIComponent('回车')]);
    } finally {
        await browser.close();
    }
});

test('筛选卸载只取消所属请求，重挂和重开抽屉不复用旧响应', async () => {
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true, args: ['--no-sandbox']
    });
    try {
        const page = await browser.newPage();
        const errors = [];
        page.on('pageerror', error => errors.push(error.message));
        await page.setRequestInterception(true);
        const card = `<section><div class="filter-card"><form data-auto-filter action="/items">
            <div data-wb-search data-debounce="40"><input type="search" name="q"></div>
            <div data-ui-multiselect data-debounce="40"><input name="tag"></div>
            </form></div><output>初始</output></section>`;
        page.on('request', req => req.respond({ contentType: 'text/html', body: `<!doctype html>
            <meta charset="utf-8"><main id="adminMainContent">${card.repeat(2)}</main>
            <button data-drawer-open="#filters">打开</button><template id="filters">${card}</template>
            <div data-drawer-mask hidden></div><div data-drawer hidden><div data-drawer-body></div></div>` }));
        await page.goto('http://filter.test/items');
        for (const file of ['_util', 'auto_filter', 'drawer', 'index']) {
            await page.addScriptTag({ path: path.join(UI_DIR, file + '.js') });
        }
        await page.evaluate(() => {
            window.calls = [];
            // 记录两类防抖，防止仅靠节点断开后的请求检查掩盖未清理的定时器。
            window.timers = new Set();
            const schedule = window.setTimeout, cancel = window.clearTimeout;
            window.setTimeout = (fn, delay, ...args) => {
                if (delay !== 40) return schedule(fn, delay, ...args);
                const id = schedule(() => { timers.delete(id); fn(...args); }, delay);
                timers.add(id);
                return id;
            };
            window.clearTimeout = id => { timers.delete(id); cancel(id); };
            window.fetch = (url, { signal }) => new Promise(resolve => {
                calls.push({ url, signal, finish() {
                    resolve({ ok: true, text: async () => '<main id="adminMainContent"><section><div class="filter-card"></div><output>迟到</output></section></main>' });
                } });
            });
            window.typeQuery = (form, q) => {
                const input = form.querySelector('input');
                input.value = q;
                input.dispatchEvent(new Event('input', { bubbles: true }));
            };
            window.first = document.forms[0];
            window.host = first.parentElement;
            typeQuery(first, 'first');
            typeQuery(document.forms[1], 'second');
        });
        const waitCount = n => page.waitForFunction(count => calls.length === count, { timeout: 3000 }, n);
        await waitCount(2);
        await page.evaluate(() => first.remove());
        await page.waitForFunction(() => calls[0].signal.aborted, { timeout: 2000 });
        assert.equal(await page.evaluate(() => {
            host.append(first);
            WBUI.scan(first);
            WBUI.scan(first);
            calls[0].finish();
            typeQuery(first, 'removed');
            window.wrap = first.querySelector('[data-wb-search]');
            wrap.remove();
            const tags = first.querySelector('[data-ui-multiselect]');
            tags.querySelector('input').value = 'old';
            tags.dispatchEvent(new Event('wb:multiselect:change', { bubbles: true }));
            first.remove();
            return timers.size;
        }), 2);
        assert.equal(await page.evaluate(() => timers.size), 0);
        await page.evaluate(() => {
            first.prepend(wrap);
            host.append(first);
            WBUI.scan(first);
            typeQuery(first, 'remount');
        });
        await waitCount(3);
        assert.deepEqual(await page.evaluate(() => [
            calls.map(c => c.url), calls[1].signal.aborted, document.querySelector('output').textContent
        ]), [['/items?q=first', '/items?q=second', '/items?q=remount&tag=old'], false, '初始']);
        await page.click('[data-drawer-open]');
        await page.evaluate(() => typeQuery(document.querySelector('[data-drawer] form'), 'drawer'));
        await waitCount(4);
        await page.evaluate(() => WBUI.closeDrawer({ immediate: true }));
        await page.waitForFunction(() => calls[3].signal.aborted, { timeout: 2000 });
        await page.click('[data-drawer-open]');
        await page.evaluate(() => {
            calls[3].finish();
            typeQuery(document.querySelector('[data-drawer] form'), 'new');
        });
        await waitCount(5);
        assert.deepEqual(await page.evaluate(() => [
            calls.map(c => c.signal.aborted), calls[4].url, document.querySelector('[data-drawer] output').textContent
        ]), [[true, false, false, true, false], '/items?q=new', '初始']);
        assert.deepEqual(errors, []);
    } finally {
        await browser.close();
    }
});
