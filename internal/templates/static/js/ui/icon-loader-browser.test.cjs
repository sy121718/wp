const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');

// 真实浏览器 Network 验收：本地 node:http 服务真实文件，不 mock icons.js 成功路径。
// 失败路径只按路由返回 404，验证 icons-loader 的失败与重试状态机。
const PUPPETEER_MODULE = process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core';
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

// 公共控件属主在 pkg/view/ui；图标数据表属主在 internal/templates/static/js。
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');
const ICONS_JS = path.join(__dirname, '..', 'icons.js');

const SOURCES = {
    '/static/js/ui/icons-loader.js': fs.readFileSync(path.join(UI_SRC, 'icons-loader.js'), 'utf8'),
    '/static/js/ui/_util.js': fs.readFileSync(path.join(UI_SRC, '_util.js'), 'utf8'),
    '/static/js/ui/iconfield.js': fs.readFileSync(path.join(UI_SRC, 'iconfield.js'), 'utf8'),
    '/static/js/icons.js': fs.readFileSync(ICONS_JS, 'utf8'),
};

function send(res, type, body) {
    res.statusCode = res.statusCode === 404 ? 404 : 200;
    res.setHeader('Content-Type', type);
    // 失败后重试会再次请求同一 URL，禁用缓存以确保每次都真实走到服务端。
    res.setHeader('Cache-Control', 'no-store');
    res.end(body);
}

async function startServer({ head = '', failIcons = 0, delayIcons = 0 } = {}) {
    const state = {
        // 服务端真实收到的 /static/js/icons.js 请求次数（含失败请求）。
        iconRequests: 0,
        remainingFailures: failIcons,
        paths: [],
    };
    const server = http.createServer((req, res) => {
        const url = new URL(req.url, 'http://localhost');
        state.paths.push(url.pathname);
        if (url.pathname === '/') {
            send(res, 'text/html; charset=utf-8', `<!doctype html><html><head>${head}</head><body></body></html>`);
            return;
        }
        if (url.pathname === '/static/js/icons.js') {
            state.iconRequests++;
            if (state.remainingFailures > 0) {
                state.remainingFailures--;
                res.statusCode = 404;
                send(res, 'text/plain; charset=utf-8', 'not found');
                return;
            }
            const deliver = () => send(res, 'text/javascript; charset=utf-8', SOURCES[url.pathname]);
            if (delayIcons) setTimeout(deliver, delayIcons);
            else deliver();
            return;
        }
        if (Object.prototype.hasOwnProperty.call(SOURCES, url.pathname)) {
            send(res, 'text/javascript; charset=utf-8', SOURCES[url.pathname]);
            return;
        }
        res.statusCode = 404;
        send(res, 'text/plain; charset=utf-8', 'not found');
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    return {
        origin: `http://127.0.0.1:${server.address().port}`,
        state,
        // Chrome 的 keep-alive 连接会让 server.close 永久等待，先断开全部连接。
        close: () => new Promise(resolve => {
            server.close(resolve);
            if (typeof server.closeAllConnections === 'function') server.closeAllConnections();
        }),
    };
}

async function openPage(browser, { head = '', failIcons = 0, delayIcons = 0 } = {}) {
    const server = await startServer({ head, failIcons, delayIcons });
    const page = await browser.newPage();
    const network = [];
    const errors = [];
    // 浏览器侧独立计数：与请求对象一一对应，不依赖源码字符串。
    page.on('request', request => {
        if (request.url() === `${server.origin}/static/js/icons.js`) network.push(request.url());
    });
    page.on('pageerror', error => errors.push(error.message));
    await page.goto(`${server.origin}/`, { waitUntil: 'load' });
    await page.waitForFunction(() => window.WBUI && typeof window.WBUI.ensureIcons === 'function');
    return { server, page, network, errors };
}

test('图标按需加载的真实浏览器 Network 契约', { skip: skipReason }, async t => {
    const browser = await puppeteer.launch({ executablePath: CHROME, headless: true,
        args: ['--no-sandbox', '--disable-gpu'] });
    try {
        await t.test('无图标消费者的页面只加载 loader，不请求 icons.js', async () => {
            const { server, page, network, errors } = await openPage(browser, {
                head: '<script src="/static/js/ui/_util.js"></script><script src="/static/js/ui/icons-loader.js"></script>',
            });
            try {
                // networkidle0 之后再等一个短窗口，任何首屏急切请求都会落在这个区间。
                await page.waitForNetworkIdle({ idleTime: 100, timeout: 3000 });
                const snapshot = await page.evaluate(() => ({
                    hasIcons: typeof window.WPIcons !== 'undefined',
                    state: window.WBUI.iconsState,
                }));
                assert.equal(server.state.iconRequests, 0, '无消费者时服务端不得收到 icons.js 请求');
                assert.equal(network.length, 0, '无消费者时浏览器不得发出 icons.js 请求');
                assert.equal(snapshot.hasIcons, false);
                assert.equal(snapshot.state, 0, '未发生需求时状态保持 0=未开始');
                assert.deepEqual(errors, []);
            } finally {
                await page.close();
                await server.close();
            }
        });

        await t.test('并发调用只发出 1 次请求，共享同一 Promise，真实图标库就绪', async () => {
            const { server, page, network, errors } = await openPage(browser, {
                head: '<script src="/static/js/ui/_util.js"></script><script src="/static/js/ui/icons-loader.js"></script>',
            });
            try {
                const result = await page.evaluate(async () => {
                    let readyEvents = 0;
                    document.addEventListener('wb:icons-ready', () => { readyEvents++; });
                    const first = window.WBUI.ensureIcons();
                    const second = window.WBUI.ensureIcons();
                    const shared = first === second;
                    const icons = await first;
                    return {
                        shared,
                        readyEvents,
                        state: window.WBUI.iconsState,
                        picker: typeof (icons && icons.picker),
                        nameCount: icons && Array.isArray(icons.names) ? icons.names.length : 0,
                        hasStar: !!(icons && icons.names && icons.names.indexOf('star') >= 0),
                        sameObject: icons === window.WPIcons,
                        svgStar: !!(icons && icons.svg && icons.svg('star').indexOf('<svg') === 0),
                    };
                });
                assert.equal(result.shared, true, '两次并发调用必须共享同一个 Promise');
                assert.equal(server.state.iconRequests, 1, '服务端只应收到 1 次 icons.js 请求');
                assert.equal(network.length, 1, '浏览器只应发出 1 次 icons.js 请求');
                assert.equal(result.state, 2, '加载成功后状态为 2=就绪');
                assert.equal(result.picker, 'function');
                assert.ok(result.nameCount > 1000, `真实图标库 names 数量异常：${result.nameCount}`);
                assert.equal(result.hasStar, true);
                assert.equal(result.svgStar, true);
                assert.equal(result.sameObject, true);
                assert.equal(result.readyEvents, 1, '就绪事件只广播一次');
                assert.deepEqual(errors, []);
            } finally {
                await page.close();
                await server.close();
            }
        });

        await t.test('就绪后再次调用不重复请求', async () => {
            const { server, page, network, errors } = await openPage(browser, {
                head: '<script src="/static/js/ui/_util.js"></script><script src="/static/js/ui/icons-loader.js"></script>',
            });
            try {
                const result = await page.evaluate(async () => {
                    const icons = await window.WBUI.ensureIcons();
                    const before = window.WBUI.iconsState;
                    const again = await window.WBUI.ensureIcons();
                    return { before, same: again === icons, after: window.WBUI.iconsState };
                });
                assert.equal(result.before, 2);
                assert.equal(result.same, true, '就绪后应直接返回同一个 WPIcons');
                assert.equal(result.after, 2);
                assert.equal(server.state.iconRequests, 1, '就绪后不得重复请求');
                assert.equal(network.length, 1);
                assert.deepEqual(errors, []);
            } finally {
                await page.close();
                await server.close();
            }
        });

        await t.test('首次 404：失败可见；再次调用重新请求且并发仍只发 1 次', async () => {
            const { server, page, network, errors } = await openPage(browser, {
                head: '<script src="/static/js/ui/_util.js"></script><script src="/static/js/ui/icons-loader.js"></script>',
                failIcons: 1,
            });
            try {
                const failed = await page.evaluate(async () => {
                    const first = window.WBUI.ensureIcons();
                    const second = window.WBUI.ensureIcons();
                    const shared = first === second;
                    let message = null;
                    try {
                        await first;
                    } catch (e) {
                        message = e && e.message;
                    }
                    // 页面可见的失败出口：真实 DOM 状态，而不是只捕获异常。
                    const status = document.createElement('div');
                    status.setAttribute('data-icon-status', '');
                    status.textContent = message || '未捕获失败';
                    document.body.appendChild(status);
                    return {
                        shared,
                        message,
                        state: window.WBUI.iconsState,
                        ready: window.WBUI.iconsReady(),
                        visible: status.textContent,
                    };
                });
                assert.equal(failed.shared, true);
                assert.equal(failed.message, '图标库加载失败');
                assert.equal(failed.state, 3, '失败后状态为 3=失败');
                assert.equal(failed.ready, false);
                assert.equal(failed.visible, '图标库加载失败', '失败必须在页面上可见');
                assert.equal(server.state.iconRequests, 1, '首次失败只发出 1 次请求');
                assert.equal(network.length, 1);

                const recovered = await page.evaluate(async () => {
                    const first = window.WBUI.ensureIcons();
                    const second = window.WBUI.ensureIcons();
                    const shared = first === second;
                    const icons = await first;
                    return {
                        shared,
                        state: window.WBUI.iconsState,
                        picker: typeof (icons && icons.picker),
                        hasStar: !!(icons && icons.names && icons.names.indexOf('star') >= 0),
                    };
                });
                assert.equal(recovered.shared, true, '重试时的并发调用也必须共享同一 Promise');
                assert.equal(recovered.state, 2, '重试成功后状态回到 2=就绪');
                assert.equal(recovered.picker, 'function');
                assert.equal(recovered.hasStar, true);
                // 第一轮 1 次失败 + 第二轮 1 次成功；第二轮内部两次调用不得各发一次。
                assert.equal(server.state.iconRequests, 2, '失败后重试必须重新请求，且并发不重复');
                assert.equal(network.length, 2, '浏览器实际发出 2 次 icons.js 请求');
                assert.deepEqual(errors, []);
            } finally {
                await page.close();
                await server.close();
            }
        });

        await t.test('加载完成前控件被移除，不回写旧 DOM', async () => {
            const { server, page, errors } = await openPage(browser, {
                head: '<script src="/static/js/ui/_util.js"></script>'
                    + '<script src="/static/js/ui/icons-loader.js"></script>'
                    + '<script src="/static/js/ui/iconfield.js"></script>',
                delayIcons: 150,
            });
            try {
                const started = page.waitForRequest(request => request.url() === `${server.origin}/static/js/icons.js`,
                    { timeout: 3000 });
                await page.evaluate(() => {
                    document.body.insertAdjacentHTML('beforeend',
                        '<span id="detached" data-icon-name="star"></span><span id="kept" data-icon-name="star"></span>');
                    window.detachedCell = document.querySelector('#detached');
                    window.WBUI.scan(document);
                });
                await started;
                // 请求已发出但响应被延迟，此时移出节点。
                await page.evaluate(() => window.detachedCell.remove());
                await page.waitForFunction(() => window.WBUI.iconsReady(), { timeout: 3000 });
                await page.waitForFunction(() => document.querySelector('#kept').dataset.iconDone === '1', { timeout: 3000 });
                const result = await page.evaluate(() => ({
                    detachedHtml: window.detachedCell.innerHTML,
                    detachedDone: window.detachedCell.dataset.iconDone,
                    keptHtml: document.querySelector('#kept').innerHTML,
                    keptDone: document.querySelector('#kept').dataset.iconDone,
                }));
                assert.equal(result.detachedHtml, '', '已移除的控件不得被回写图标 SVG');
                assert.equal(result.detachedDone, undefined, '已移除的控件不得被标记完成');
                assert.match(result.keptHtml, /^<svg/);
                assert.equal(result.keptDone, '1', '仍在文档中的控件应正常完成');
                assert.equal(server.state.iconRequests, 1);
                assert.deepEqual(errors, []);
            } finally {
                await page.close();
                await server.close();
            }
        });

        await t.test('加载 URL 带当前资产版本：meta 注入优先', async () => {
            const { server, page, errors } = await openPage(browser, {
                head: '<meta name="asset-version" content="ver-meta-7"><script src="/static/js/ui/_util.js"></script>'
                    + '<script src="/static/js/ui/icons-loader.js"></script>',
            });
            try {
                const requested = page.waitForRequest(
                    req => req.url().startsWith(`${server.origin}/static/js/icons.js`), { timeout: 5000 });
                const result = await page.evaluate(async () => {
                    const icons = await window.WBUI.ensureIcons();
                    return { picker: typeof (icons && icons.picker), names: icons && icons.names ? icons.names.length : 0 };
                });
                const req = await requested;
                assert.equal(req.url(), `${server.origin}/static/js/icons.js?v=ver-meta-7`,
                    'icons.js 必须带页面注入的资产版本');
                assert.equal(result.picker, 'function');
                assert.ok(result.names > 1000);
                assert.deepEqual(errors, []);
            } finally {
                await page.close();
                await server.close();
            }
        });

        await t.test('加载 URL 带当前资产版本：无 meta 时取已有静态资源标签的 ?v=', async () => {
            const { server, page, errors } = await openPage(browser, {
                head: '<script src="/static/js/ui/_util.js?v=asset-tag-3"></script>'
                    + '<script src="/static/js/ui/icons-loader.js"></script>',
            });
            try {
                const requested = page.waitForRequest(
                    req => req.url().startsWith(`${server.origin}/static/js/icons.js`), { timeout: 5000 });
                await page.evaluate(() => window.WBUI.ensureIcons());
                const req = await requested;
                assert.equal(req.url(), `${server.origin}/static/js/icons.js?v=asset-tag-3`);
                assert.deepEqual(errors, []);
            } finally {
                await page.close();
                await server.close();
            }
        });

        await t.test('图标字段首次扫描不请求整包，点击后才加载并展开 picker', async () => {
            const { server, page, network, errors } = await openPage(browser, {
                head: '<script src="/static/js/ui/_util.js"></script>'
                    + '<script src="/static/js/ui/icons-loader.js"></script>'
                    + '<script src="/static/js/ui/iconfield.js"></script>',
            });
            try {
                await page.evaluate(() => {
                    document.body.insertAdjacentHTML('beforeend',
                        '<div class="form-group"><div id="icon-host" data-icon-field></div>'
                        + '<input type="hidden" name="icon" value=""></div>');
                    window.WBUI.scan(document);
                });
                await page.waitForNetworkIdle({ idleTime: 100, timeout: 3000 });
                assert.equal(server.state.iconRequests, 0, '图标字段扫描/渲染不得请求 icons.js');
                assert.equal(network.length, 0);
                const stub = await page.evaluate(() => {
                    const host = document.querySelector('#icon-host');
                    return {
                        hasTrigger: !!host.querySelector('.wb-icon-field-trigger'),
                        ready: host.dataset.iconReady || '',
                        iconsState: window.WBUI.iconsState,
                    };
                });
                assert.equal(stub.hasTrigger, true, '未加载图标库时先渲染轻量触发按钮');
                assert.equal(stub.ready, '');
                assert.equal(stub.iconsState, 0, '字段出现不改变图标库状态');

                const requested = page.waitForRequest(
                    req => req.url().startsWith(`${server.origin}/static/js/icons.js`), { timeout: 5000 });
                await page.click('#icon-host .wb-icon-field-trigger');
                await requested;
                await page.waitForFunction(() => document.querySelector('#icon-host').dataset.iconReady === '1');
                const opened = await page.evaluate(() => {
                    const host = document.querySelector('#icon-host');
                    const pop = host.querySelector('.sky-ip-pop');
                    return {
                        picker: !!host.querySelector('.sky-ip'),
                        open: !!pop && !pop.hidden,
                        gridCells: host.querySelectorAll('.sky-ip-cell').length,
                    };
                });
                assert.equal(opened.picker, true, '点击后应挂上真实 WPIcons.picker');
                assert.equal(opened.open, true, '点击后应直接展开图标选择器');
                assert.ok(opened.gridCells > 0, '选择器网格应渲染图标');
                assert.equal(server.state.iconRequests, 1);
                assert.deepEqual(errors, []);
            } finally {
                await page.close();
                await server.close();
            }
        });

        await t.test('服务端已内联的 data-icon-static 单元格不触发整包下载', async () => {
            const { server, page, errors } = await openPage(browser, {
                head: '<script src="/static/js/ui/_util.js"></script>'
                    + '<script src="/static/js/ui/icons-loader.js"></script>'
                    + '<script src="/static/js/ui/iconfield.js"></script>',
            });
            try {
                await page.evaluate(() => {
                    document.body.insertAdjacentHTML('beforeend',
                        '<span id="static-ok" data-icon-name="star" data-icon-static="1"><svg></svg></span>'
                        + '<span id="static-unknown" data-icon-name="no-such-icon" data-icon-static="1"></span>');
                    window.WBUI.scan(document);
                });
                await page.waitForNetworkIdle({ idleTime: 100, timeout: 3000 });
                assert.equal(server.state.iconRequests, 0, '静态内联图标不得触发 icons.js 请求');
                const result = await page.evaluate(() => {
                    const ok = document.querySelector('#static-ok');
                    const unknown = document.querySelector('#static-unknown');
                    return {
                        okDone: ok.dataset.iconDone,
                        okHasIcon: ok.classList.contains('has-icon'),
                        unknownDone: unknown.dataset.iconDone,
                        unknownClass: unknown.classList.contains('is-unknown'),
                    };
                });
                assert.equal(result.okDone, '1');
                assert.equal(result.okHasIcon, true);
                assert.equal(result.unknownDone, '1');
                assert.equal(result.unknownClass, true);
                assert.deepEqual(errors, []);
            } finally {
                await page.close();
                await server.close();
            }
        });
    } finally {
        await browser.close();
    }
});
