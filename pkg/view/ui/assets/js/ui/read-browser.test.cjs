const { test } = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const os = require('node:os');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE ||
    path.join(os.homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));

function multiSelect(extra) {
    return `<div data-ui-multiselect>
        <button type="button" class="wbms-trigger"><span data-wbms-chips></span></button>
        <div data-wbms-panel hidden>
            <label data-wbms-option><input type="checkbox" value="a">甲</label>
            <label data-wbms-option><input type="checkbox" value="b">乙</label>
            ${extra ? '<label data-wbms-option><input type="checkbox" checked value="' + extra + '">新分类</label>' : ''}
        </div>
    </div>`;
}

// 真实浏览器加载原生请求脚本，所有片段经 HTTP 获取。
test('原生局部读取独立运行', async t => {
    const received = [];
    const holds = new Map();
    const calls = route => received.filter(r => r.pathname === route);
    let inFlight = 0, maxInFlight = 0;
    const server = http.createServer(async (req, res) => {
        const url = new URL(req.url, 'http://localhost');
        received.push({method:req.method, pathname:url.pathname, params:url.searchParams, headers:req.headers});
        res.setHeader('Content-Type', 'text/html; charset=utf-8');
        const n = calls(url.pathname).length;
        switch (url.pathname) {
        case '/hold':
            holds.set(url.search, () => {
                if (url.searchParams.has('failure')) res.statusCode = 403;
                res.end('<span>过时结果</span>');
            });
            return res.flushHeaders();
        case '/categories':
            return res.end(multiSelect(req.method === 'GET' ? 'c' : 'd'));
        case '/after-save':
            if (n === 1) {
                res.statusCode = 503;
                return res.end('<div data-ui-error role="alert">读取暂不可用</div>');
            }
            return res.end('<span id="fresh">最新记录</span>');
        case '/widget':
            if (n === 1) {
                res.statusCode = 403;
                return res.end('<div data-ui-error role="alert">没有权限查看该组件</div>');
            }
            if (url.searchParams.get('q') === 'interrupted' && n === 5) {
                // 让首次刷新保持在途，直到浏览器因面板隐藏而中止请求。
                return res.flushHeaders();
            }
            await sleep(150);
            return res.end('<div id="widget" data-widget><span id="loaded">已加载</span></div>');
        case '/poll':
            inFlight++;
            maxInFlight = Math.max(inFlight, maxInFlight);
            await sleep(150);
            inFlight--;
            return res.end('<span data-round="' + n + '">更新</span>');
        case '/forbidden':
            if (n === 1) {
                res.statusCode = 403;
                return res.end('<div data-ui-error role="alert">拒绝访问</div>');
            }
            return res.end('<span id="ok">' + n + '</span>');
        case '/progress':
            return res.end('<span id="progress">' + n + '</span>');
        case '/crawl':
            return res.end(n === 1
                ? `<section id="crawl" data-read-src="/crawl?run=42" data-read-trigger="poll"
                    data-read-interval="200" data-read-target="this" data-read-swap="outerHTML">进行中</section>`
                : '<section id="crawl">已完成</section>');
        case '/refresh':
            return res.end('<span data-refresh>完成</span>');
        case '/search': {
            const q = url.searchParams.get('q');
            if (q === 'first') await sleep(300);
            if (q === 'broken') return res.end('<form>不含目标</form>');
            return res.end('<section><p class="outside">其他内容</p><div id="results"><button>' +
                (q === 'first' ? '旧结果' : '新结果') + '</button></div></section>');
        }
        default:
            return res.end('<!doctype html><html><body></body></html>');
        }
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    t.after(() => server.close());
    const origin = 'http://127.0.0.1:' + server.address().port;
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless:true, args:['--no-sandbox','--disable-gpu']});
    t.after(() => browser.close());

    async function setup(t, html) {
        const page = await browser.newPage();
        const errors = [];
        page.on('pageerror', err => errors.push(err.message));
        t.after(async () => {
            assert.deepEqual(errors, []);
            assert.deepEqual(await page.evaluate(() => window.toasts), []);
            await page.close();
        });
        await page.goto(origin);
        // 首次打开本地空白页沿用浏览器导航超时，交互从装载夹具起按原时限验收。
        page.setDefaultTimeout(4000);
        await page.setContent(html);
        await page.evaluate(() => {
            window.toasts = [];
            window.WBUI = {toast: message => window.toasts.push(message)};
        });
        for (const name of ['_util','primitives','request','tabs','read','native-form','select','index'])
            await page.addScriptTag({path:path.join(__dirname,name+'.js')});
        assert.equal(await page.evaluate(() => typeof window.htmx), 'undefined');
        return page;
    }

    await t.test('并发读取共享离页监听，按发起控件定位错误区，离页后进度及调试逐项收尾', async t => {
        const page = await setup(t, `<div data-request-progress hidden></div>
            <button id="a" data-read-src="/hold?a" data-read-target="#ra">甲</button><div id="ra">甲</div>
            <button id="b" data-read-src="/hold?b" data-read-target="#rb">乙</button><div id="rb">乙</div>`);
        for (const name of ['request-progress','interaction-debug'])
            await page.addScriptTag({path:path.join(__dirname,name+'.js')});
        await page.evaluate(() => {
            window.overhead = {listeners:0, targetLookups:0};
            const listen = window.addEventListener;
            window.addEventListener = function (type, ...args) {
                if (type === 'pagehide') window.overhead.listeners++;
                return listen.call(this,type,...args);
            };
            for (const el of document.querySelectorAll('#ra,#rb')) {
                const query = el.querySelector;
                el.querySelector = function (selector) {
                    if (selector === '[data-write-status]') window.overhead.targetLookups++;
                    return query.call(this,selector);
                };
            }
        });
        const headers = ['a','b'].map(key => page.waitForResponse(r => r.url() === origin+'/hold?'+key));
        await page.evaluate(() => { document.querySelector('#a').click(); document.querySelector('#b').click(); });
        await Promise.all(headers);
        assert.deepEqual(await page.evaluate(() => [document.querySelectorAll('[aria-busy]').length,
            document.querySelector('[data-request-progress]').hidden]), [2,false]);
        await page.evaluate(() => window.dispatchEvent(new Event('pagehide')));
        await page.waitForFunction(() => window.interactionDebug.records().filter(r => r.stage === 'finish').length === 2);
        for (const key of ['?a','?b']) holds.get(key)();
        assert.deepEqual(await page.evaluate(() => [document.querySelectorAll('[aria-busy],[data-read-error]').length,
            document.querySelector('[data-request-progress]').hidden,
            window.interactionDebug.records().filter(r => r.stage === 'discarded').length,
            document.querySelector('#ra').textContent,document.querySelector('#rb').textContent]), [0,true,2,'甲','乙']);
        assert.deepEqual(await page.evaluate(() => window.overhead), {listeners:0,targetLookups:0});
        await page.evaluate(() => {
            window.dispatchEvent(new Event('pageshow'));
            const source = document.querySelector('#a');
            source.dataset.readSrc = '/refresh';
            source.click();
        });
        await page.waitForSelector('#ra [data-refresh]');
        assert.equal(await page.$eval('[data-request-progress]', el => el.hidden), true);
    });

    await t.test('同一目标的旧读取、已重绑来源和写操作不再影响新内容，完成后释放按钮和忙态', async t => {
        const page = await setup(t, `<button id="read" data-read-src="/hold?read" data-read-target="#out">读取</button>
            <form id="save" data-write method="post" action="/hold?write" data-write-target="#out" data-write-swap="innerHTML">
                <input type="hidden" name="csrf_token" value="token"><button>保存</button>
            </form><div id="out">原始</div><div id="other">其他</div>`);
        await page.evaluate(() => {
            window.ends = 0;
            window.successes = 0;
            document.addEventListener('wb:request-end', () => window.ends++);
            document.addEventListener('write:success', () => window.successes++);
        });
        const hold = async (button, key) => {
            const headers = page.waitForResponse(r => r.url() === origin+'/hold?'+key);
            await page.click(button);
            await headers;
            return () => holds.get('?'+key)();
        };
        const read = await hold('#read', 'read');
        await page.$eval('#read', el => el.dataset.readTarget = '#other');
        read();
        await page.waitForFunction(() => window.ends === 1);
        assert.equal(await page.$eval('#out', el => el.textContent), '原始');

        const write = await hold('#save button', 'write');
        await page.$eval('#save', el => el.action = '/refresh');
        write();
        await page.waitForFunction(() => window.ends === 2);
        assert.deepEqual(await page.evaluate(() => [window.successes,document.querySelector('#out').textContent,
            document.querySelector('#save button').disabled]), [0,'原始',false]);

        await page.$eval('#read', el => { el.dataset.readTarget = '#out'; el.dataset.readSrc = '/hold?failure'; });
        const old = await hold('#read', 'failure');
        await page.click('#save button');
        await page.waitForSelector('#out [data-refresh]');
        old();
        await page.waitForFunction(() => window.ends === 4);
        assert.deepEqual(await page.evaluate(() => [window.successes,document.querySelector('#out').textContent,
            document.querySelector('#other').textContent,document.querySelectorAll('[data-read-error],[aria-busy]').length]),
            [1,'完成','其他',0]);
    });

    await t.test('点击、键盘和跳转各广播一次已激活页签，只更新本组指定的隐藏字段', async t => {
        const page = await setup(t, `<form><input type="hidden" id="view-field" name="view"></form>
            <form><input type="hidden" name="view" value="other"></form>
            <div data-tabs data-tabs-input="view-field" id="views">
                <div role="tablist">
                    <button role="tab" aria-selected="true" aria-controls="an-panel-daily" value="daily">每日</button>
                    <button role="tab" aria-selected="false" aria-controls="an-panel-paths" id="paths" value="paths">路径</button>
                </div>
                <div role="tabpanel" id="an-panel-daily">每日</div>
                <div role="tabpanel" id="an-panel-paths" hidden>路径</div>
            </div>
            <button data-tab-jump="an-panel-paths" id="jump">跳转</button>`);
        await page.evaluate(() => {
            window.changes = [];
            document.addEventListener('wbui:tabs-change', ({detail:{root,tab,panel}}) => {
                changes.push([root.id,panel,tab.getAttribute('aria-selected'),document.getElementById(panel).hidden]);
            });
        });
        const views = () => page.$$eval('input[name=view]', nodes => nodes.map(el => el.value));
        assert.deepEqual(await views(), ['daily','other']);
        await page.click('#paths');
        assert.deepEqual(await views(), ['paths','other']);
        await page.keyboard.press('ArrowLeft');
        assert.deepEqual(await views(), ['daily','other']);
        await page.click('#jump');
        assert.deepEqual(await views(), ['paths','other']);
        await page.$eval('#paths', el => el.value = '');
        await page.click('#paths');
        assert.deepEqual(await views(), ['', 'other']);
        assert.deepEqual(await page.evaluate(() => window.changes), [
            ['views','an-panel-paths','true',false],
            ['views','an-panel-daily','true',false],
            ['views','an-panel-paths','true',false],
            ['views','an-panel-paths','true',false]
        ]);
    });

    await t.test('保存后侧栏刷新失败明确提示已保存，重试只发 GET', async t => {
        const page = await setup(t, `<section data-work-area>
            <form data-write method="post" action="/refresh?save" data-write-target="result" data-write-swap="innerHTML">
                <input type="hidden" name="csrf_token" value="token"><button id="save">保存</button>
                <div data-write-result></div>
            </form>
            <aside class="work-side"><div data-work-refresh>
                <section data-widget data-widget-loaded="1" data-read-src="/after-save" data-read-trigger="load" data-read-target="this">
                    <div data-slot="skeleton">加载中</div><div data-widget-error hidden>
                        <div data-write-status hidden></div><button type="button" data-widget-retry>重试</button>
                    </div>
                </section>
            </div></aside>
        </section>`);
        const before = received.length;
        await page.click('#save');
        await page.waitForSelector('[data-widget-retry]', {visible:true});
        assert.match(await page.$eval('[data-write-status]', box => box.textContent), /已保存.*无需再次提交/);
        await page.click('[data-widget-retry]');
        await page.waitForSelector('#fresh');
        assert.deepEqual(received.slice(before).map(r => [r.method,r.pathname]), [
            ['POST','/refresh'], ['GET','/after-save'], ['GET','/after-save']
        ]);
    });

    await t.test('组件 403 和网络异常只进本地错误区，重试恢复骨架，外层替换不重复首载', async t => {
        const page = await setup(t, `<form id="filters" data-widget-filter><input name="q" value="init"></form>
            <div id="panel"><section id="widget" data-widget data-widget-state="loading" data-read-src="/widget" data-read-include="#filters"
                data-read-trigger="load" data-read-target="this" data-read-swap="outerHTML">
                <div data-slot="skeleton">加载中</div>
                <div data-widget-error hidden>
                    <div data-write-status role="status" hidden></div>
                    <button type="button" data-widget-retry>重试</button>
                </div>
            </section></div>`);
        const state = () => page.evaluate(() => ({
            mode:document.querySelector('#widget').dataset.widgetState,
            skeleton:document.querySelector('[data-slot]').hidden,
            error:document.querySelector('[data-widget-error]').hidden,
            status:document.querySelector('[data-write-status]').hidden,
            role:document.querySelector('[data-write-status]').getAttribute('role'),
            text:document.querySelector('[data-write-status]').textContent,
        }));
        await page.waitForSelector('[data-widget-retry]', {visible:true});
        assert.deepEqual(await state(), {mode:'error', skeleton:true, error:false, status:false,
            role:'alert', text:'没有权限查看该组件'});
        await page.setOfflineMode(true);
        await page.click('[data-widget-retry]');
        await page.waitForFunction(() => {
            const box = document.querySelector('[data-write-status]');
            return !box.hidden && !!box.textContent && !box.textContent.includes('没有权限');
        });
        await page.setOfflineMode(false);
        await page.waitForSelector('[data-widget-retry]', {visible:true});
        const network = await state();
        assert.equal(network.mode, 'error');
        assert.ok(network.text && !network.text.includes('没有权限'));
        await page.evaluate(() => {
            const retry = document.querySelector('[data-widget-retry]');
            retry.click();
            retry.click();
        });
        assert.deepEqual(await state(), {mode:'loading', skeleton:false, error:true, status:true, role:'status', text:''});
        await page.waitForSelector('#loaded');
        await sleep(180);
        assert.equal(calls('/widget').length, 2);
        const response = page.waitForResponse(res => res.url().endsWith('/widget?q=next'));
        await page.evaluate(() => {
            const form = document.querySelector('#filters');
            form.elements.q.value = 'next';
            form.requestSubmit();
        });
        await response;
        await page.waitForSelector('#widget:not([aria-busy]) #loaded');
        assert.equal(calls('/widget').length, 3);
        // 组件根跨 outerHTML 更新后仍须识别隐藏期间的筛选改动。
        await page.evaluate(() => {
            document.querySelector('#panel').hidden = true;
            const form = document.querySelector('#filters');
            form.elements.q.value = 'hidden';
            form.requestSubmit();
        });
        await sleep(150);
        assert.equal(calls('/widget').length, 3);
        const visible = page.waitForResponse(res => res.url().endsWith('/widget?q=hidden'));
        await page.evaluate(() => { document.querySelector('#panel').hidden = false; });
        await visible;
        await sleep(150);
        assert.equal(calls('/widget').length, 4);
        // 已有内容的组件刷新在途时隐藏，恢复可见后仍须取到这次筛选的结果。
        const interrupted = page.waitForResponse(res => res.url().endsWith('/widget?q=interrupted'));
        await page.evaluate(() => {
            const form = document.querySelector('#filters');
            form.elements.q.value = 'interrupted';
            form.requestSubmit();
        });
        await interrupted;
        await page.waitForSelector('#widget[aria-busy="true"]');
        await page.evaluate(() => { document.querySelector('#panel').hidden = true; });
        await page.waitForSelector('#widget:not([aria-busy])');
        const resumed = page.waitForResponse(res => res.url().endsWith('/widget?q=interrupted'));
        await page.evaluate(() => { document.querySelector('#panel').hidden = false; });
        await resumed;
        await page.waitForSelector('#widget[data-widget-state="ready"] #loaded');
        assert.equal(calls('/widget').length, 6);
    });

    await t.test('轮询等待首个间隔且请求不重叠，移除后停止，立即加载可附带刷新间隔', async t => {
        const page = await setup(t, `<section id="slow" data-read-src="/poll" data-read-trigger="poll"
                data-read-interval="100" data-read-target="this" data-read-swap="innerHTML"></section>
            <section id="refresh" data-read-src="/refresh" data-read-trigger="load" data-read-interval="500"
                data-read-target="this" data-read-swap="innerHTML"></section>`);
        assert.equal(calls('/poll').length, 0);
        await page.waitForSelector('[data-refresh]');
        await page.waitForSelector('[data-round="2"]');
        const next = page.waitForResponse(r => r.url().endsWith('/refresh'));
        await next;
        assert.ok(calls('/refresh').length >= 2);
        await page.evaluate(() => document.body.replaceChildren());
        const n = calls('/poll').length, m = calls('/refresh').length;
        await sleep(650);
        assert.equal(calls('/poll').length, n);
        assert.equal(calls('/refresh').length, m);
        assert.equal(maxInFlight, 1);
    });

    await t.test('轮询遇到 403 等待手动重试，页面恢复不自动重发失败请求', async t => {
        const page = await setup(t, `<section id="paused" data-read-src="/forbidden" data-read-target="this" data-read-swap="innerHTML"
                data-read-trigger="poll" data-read-interval="150"></section>`);
        await page.waitForSelector('[data-read-retry]', {visible:true});
        await page.evaluate(() => {
            document.dispatchEvent(new Event('visibilitychange'));
            window.dispatchEvent(new PageTransitionEvent('pagehide', {persisted:true}));
            window.dispatchEvent(new PageTransitionEvent('pageshow', {persisted:true}));
        });
        await sleep(380);
        assert.equal(calls('/forbidden').length, 1);
        await page.click('[data-read-retry]');
        await page.waitForFunction(() => +document.querySelector('#ok')?.textContent >= 3);
        await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pagehide', {persisted:true})));
        const n = calls('/forbidden').length;
        await sleep(380);
        assert.equal(calls('/forbidden').length, n);
        await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pageshow', {persisted:true})));
        await page.waitForFunction(last => +document.querySelector('#ok').textContent > last, {}, n);
    });

    await t.test('关闭 details 的 summary 保持可读，正文仍等展开', async t => {
        const before = calls('/refresh').length;
        const page = await setup(t, `<details><summary>购物车 <span id="summary-read" data-read-src="/refresh?summary" data-read-target="this" data-read-trigger="load">0</span></summary>
            <div id="body-read" data-read-src="/refresh?body" data-read-target="this" data-read-trigger="load"></div></details>`);
        await page.waitForSelector('#summary-read [data-refresh]');
        assert.equal(calls('/refresh').length, before + 1);
        assert.equal(await page.$eval('#body-read', el => el.textContent), '');
        await page.click('summary');
        await page.waitForSelector('#body-read [data-refresh]');
        assert.equal(calls('/refresh').length, before + 2);
    });

    await t.test('关闭的 details 不预取，展开加载并轮询，收起停发，重开恢复', async t => {
        const page = await setup(t, `<details><summary>翻译进度</summary>
            <div data-read-src="/progress" data-read-target="this" data-read-swap="innerHTML"
                data-read-trigger="load" data-read-interval="200"></div></details>`);
        await sleep(420);
        assert.equal(calls('/progress').length, 0);
        await page.click('summary');
        await page.waitForSelector('#progress');
        await page.waitForFunction(() => +document.querySelector('#progress').textContent >= 2);
        await page.click('summary');
        await page.waitForSelector('details:not([open])');
        const n = calls('/progress').length;
        await sleep(500);
        assert.equal(calls('/progress').length, n);
        await page.click('summary');
        await page.waitForFunction(last => +document.querySelector('#progress').textContent > last, {}, n);
    });

    await t.test('离屏不预取，相交后首载，返回同名轮询片段，再返回静态片段后停止', async t => {
        const page = await setup(t, `<div style="height:5000px"></div>
            <section id="crawl" data-widget data-read-src="/crawl" data-read-trigger="intersect"
                data-read-target="this" data-read-swap="outerHTML">待加载</section>`);
        await sleep(300);
        assert.equal(calls('/crawl').length, 0);
        await page.evaluate(() => document.getElementById('crawl').scrollIntoView());
        await page.waitForSelector('#crawl[data-read-trigger="poll"]');
        await page.waitForFunction(() => document.getElementById('crawl').textContent === '已完成');
        await sleep(500);
        assert.deepEqual(calls('/crawl').map(r => r.params.get('run')), [null, '42']);
        assert.equal(await page.$eval('#crawl', el => el.hasAttribute('data-read-src')), false);
    });

    await t.test('GET 和原生写入刷新分类后保留匹配的勾选项，合并服务器新增项', async t => {
        const page = await setup(t, `<div id="categories">${multiSelect()}</div>
            <button type="button" id="update" data-read-src="/categories" data-read-target="#categories" data-read-swap="innerHTML">刷新</button>
            <form data-write method="post" action="/categories" data-write-target="#categories" data-write-swap="innerHTML">
                <input type="hidden" name="csrf_token" value="token">
                <button type="submit" id="add">新增</button>
            </form>`);
        await page.evaluate(() => document.querySelector('[value="a"]').click());
        for (const [selector, value] of [['#update','c'],['#add','d']]) {
            await page.click(selector);
            await page.waitForSelector('#categories [value="' + value + '"]');
            await page.waitForSelector('#categories .wbms-chip');
            assert.deepEqual(await page.$$eval('#categories :checked', nodes => nodes.map(el => el.value)), ['a',value]);
            assert.equal(await page.$$eval('#categories .wbms-chip', nodes => nodes.length), 2);
        }
    });

    await t.test('防抖检索仅更新结果子节点，旧结果不覆盖最新输入，保留焦点与请求参数', async t => {
        const page = await setup(t, `<form method="get" action="/search" data-read-target="#results" data-read-swap="innerHTML"
                data-read-search="#keyword" data-read-delay="50" data-read-select="#results">
                <input name="project" value="p1" type="hidden">
                <select name="tag" multiple><option selected>a</option><option selected>b</option></select>
                <input name="csrf_token" value="private" type="hidden">
                <input name="inactive" disabled value="ignored">
                <input id="keyword" name="q" type="search" minlength="2">
                <p data-write-status hidden></p>
            </form><div id="results"></div>`);
        const first = page.waitForRequest(r => r.url().includes('q=first'));
        await page.focus('#keyword');
        await page.keyboard.type('first');
        await first;
        await page.evaluate(() => document.querySelector('#keyword').select());
        await page.keyboard.type('next');
        await page.waitForFunction(() => document.querySelector('#results').textContent === '新结果');
        await sleep(400);
        assert.deepEqual(calls('/search').map(r => [...r.params]), [
            [['project','p1'],['tag','a'],['tag','b'],['q','first']], [['project','p1'],['tag','a'],['tag','b'],['q','next']]
        ]);
        assert.deepEqual(await page.evaluate(() => [document.activeElement.id, document.activeElement.value,
            document.querySelectorAll('#results').length, document.querySelectorAll('.outside').length,
            document.querySelector('#results').textContent]), ['keyword','next',1,0,'新结果']);
        await page.evaluate(() => {
            const input = document.querySelector('#keyword');
            input.value = 'broken';
            input.form.requestSubmit();
        });
        await page.waitForSelector('[data-write-status]', {visible:true});
        assert.equal(await page.$eval('#results', el => el.textContent), '新结果');
    });
    for (const req of received) {
        assert.equal(req.headers['hx-request'], undefined);
        assert.equal(req.headers['x-csrf-token'], req.method === 'POST' ? 'token' : undefined);
    }
});
