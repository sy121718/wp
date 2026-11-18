const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');

// 公共控件属主就在本目录；真实 Chrome 执行仓内 bundle，不复制控件源。
const UI_SRC = __dirname;
const PUPPETEER_MODULE = process.env.GOWP_PUPPETEER_MODULE
    || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core';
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

// 长会话留存判据。所有采样点都先强制 GC 再读数，避免把尚未回收的垃圾算成泄漏。
//
// 阈值来源（本机 Chrome + puppeteer-core 25.11，--disable-gpu 无头，连续 5 次及并发 2 次复跑）：
// 预热后连续跑 50 轮，DOM 节点、document、监听器实测回到基线（差值 0）；JS 堆增长 2~5KB。
// 另跑 300 轮探测：堆增长约 82KB 后收敛，属 JIT / htmx 内部缓存的一次性沉淀，不随轮次线性涨。
// 因此节点/文档/监听器只留极小余量；堆上限取 1MiB，约为 50 轮实测噪声的 200 倍，
// 同时能被「每轮保留约 40KB 的闭包数组」这类真实泄漏触发（负向对照实测增长约 2MB）。
// 真正的 DOM/监听器留存会先表现为随轮次增长，堆上限只用来兜住纯 JS 对象泄漏。
const ROUNDS = 50;
const PHASE = 10;
const NODE_MARGIN = 8;
const DOCUMENT_MARGIN = 1;
const LISTENER_MARGIN = 2;
const HEAP_GROWTH_LIMIT = 1024 * 1024;

function sleep(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
}

test('抽屉长会话：50 轮开合/后退后 DOM、document、监听器与堆回到基线', { skip: skipReason }, async t => {
    // 50 个本地抽屉 + 50 个远程 URL：每轮换一个真实节点实例，覆盖克隆注入与 HTMX 交换两种创建路径。
    const POOL = 50;
    const server = http.createServer(async (req, res) => {
        const url = new URL(req.url, 'http://localhost');
        if (url.pathname === '/drawer') {
            const id = url.searchParams.get('id') || '0';
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end('<form data-drawer-fragment data-drawer-readonly><p data-detail>' + id
                + '</p><input name="field" value="v' + id + '"></form>');
            return;
        }
        if (url.pathname !== '/') {
            res.statusCode = 404;
            res.end('');
            return;
        }
        let localButtons = '', remoteButtons = '', templates = '';
        for (let i = 0; i < POOL; i++) {
            localButtons += `<button id="open-l${i}" type="button" data-drawer-open="#tpl-${i}"`
                + ` data-drawer-title="L${i}">L${i}</button>`;
            // 远程条目保留 opener 的完整 path+query 作为身份，恢复时才能命中同一条记录。
            remoteButtons += `<button id="open-r${i}" type="button" data-drawer-open`
                + ` hx-get="/drawer?id=${i}&amp;kind=edit" hx-target="#drawer-body"`
                + ` hx-swap="innerHTML" data-drawer-title="R${i}">R${i}</button>`;
            templates += `<template id="tpl-${i}"><p data-content="l${i}">L${i}</p>`
                + `<input name="v${i}" value="${i}">`
                + `<button type="button" data-drawer-open="#tpl-${(i + 1) % POOL}">next</button></template>`;
        }
        res.setHeader('Content-Type', 'text/html; charset=utf-8');
        res.end(`<!DOCTYPE html><html><body>
${localButtons}
${remoteButtons}
${templates}
<div data-drawer-mask hidden></div>
<aside data-drawer hidden aria-hidden="true">
  <header><span data-drawer-title></span><button type="button" data-drawer-close>close</button></header>
  <div id="drawer-body" data-drawer-body></div>
</aside>
</body></html>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const origin = `http://127.0.0.1:${server.address().port}`;

    const browser = await puppeteer.launch({
        executablePath: CHROME,
        headless: true,
        args: ['--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage'],
    });
    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 1280, height: 900 });
        await page.goto(origin + '/', { waitUntil: 'networkidle0' });
        await page.evaluate(() => {
            window.toasts = [];
            window.ready = true;
            window.WBUI = { toast: (text, options) => window.toasts.push({ text, type: options.type }) };
        });
        // 与 drawer-url-browser.test.cjs 相同的真实 bundle；write-base 一并加载，保持真实运行环境。
        const bundle = ['htmx.min.js', '_util.js', 'write-base.js', 'drawer.js', 'htmx-bridge.js', 'index.js']
            .map(name => fs.readFileSync(path.join(UI_SRC, name), 'utf8')).join('\n');
        await page.addScriptTag({ content: bundle });
        await page.evaluate(() => htmx.process(document.body));

        const cdp = await page.createCDPSession();
        await cdp.send('Performance.enable');
        await cdp.send('HeapProfiler.enable');

        async function readMetrics() {
            const { metrics } = await cdp.send('Performance.getMetrics');
            return Object.fromEntries(metrics.map(m => [m.name, m.value]));
        }

        // 监听器由 CDP 枚举真实注册，不依赖页面自定义计数器。
        // document 用 depth:-1 + pierce 覆盖整棵子树的监听器；window 单独取自身。
        async function listenersOf(expression, depth) {
            const { result } = await cdp.send('Runtime.evaluate', { expression });
            const { listeners } = await cdp.send('DOMDebugger.getEventListeners', {
                objectId: result.objectId, depth, pierce: true,
            });
            await cdp.send('Runtime.releaseObject', { objectId: result.objectId });
            return listeners;
        }

        async function sample(label) {
            // 连续两次 GC：第一次回收本轮的临时对象，第二次收敛跨代引用。
            await cdp.send('HeapProfiler.collectGarbage');
            await sleep(60);
            await cdp.send('HeapProfiler.collectGarbage');
            const metrics = await readMetrics();
            const documentListeners = await listenersOf('document', -1);
            const windowListeners = await listenersOf('window', 0);
            const groups = {};
            for (const listener of documentListeners) {
                const key = `${listener.type}${listener.useCapture ? ':capture' : ''}`;
                groups[key] = (groups[key] || 0) + 1;
            }
            return {
                label,
                heap: metrics.JSHeapUsedSize,
                nodes: metrics.Nodes,
                documents: metrics.Documents,
                jsListeners: metrics.JSEventListeners,
                listeners: documentListeners.length + windowListeners.length,
                groups,
            };
        }

        const waitOpen = () => page.waitForFunction(() => !document.querySelector('[data-drawer]').hidden);
        const waitClosed = () => page.waitForFunction(() => document.querySelector('[data-drawer]').hidden);
        async function waitRemote(id) {
            await page.waitForFunction(
                expected => document.querySelector('[data-detail]')?.textContent === String(expected), {}, id);
        }

        async function openLocal(index) {
            await page.click('#open-l' + index);
            await waitOpen();
            assert.equal(await page.$eval('[data-drawer-body]', node => {
                const content = node.querySelector('[data-content]');
                return content ? content.textContent : '';
            }), 'L' + index);
        }

        async function openRemote(index) {
            await page.click('#open-r' + index);
            await waitOpen();
            await waitRemote(index);
        }

        async function closeBy(kind) {
            if (kind === 'escape') await page.keyboard.press('Escape');
            else if (kind === 'back') await page.goBack();
            else await page.click('[data-drawer-close]');
            await waitClosed();
        }

        // 预热：所有 50 个本地模板和 50 个远程 opener 各真实开合一次。
        // HTMX 在某个 opener 首次发请求时会挂一次性的 htmx:abort 监听；不预热就会被
        // 计成「随轮次增长」。预热后基线才代表稳定态，后续 50 轮复用同一批 opener。
        for (let i = 0; i < POOL; i++) {
            await openLocal(i);
            await closeBy(i % 2 ? 'escape' : 'button');
            await openRemote(i);
            await closeBy(i % 2 ? 'back' : 'button');
        }
        await sleep(150);
        const baseline = await sample('baseline');

        const phases = [];
        for (let i = 0; i < ROUNDS; i++) {
            const mode = i % 4;
            if (mode <= 1) {
                await openLocal(i);
                await closeBy(mode === 0 ? 'button' : 'escape');
            } else {
                await openRemote(i);
                // 远程抽屉两种收尾：主动关闭（history.back 自建条目）与浏览器后退。
                await closeBy(mode === 2 ? 'button' : 'back');
            }
            if ((i + 1) % PHASE === 0) phases.push(await sample('round ' + (i + 1)));
        }
        const final = await sample('final');

        t.diagnostic('采样点 | 堆(B) | DOM 节点 | document | 监听器(JS) | 监听器(CDP)');
        for (const point of [baseline, ...phases, final]) {
            t.diagnostic(`${point.label} | ${point.heap} | ${point.nodes} | ${point.documents}`
                + ` | ${point.jsListeners} | ${point.listeners}`);
        }

        const delta = key => final[key] - baseline[key];
        const changedGroups = Object.keys({ ...baseline.groups, ...final.groups })
            .filter(key => (baseline.groups[key] || 0) !== (final.groups[key] || 0))
            .map(key => `${key}: ${baseline.groups[key] || 0} -> ${final.groups[key] || 0}`);
        if (changedGroups.length) {
            t.diagnostic('document 监听器类型变化：' + changedGroups.join(', '));
        }

        // DOM 与文档不得随轮次留存；监听器按 CDP 真实枚举与浏览器计数两个口径核对。
        assert.ok(delta('nodes') <= NODE_MARGIN,
            `DOM 节点未回到基线：${baseline.nodes} -> ${final.nodes}`);
        assert.ok(delta('documents') <= DOCUMENT_MARGIN,
            `document 数未回到基线：${baseline.documents} -> ${final.documents}`);
        assert.ok(delta('listeners') <= LISTENER_MARGIN,
            `document 子树监听器未回到基线：${baseline.listeners} -> ${final.listeners}`);
        assert.ok(delta('jsListeners') <= LISTENER_MARGIN,
            `浏览器监听器总数未回到基线：${baseline.jsListeners} -> ${final.jsListeners}`);

        // 堆只给上限，不要求每轮不上升：JIT 与 htmx 内部缓存会有一次性沉淀。
        assert.ok(delta('heap') <= HEAP_GROWTH_LIMIT,
            `JS 堆增长超出上限：${baseline.heap} -> ${final.heap}`
            + `（增长 ${delta('heap')}B，上限 ${HEAP_GROWTH_LIMIT}B）`);

        assert.equal(await page.evaluate(() => window.toasts.length), 0);
        await page.close();
    } finally {
        await browser.close();
        await new Promise(resolve => server.close(resolve));
    }
});
