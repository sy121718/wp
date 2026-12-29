// 真实不透明源 iframe、桥接查询、宿主、发布队列与公共确认框。写入端口只记录调用。
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const {launch} = require('../fixtures/puppeteer.cjs');
const root = path.resolve(__dirname, '../../../..');
const image = fs.readFileSync(path.join(root, 'internal/templates/static/brand/placeholder.png'));
const heroImage = Buffer.concat([image, Buffer.alloc(550 * 1024)]);
const parent = `<!doctype html><meta charset="utf-8">
<script src="/_util.js"></script><script src="/confirm.js"></script>
<button id="wb-publish">发布</button>
<form id="wb-diagnostics-form"></form>
<p id="wb-perf-status"></p><ul id="wb-perf-list"></ul>
<template id="wb-perf-item"><li><span class="wb-diag-msg"></span><button type="button"></button></li></template>
<iframe id="wb-canvas" width="800" height="640" sandbox="allow-scripts"></iframe>`;
const preview = `<!doctype html><meta charset="utf-8">
<link rel="stylesheet" href="/screen.css">
<link rel="stylesheet" href="/print.css" media="print">
<script defer src="/deferred.js"></script>
<script src="/blocking.js?secret=private"></script>
<style>img{display:block;width:320px;height:auto}</style>
<div class="sky-c-hero"><img src="/storage/hero.png" loading="lazy"></div>
<div class="sky-c-ratio" style="aspect-ratio:2;width:320px"><img src="/storage/small.png"></div>
<div class="sky-c-box" style="height:160px"><img src="/storage/small.png"></div>
<div class="sky-c-dims"><img src="/storage/small.png" width="320" height="160"></div>
<div class="sky-c-hidden" hidden><img src="/storage/hero.png" loading="lazy"></div>
<div class="sky-c-bottom" style="margin-top:900px"><img src="/storage/small.png" loading="lazy"></div>
<script type="application/json" id="wb-bridge-i18n">{}</script>
<script src="/editor_bridge.js"></script>`;
const clean = `<!doctype html><meta charset="utf-8">
<div class="sky-c-hero"><img src="/storage/small.png" width="320" height="160"></div>
<script src="/editor_bridge.js"></script>`;

async function start(t) {
    const requests = [];
    const server = http.createServer((req, res) => {
        requests.push(req.url);
        const url = new URL(req.url, 'http://localhost').pathname;
        const send = (type, body) => {
            res.writeHead(200, {'Content-Type': type + '; charset=utf-8'});
            res.end(body);
        };
        if (url === '/') return send('text/html', parent);
        if (url === '/preview') return send('text/html', preview);
        if (url === '/clean') return send('text/html', clean);
        if (url.startsWith('/storage/')) {
            res.writeHead(200, {'Content-Type':'image/png', 'Content-Disposition':'inline', 'Timing-Allow-Origin':'null'});
            return res.end(url === '/storage/hero.png' ? heroImage : image);
        }
        if (url.endsWith('.css')) return send('text/css', 'body{margin:0}');
        if (url === '/blocking.js' || url === '/deferred.js') return send('text/javascript', '/* site */');
        let file;
        if (url === '/editor_bridge.js') file = 'internal/templates/static/js/workbench/editor_bridge.js';
        if (url === '/confirm.js' || url === '/_util.js') file = 'pkg/view/ui/assets/js/ui' + url;
        if (/^\/editor\/[\w/-]+\.js$/.test(url)) file = 'pkg/builder/editor/assets/js' + url;
        if (/^\/editor-app\/[\w-]+\.js$/.test(url)) file = 'internal/templates/static/js' + url;
        if (file && fs.existsSync(path.join(root, file))) return send('text/javascript', fs.readFileSync(path.join(root, file)));
        res.writeHead(404).end();
    });
    await new Promise(r => server.listen(0, '127.0.0.1', r));
    t.after(() => server.close());
    const browser = await launch();
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.goto('http://127.0.0.1:' + server.address().port);
    await page.evaluate(async () => {
        const { configureHost } = await import('/editor/core.js');
        const { apiMethods } = await import('/editor/methods/api.js');
        const { createEditorHost } = await import('/editor-app/host.js');
        const { bindPerformancePanel } = await import('/editor-app/performance.js');
        const bridge = await import('/editor/bridge-channel.js');
        const nodes = ['hero','ratio','box','dims','hidden','bottom'].map(id => ({id, type:'core.image', name:id, hidden:id==='hidden', props:{}}));
        window.calls = [];
        const host = createEditorHost({meta: {saveBase:'page', pageId:'p1'}, request: async url => { calls.push(url); return {}; }});
        configureHost(host);
        const form = document.getElementById('wb-diagnostics-form');
        form.addEventListener('submit', e => e.preventDefault());
        const wb = window.editor = {
            ...apiMethods, doc: {root:nodes,settings:{}}, device:'desktop', _patchSeq:0, _bridgeDocRev:1,
            renderUI(){}, setNotice(s){this.notice=s;}, findNode(id){return this.doc.root.find(n=>n.id===id);},
            async saveDraft(){calls.push('save'); return true;},
            showPanel(name){this.view=name; form.requestSubmit();}, select(id){this.selectedId=id;}
        };
        bindPerformancePanel(wb);
        document.getElementById('wb-publish').onclick=()=>wb.buildAndPublish();
        const frame = document.getElementById('wb-canvas');
        window.loadCanvas = url => {wb._canvasBridgeAlive=false; frame.src=url;};
        window.inspectCanvas = () => bridge.requestCanvas('performance');
        bridge.installBridgeChannel();
        bridge.onCanvasMessage(message => {
            if (message.type !== 'wb-bridge-ready') return;
            bridge.postToCanvas('wb-editor-state', {docRev:wb._bridgeDocRev, device:'desktop', nodes, doc:wb.doc});
            wb._canvasBridgeAlive=true;
        });
        frame.addEventListener('load',()=>bridge.sendBridgeInit());
        window.loadCanvas('/preview');
    });
    await page.waitForFunction(()=>window.editor._canvasBridgeAlive);
    return {page, requests, errors};
}

test('发布检查只读当前隔离画布，逐项定位，过期不放行，继续只发布一次', async t => {
    const {page, requests, errors} = await start(t);
    const canvas = page.frames().find(f => f.url().endsWith('/preview'));
    await canvas.waitForFunction(()=>document.querySelector('img').naturalWidth > 0);
    await canvas.evaluate(()=>scrollTo(0,900));
    const timing = await canvas.evaluate(()=>({
        origin: self.origin,
        entries: Object.fromEntries(performance.getEntriesByType('resource').map(r=>[new URL(r.name).pathname, r.encodedBodySize])),
    }));
    assert.equal(timing.origin,'null');
    assert.equal(timing.entries['/storage/hero.png'],heroImage.length);
    assert.equal(timing.entries['/blocking.js'],0);
    const previous = requests.slice();
    const report = await page.evaluate(()=>window.inspectCanvas());
    assert.equal(report.bytes, heroImage.length + image.length);
    assert.equal(report.partial,true, '非图片资源未开放计时，不应声称完整检查');
    assert.deepEqual(report.risks.map(r=>r.kind).sort(), ['lazy','script','shift','size','style']);
    assert.deepEqual(report.risks.filter(r=>r.id).map(r=>r.id), ['hero','hero','hero']);
    assert(!JSON.stringify(report).includes('private'));
    assert.deepEqual(requests,previous);
    const publish = async () => {
        await page.evaluate(()=>{ editor.buildAndPublish(); editor.buildAndPublish(); });
        await page.waitForSelector('dialog.wb-confirm[open]');
        return page.$eval('.wb-confirm-msg', e=>e.textContent);
    };
    assert.match(await publish(), /静态检查/);
    await page.click('.wb-confirm-cancel');
    await page.waitForSelector('#wb-perf-list button');
    assert.equal(await page.evaluate(()=>editor.view), 'diagnostics');
    assert.match(await page.$eval('#wb-perf-list', e=>e.textContent),/blocking.js/);
    await page.click('#wb-perf-list button');
    assert.equal(await page.evaluate(()=>editor.selectedId),'hero');
    assert.deepEqual(await page.evaluate(()=>calls), []);
    await page.evaluate(()=>{editor.device='mobile'; editor.syncDiagnostics();});
    assert.match(await page.$eval('#wb-perf-status', e=>e.textContent), /已变化/);
    assert.equal(await page.$$eval('#wb-perf-list li', rows=>rows.length),0);
    await publish();
    await page.evaluate(()=>{editor.doc.root[0].name='新草稿';});
    await page.click('.wb-confirm-ok');
    await page.waitForFunction(()=>editor.notice?.includes('已变化'));
    assert.deepEqual(await page.evaluate(()=>calls), []);
    await page.evaluate(()=>{editor._activePatchCount=1;});
    assert.match(await publish(), /未完成性能检查/);
    await page.click('.wb-confirm-cancel');
    await page.evaluate(()=>{editor._activePatchCount=0;});
    await publish();
    await page.click('.wb-confirm-ok');
    await page.waitForFunction(()=>calls.length===3);
    assert.deepEqual(await page.evaluate(()=>calls), ['save','/api/page/build','/api/page/publish']);
    await page.evaluate(()=>loadCanvas('/clean'));
    await page.waitForFunction(()=>editor._canvasBridgeAlive);
    assert.equal(await publish(), '将保存当前草稿并构建发布，确认？');
    await page.click('.wb-confirm-ok');
    await page.waitForFunction(()=>calls.length===6);
    assert.deepEqual(await page.evaluate(()=>calls.slice(3)), ['save','/api/page/build','/api/page/publish']);
    assert.deepEqual(errors, []);
});

test('未知字节数不算通过，真实像素超限与容器预留分开判断，等待查询期间改稿不弹出旧确认', async t => {
    const {page, errors} = await start(t);
    const canvas = page.frames().find(f => f.url().endsWith('/preview'));
    await canvas.evaluate(async () => {
        const hero = document.querySelector('.sky-c-hero');
        const parent = document.createElement('section');
        parent.style.height = '160px';
        hero.before(parent);
        parent.append(hero);
        const img = hero.querySelector('img');
        const bitmap = document.createElement('canvas');
        bitmap.width = 2400;
        bitmap.height = 1200;
        img.src = bitmap.toDataURL();
        img.loading = 'eager';
        await img.decode();
    });
    const result = await page.evaluate(()=>inspectCanvas());
    assert.equal(result.partial,true);
    assert.deepEqual(result.risks.map(item=>item.kind).sort(),['pixels','script','style']);
    assert.equal(result.risks.find(item=>item.kind==='pixels').value,2400);
    await page.evaluate(()=>{
        editor.buildAndPublish();
        editor.doc.root[0].name='已编辑';
    });
    await page.waitForFunction(()=>editor.notice?.includes('已变化'));
    assert.equal(await page.$('dialog.wb-confirm[open]'),null);
    await page.evaluate(()=>{
        editor._bridgeDocRev++;
        editor.showPanel('diagnostics');
    });
    await page.waitForFunction(()=>document.getElementById('wb-perf-status').textContent.includes('未完成性能检查'));
    assert.deepEqual(await page.evaluate(()=>calls), []);
    assert.deepEqual(errors, []);
});
