// 只使用真实 HTTP 与页面暴露的控件。页面、片段、脚本和内联代码都计入传输。
const { launch } = require(process.cwd() + '/../fixtures/puppeteer.cjs');
const fs = require('node:fs');
const assert = require('node:assert/strict');
const base = process.argv[2];
const samples = Number(process.env.PERF_SAMPLES || 3);
const rows = [];
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const drawer = '[data-drawer-src^="/admin/inventory/warehouses/new"]';
async function run(page, client, scenario, cache) {
    const warnings = [], resources = [];
    // 导航在收到响应前可能已被 iframe 移动打断，响应列表无法覆盖这些请求。
    let previewStarts = 0, previewAborts = 0;
    const isPreview = req => req.method() === 'GET' && new URL(req.url()).pathname === '/workbench/preview';
    const onRequest = req => { if (isPreview(req)) previewStarts++; };
    const onFailure = req => {
        if (isPreview(req) && req.failure()?.errorText === 'net::ERR_ABORTED') previewAborts++;
    };
    page.on('request', onRequest);
    page.on('requestfailed', onFailure);
    const onError = err => warnings.push(err.message);
    const onResponse = res => {
        const url = new URL(res.url());
        if (url.protocol !== 'http:' || url.pathname === '/favicon.ico') return;
        if (!res.ok()) warnings.push([res.status(), url.pathname]);
        resources.push({path: url.pathname, cache: res.fromCache(), bytes: Number(res.headers()['content-length'] || 0)});
    };
    page.on('response', onResponse);
    page.on('pageerror', onError);
    const route = scenario === 'list' ? '/admin/inventory/warehouses' : '/' + scenario;
    await page.goto(base + route, {waitUntil: 'load'});
    const now = () => page.evaluate(() => performance.now());
    const frames = () => page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve(performance.now())))));
    const mark = () => page.evaluate(() => window.slowTasks);
    const record = async (name,start) => {
        const end = await frames();
        await delay(60);
        const data = resources.splice(0);
        assert.equal(data.some(r => /\.d\.ts$|\/generated-contracts\.js$/.test(r.path)), false);
        assert.deepEqual(warnings, []);
        const stats = await mark();
        const slow = stats.filter(e => e.startTime >= start && e.startTime <= end);
        const transfer = data.filter(r => !r.cache);
        assert(transfer.every(r => r.bytes > 0), JSON.stringify(transfer));
        const row = {name, cache, requests:transfer.length, gzipBytes:transfer.reduce((n,r) => n+r.bytes,0),
            readyMs:end-start, longTasks:slow.length, longMs:slow.reduce((n,r)=>n+r.duration,0), resources:data};
        rows.push(row);
        console.log(name,cache,Math.round(row.readyMs),row.gzipBytes);
        return row;
    };
    if (scenario === 'list') {
        await page.waitForSelector(drawer);
        assert(await page.evaluate(() => !!window.WBUI && document.body.textContent.includes('仓库19')));
        assert(!resources.some(r => r.path.includes('editor-app/')));
        await record('list',0);
        const open = async () => {
            await page.evaluate(sel => document.querySelector(sel).click(), drawer);
            await (await page.waitForSelector('#wh-new-name',{visible:true})).dispose();
        };
        const close = async () => {
            await page.evaluate(() => document.querySelector('[data-drawer-close]').click());
            await page.waitForSelector('#wh-new-name',{hidden:true});
            await delay(280);
        };
        const start = await now();
        await open();
        const row = await record('drawer', start);
        assert.equal(row.resources.filter(r=>r.path.endsWith('/warehouses/new')).length,1);
        await close();
        const usage = async () => {
            await client.send('HeapProfiler.collectGarbage');
            return client.send('Memory.getDOMCounters');
        };
        // 页面已首次开关并初始化懒加载控件，比较后续五轮的 GC 后增量。
        const before = await usage();
        for(let i=0;i<5;i++){await open(); await close();}
        const after = await usage();
        row.nodesDelta = after.nodes-before.nodes;
        row.listenersDelta = after.jsEventListeners-before.jsEventListeners;
        row.remainingForms = await page.$$eval('#warehouse-new-form', xs => xs.length);
        assert.equal(row.remainingForms,0);
        assert.equal(resources.filter(r=>r.path.endsWith('/warehouses/new')).length,5);
    } else if (scenario === 'canvas') {
        await page.waitForFunction(()=>window.__wb?.doc.root.length===200);
        const frame = await page.waitForFrame(f => f.url().includes('/workbench/preview'));
        await frame.waitForSelector('[data-sky-id="n199"]');
        await page.evaluate(()=>window.__wb.select('n0'));
        await frame.waitForSelector('[data-wb-geometry][data-node="n0"]');
        const field = '[data-wb-path="text"]';
        await page.waitForSelector(field);
        const row = await record('canvas',0);
        row.previewStarts = previewStarts;
        row.previewAborts = previewAborts;
        const start = await page.$eval(field, el => {
            const input = el.matches('input,textarea') ? el : el.querySelector('input,textarea');
            if(!input) throw Error(el.outerHTML.slice(0,450));
            const time = performance.now();
            input.value='修改后的标题';
            input.dispatchEvent(new Event('input',{bubbles:true}));
            input.dispatchEvent(new Event('change',{bubbles:true}));
            return time;
        });
        await frame.waitForFunction(()=>document.querySelector('[data-sky-id="n0"]')?.textContent.includes('修改后的标题'));
        const edit = await record('edit',start);
        assert.equal(edit.resources.filter(r=>r.path.endsWith('/preview/node')).length,1);
        assert.equal(edit.resources.filter(r=>r.path.endsWith('/workbench/preview')).length,0);
        assert.equal(row.resources.filter(r=>r.path.endsWith('editor-app/bundle.min.js')).length,1);
    } else if (scenario === 'gallery') {
        assert.equal(await page.$$eval('[data-lightbox]',xs=>xs.length),6);
        assert.equal(await page.$$eval('script[src]',xs=>xs.length),1);
        await page.evaluate(()=>document.querySelector('[data-lightbox]').click());
        await page.waitForSelector('dialog[open]');
        await record(scenario,0);
    } else {
        assert.equal(await page.$$eval('script',xs=>xs.length),0);
        assert(await page.evaluate(()=> document.body.textContent.includes('标题0')));
        await record(scenario,0);
    }
    page.off('request',onRequest);
    page.off('requestfailed',onFailure);
    page.off('response',onResponse);
    page.off('pageerror',onError);
}
(async()=>{
    const browser = await launch();
    try{
        for(let i=0;i<samples;i++) for(const name of ['list','canvas','plain','gallery']){
            const context=await browser.createBrowserContext();
            const page=await context.newPage();
            page.on('dialog', dialog => dialog.accept());
            page.setDefaultTimeout(8000);
            await page.setViewport({width:1440,height:1000});
            await page.evaluateOnNewDocument(()=>{
                window.slowTasks=[];
                new PerformanceObserver(events=>window.slowTasks.push(...events.getEntries().map(e=>e.toJSON()))).observe({type:'longtask',buffered:true});
            });
            const client=await page.createCDPSession();
            for(const cache of ['cold','warm']){
                try{await run(page,client,name,cache);}
                catch(err){console.error(name,cache,page.url(),await page.evaluate(()=>document.body.innerText.slice(0,250)));throw err;}
            }
            await context.close();
        }
        fs.writeFileSync(process.env.PERF_RESULT,JSON.stringify({browser:await browser.version(),samples,rows},null,2));
    }finally{await browser.close();}
})().catch(err=>{console.error(err);process.exitCode=1;});
