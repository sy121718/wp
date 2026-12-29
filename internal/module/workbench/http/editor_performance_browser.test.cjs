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
const layout = fs.readFileSync(path.join(root, 'internal/templates/workbench/layout.html'), 'utf8');
const auditPanel = layout.match(/<section\b[^>]*\bid="wb-audit-panel"[\s\S]*?<\/section>/)[0];
const parent = `<!doctype html><meta charset="utf-8">
<script src="/_util.js"></script><script src="/confirm.js"></script>
<style>${fs.readFileSync(path.join(root,'pkg/builder/editor/assets/css/editor.css'),'utf8')}</style>
<body class="wb-body"><div><button id="wb-audit">页面体检</button><button id="wb-publish">发布</button></div>
${auditPanel}
${fs.readFileSync(path.join(root,'internal/templates/workbench/block_assistant.html'),'utf8')}
<form id="wb-diagnostics-form"></form>
<p id="wb-perf-status"></p><ul id="wb-perf-list"></ul>
${layout.match(/<template\b[^>]*\bid="wb-perf-item"[\s\S]*?<\/template>/)[0]}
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
        if (url==='/ui/ai-stream.js' || url==='/ui/ai-model-choice.js') file='internal/templates/static/js'+url;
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
        window.payloads = [];
        const thresholds = {performance:85,accessibility:90,'best-practices':90,seo:95};
        window.report = {scores:{...thresholds,performance:84,geo:50},thresholds,passed:false,incomplete:false,metrics:{fcp:1800,lcp:27750,tbt:250,cls:0.1200192,si:3200},
            issues:[{kind:'image',value:5334016,nodeId:'hero',resource:'<i>hero.png</i>'},{kind:'blocking',resource:'cart.js',value:123},
                {kind:'lcp',resource:'hero.png',nodeId:'hero',value:27750},{kind:'payload',value:92160}].map(issue=>({...issue,category:'performance'}))};
        const meta = {target:{type:'page'},pageId:'p1',lang:'en-US',projectId:'p +1',siteId:'s&2'};
        const request = async (url,body) => {
            calls.push(url);
            payloads.push(structuredClone(body));
            if (url !== '/api/page/build') return {};
            if (window.pause) await new Promise(resolve => { window.resume=resolve; });
            if (window.rejectBuild) throw new Error('private details');
            return {performance:window.report};
        };
        const host = createEditorHost({meta,request});
        configureHost(host);
        const form = document.getElementById('wb-diagnostics-form');
        form.addEventListener('submit', e => e.preventDefault());
        const wb = window.editor = {
            ...apiMethods, meta, selectedIds:[], findParent(){return null;},textFieldOf(){return '';},doc: {root:nodes,settings:{}}, device:'desktop', _patchSeq:0, _bridgeDocRev:1,
            draftVersion:2, renderUI(){this.syncDiagnostics?.();}, setNotice(s){this.notice=s;}, findNode(id){return this.doc.root.find(n=>n.id===id);},
            async saveDraft(){calls.push('save');this.saveState='saved';this.draftVersion++;return true;},
            showPanel(name){this.view=name; form.requestSubmit();}, select(id){this.selectedId=id;}
        };
        const {installBlockAssistant}=await import('/editor-app/block-assistant.js');
        const ask=installBlockAssistant(document.getElementById('wb-ai-block'),wb,()=>({}),[]);
        bindPerformancePanel(wb,meta,request,ask);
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

test('辅助检查只读当前隔离画布，逐项定位，设备变化后旧结果失效', async t => {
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
    await page.evaluate(()=>editor.showPanel('diagnostics'));
    await page.waitForSelector('#wb-perf-list button');
    assert.equal(await page.evaluate(()=>editor.view), 'diagnostics');
    assert.match(await page.$eval('#wb-perf-list', e=>e.textContent),/blocking.js/);
    await page.click('#wb-perf-list button');
    assert.equal(await page.evaluate(()=>editor.selectedId),'hero');
    assert.deepEqual(await page.evaluate(()=>calls), []);
    await page.evaluate(()=>{editor.device='mobile'; editor.syncDiagnostics();});
    assert.match(await page.$eval('#wb-perf-status', e=>e.textContent), /已变化/);
    assert.equal(await page.$$eval('#wb-perf-list li', rows=>rows.length),0);
    await page.evaluate(()=>loadCanvas('/clean'));
    await page.waitForFunction(()=>editor._canvasBridgeAlive);
    assert.deepEqual((await page.evaluate(()=>inspectCanvas())).risks,[]);
    assert.deepEqual(errors, []);
});

test('未知字节数不算通过，真实像素超限与容器预留分开判断，等待确认时改稿不发布', async t => {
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
    await page.click('.wb-confirm-ok');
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

async function publish(page) {
    await page.evaluate(()=>{ editor.buildAndPublish(); editor.buildAndPublish(); });
    await page.waitForSelector('dialog.wb-confirm[open]');
    assert.match(await page.$eval('.wb-confirm-msg', e=>e.textContent),/85.*90.*95/);
    await page.click('.wb-confirm-ok');
}

const status = page => page.$eval('#wb-audit-status', e=>e.textContent);

test('手动只提交当前文档，浮层可重开、定位、回退到检查、改后验证，发布独立复测', async t => {
    const {page,errors} = await start(t);
    await page.setViewport({width:360,height:740});
    await page.click('#wb-audit');
    await page.waitForSelector('#wb-audit-issues button');
    assert.match(await status(page),/手机性能未达标/);
    assert.deepEqual(await page.$$eval('#wb-audit-scores button', buttons=>buttons.map(b=>b.textContent.trim().replace(/\s+/g,''))),
        ['手机性能84至少85分','无障碍90至少90分','最佳实践90至少90分','SEO95至少95分','GEO50自评']);
    assert.deepEqual(await page.evaluate(()=>payloads), [{
        id:'p1',lang:'en-US',expectedVersion:2,performance:true,auditDocument:await page.evaluate(()=>editor.doc),
    }]);
    assert.equal(await page.$eval('#wb-audit-panel',e=>e.scrollWidth<=e.clientWidth && e.getBoundingClientRect().left>=0),true);
    assert.deepEqual(await page.$$eval('#wb-audit-metrics dd',rows=>rows.map(r=>r.textContent)),['1.8 s','27.75 s','250 ms','0.12','3.2 s']);
    assert.deepEqual(await page.$$eval('#wb-audit-issues strong', rows=>rows.map(e=>e.textContent)),[
        '<i>hero.png</i> · 预计可节省 5.09 MiB','cart.js · 预计可节省 123 ms','hero.png · LCP · 27.75 s','总传输量 90 KiB',
    ]);
    assert.match(await page.$eval('#wb-audit-issues li:nth-child(3)',e=>e.textContent),/是否启用了懒加载/);
    assert.equal(await page.$('#wb-audit-issues i'),null);
    await page.click('#wb-audit-issues button');
    assert.equal(await page.evaluate(()=>editor.selectedId),'hero');
    await page.click('#wb-audit');
    await page.click('#wb-audit-issues li:nth-child(2) button');
    assert.equal(await page.evaluate(()=>editor.view),'diagnostics');
    await page.evaluate(()=>{editor.doc.root[0].name='压缩后的主图'; editor.renderUI();});
    await page.click('#wb-audit');
    assert.match(await status(page), /过期/);
    assert.equal(await page.$('#wb-audit-issues li'),null);
    assert.deepEqual(await page.evaluate(()=>calls),['/api/page/build']);
    await page.evaluate(()=>Object.assign(report,{scores:{...report.thresholds},passed:true,issues:[],
        performanceSamples:[87,85],lcpElement:{nodeId:'hero',resource:'mobile.webp',width:412,height:460,transferBytes:337694}}));
    await page.click('#wb-audit-retry');
    assert.match(await status(page),/四项发布检查均达标/);
    assert.match(await page.$eval('[data-category="geo"] small',e=>e.textContent),/暂不可用/);
    assert.equal(await page.evaluate(()=>payloads[1].lang),'en-US');
    assert.equal(await page.evaluate(()=>payloads[1].auditDocument.root[0].name),'压缩后的主图');
    assert.match(await page.$eval('[data-category="performance"] small',e=>e.textContent), /87 → 85/);
    assert.match(await page.$eval('#wb-audit-lcp',e=>e.textContent), /mobile.webp · 412 × 460 px · 330 KiB/);
    await page.click('#wb-audit-lcp button');
    assert.equal(await page.evaluate(()=>editor.selectedId),'hero');
    await page.click('#wb-audit');
    await page.keyboard.press('Escape');
    assert.equal(await page.$eval('#wb-audit-panel',p=>p.hidden),true);
    await page.evaluate(()=>{ delete report.performanceSamples; delete report.lcpElement; });
    await page.evaluate(()=>Object.assign(report,{scores:{...report.thresholds,performance:84},passed:false}));
    await publish(page);
    await page.waitForFunction(()=>document.getElementById('wb-audit-status').textContent.includes('未达标'));
    assert.deepEqual(await page.evaluate(()=>calls),['/api/page/build','/api/page/build','save','/api/page/build']);
    assert.deepEqual(await page.evaluate(()=>payloads[2]),{id:'p1',lang:'en-US',expectedVersion:3,performance:true,documentDigest:''});
    await page.click('#wb-audit-close');
    await page.evaluate(()=>Object.assign(report,{scores:{...report.thresholds,geo:0},passed:true}));
    await publish(page);
    await page.waitForFunction(()=>calls.includes('/api/page/publish'));
    assert.deepEqual(await page.evaluate(()=>calls.slice(4)),['save','/api/page/build','/api/page/publish']);
    assert.deepEqual(await page.evaluate(()=>payloads.slice(3).map(body=>body.lang)),['en-US','en-US']);
    assert.deepEqual(errors,[]);
});

test('旧单项报告即使标记通过也不能发布', async t => {
    const {page,errors} = await start(t);
    await page.evaluate(()=>{window.report={threshold:85,score:100,passed:true,metrics:report.metrics,incomplete:false,issues:[]};});
    await publish(page);
    await page.waitForFunction(()=>editor.saveState==='error' && !editor.busy);
    assert.match(await status(page),/暂不能发布/);
    assert.deepEqual(await page.evaluate(()=>calls),['save','/api/page/build']);
    assert.deepEqual(errors,[]);
});

test('资源缺失、接口失败或报告缺失均阻断，失败可重试，检查中改稿或退出时丢弃迟到结果', async t => {
    const {page,errors} = await start(t);
    await page.evaluate(()=>{
        report.scores.performance=98;
        report.passed=true;
        report.incomplete=true;
        report.issues.push({category:'performance',kind:'network',resource:'offline.png',value:404});
    });
    await publish(page);
    await page.waitForSelector('#wb-audit-issues li');
    assert.match(await status(page),/暂不能发布.*媒体库/);
    assert.match(await page.$eval('#wb-audit-issues li', e=>e.textContent), /offline.png.*404/);
    await page.evaluate(()=>{window.rejectBuild=true;});
    await page.click('#wb-audit-retry');
    assert.match(await status(page),/请重试/);
    assert.doesNotMatch(await status(page),/private/);
    assert.equal(await page.$('#wb-audit-issues li'),null);
    await page.evaluate(()=>{window.rejectBuild=false;window.good={...report,incomplete:false};window.report=null;});
    await publish(page);
    await page.waitForFunction(()=>editor.saveState==='error');
    assert.match(await status(page),/暂不能发布/);
    await page.evaluate(()=>{window.report=good; window.pause=true;});
    await publish(page);
    await page.waitForFunction(()=>!!window.resume);
    await page.evaluate(()=>{
        document.getElementById('wb-audit-retry').click();
        editor.buildAndPublish();
        editor.doc.root[0].props.src='new.webp';
        editor.saveState='dirty';
        resume();
        window.resume=null;
    });
    await page.waitForFunction(()=>!editor.busy);
    assert.match(await status(page),/过期/);
    assert.equal(await page.evaluate(()=>editor.saveState),'dirty');
    await page.click('#wb-audit-retry');
    await page.waitForFunction(()=>!!window.resume);
    await page.click('#wb-audit-close');
    await page.evaluate(()=>{editor._exitPending=true;resume();});
    await page.waitForFunction(()=>!document.getElementById('wb-audit-retry').disabled);
    assert.equal(await page.$eval('#wb-audit-panel',e=>e.hidden),true);
    assert.deepEqual(await page.evaluate(()=>calls),['save','/api/page/build','/api/page/build','save','/api/page/build','save','/api/page/build','/api/page/build']);
    assert.deepEqual(errors,[]);
});

test('英文报告读取实际词库，在途手动检测可关闭重开，自动保存不重复发起测量', async t => {
    const {page,errors} = await start(t);
    const entries = JSON.parse(fs.readFileSync(path.join(root,'public/lang/en-US/workbench.json'),'utf8')).entries;
    const keys = fs.readFileSync(path.join(root,'internal/templates/workbench/editor_texts.html'),'utf8');
    await page.evaluate(async rows => {
        const template=document.createElement('template');
        template.id='wb-editor-texts';
        for (const {key,value} of rows) {
            const span=document.createElement('span');
            span.dataset.wbText=key;
            span.textContent=value;
            template.content.append(span);
        }
        document.body.append(template);
        (await import('/editor/i18n.js')).resetWbI18n();
        window.pause=true;
    },entries.filter(e=>e.key.startsWith('wbAudit')&&keys.includes('"'+e.key+'"')));
    await page.click('#wb-audit');
    await page.waitForFunction(()=>!!window.resume);
    await page.click('#wb-audit-close');
    await page.click('#wb-audit');
    assert.match(await status(page),/Lighthouse is testing/);
    await page.evaluate(()=>{
        editor.buildAndPublish();
        editor.draftVersion++;
        editor.renderUI();
        resume();
    });
    await page.waitForFunction(()=>!document.getElementById('wb-audit-retry').disabled);
    assert.match(await status(page),/Publishing blocked.*Performance/);
    assert.match(await page.$eval('#wb-audit-issues strong',e=>e.textContent),/Estimated savings: 5.09 MiB/);
    assert.match(await page.$eval('#wb-audit-issues',e=>e.textContent),/Resize.*WebP/);
    assert.deepEqual(await page.evaluate(()=>calls),['/api/page/build']);
    assert.deepEqual(errors,[]);
});

test('五维体检优先展示阻断项，筛选、设置、组件和 AI 问题互相独立，线上链接保持授权范围', async t => {
    const {page,errors,requests} = await start(t);
    await page.setViewport({width:360,height:740});
    await page.evaluate(()=>{
        Object.assign(report.scores,{performance:96,accessibility:89,'best-practices':88,seo:94,geo:25});
        report.issues=[
            {category:'geo',kind:'geo-source'},
            {category:'seo',kind:'meta-description'},
            {category:'accessibility',kind:'image-alt',nodeId:'hero',resource:'unsafe.png'},
            {category:'accessibility',kind:'document-title'},
            {category:'best-practices',kind:'<img src=/x>'},
            {category:'performance',kind:'cls',value:0.012},
        ];
        report.passed=true;
    });
    await publish(page);
    await page.waitForSelector('#wb-audit-issues li');
    assert.deepEqual(await page.evaluate(()=>calls),['save','/api/page/build']);
    assert.match(await status(page),/无障碍.*最佳实践.*SEO.*暂不能发布/);
    assert.deepEqual(await page.$$eval('#wb-audit-issues li',rows=>rows.map(r=>[r.dataset.category,r.querySelector('.wb-audit-tag').dataset.state])),
        [['seo','stop'],['accessibility','stop'],['accessibility','stop'],['best-practices','stop'],['geo','info'],['performance','info']]);
    const links = await page.$$eval('#wb-audit-panel a', rows=>rows.map(a=>[a.target,a.pathname,Object.fromEntries(new URL(a.href).searchParams)]));
    assert.deepEqual(links,[['_blank','/admin/traffic',{view:'vitals',project:'p +1',siteId:'s&2'}],
        ['_blank','/admin/traffic/indexing',{project:'p +1'}]]);
    assert.equal(await page.$eval('#wb-audit-panel',e=>e.scrollWidth<=e.clientWidth),true);
    const filter = key=>page.click('#wb-audit-scores button[data-category="'+key+'"]');
    const visible = '#wb-audit-issues li:not([hidden])';
    await filter('geo');
    assert.equal(await page.$$eval(visible,rows=>rows.length),1);
    assert.match(await page.$eval(visible,row=>row.textContent),/作者、发布日期/);
    await filter('best-practices');
    assert.equal(await page.$(visible+' img'),null);
    assert.match(await page.$eval(visible,row=>row.textContent),/<img src=\/x>/);
    assert.match(await page.$eval(visible,row=>row.textContent),/浏览器控制台/);
    await filter('seo');
    await page.click(visible+' button');
    assert.equal(await page.evaluate(()=>editor.view),'settings');
    await page.click('#wb-audit');
    await filter('accessibility');
    assert.match(await page.$eval(visible+' .wb-audit-tag',e=>e.textContent),/分类未达标/);
    assert.match(await page.$eval('#wb-audit-issues li:nth-child(3) button',e=>e.textContent),/页面设置/);
    const before = requests.slice();
    await page.click(visible+' [data-audit-help]');
    await page.waitForSelector('#wb-ai-block[open]');
    assert.equal(await page.evaluate(()=>editor.selectedId),'hero');
    const question=await page.$eval('#wb-ai-block textarea',e=>e.value);
    assert.match(question,/无障碍.*替代文字/);
    assert.doesNotMatch(question,/unsafe.png/);
    assert.deepEqual(requests,before,'只打开现有问答并预填，不向模型发送请求');
    await page.keyboard.press('Escape');
    await page.click('#wb-audit');
    await page.click('#wb-audit-all');
    assert.equal(await page.$$eval(visible,rows=>rows.length),6);
    assert.deepEqual(errors,[]);
});

test('本次编辑仅留同语种最近五次分数和变化，手动与发布前分开，GEO 自评不作发布门槛',async t=>{
    const {page,errors}=await start(t);
    await page.evaluate(()=>{
        editor.doc.root[0].name='草稿私密文案';
        report.scores={...report.thresholds,geo:0};
        report.issues=[{category:'geo',kind:'geo-text'}];
        report.passed=true;
    });
    await page.click('#wb-audit');
    for(let index=1;index<=5;index++){
        await page.evaluate(n=>{report.scores.performance=85+n;},index);
        await page.click('#wb-audit-retry');
    }
    await publish(page);
    await page.waitForFunction(()=>calls.includes('/api/page/publish'));
    await page.setViewport({width:360,height:740});
    await page.click('#wb-audit-history summary');
    assert.equal(await page.$eval('#wb-audit-history',el=>el.scrollWidth<=el.clientWidth),true);
    const rows=await page.$$eval('#wb-audit-history li',items=>items.map(row=>row.innerText.replace(/\s+/g,' ')));
    assert.equal(rows.length,5);
    assert.match(rows[0],/发布前.*手机性能 90 \(0\).*GEO 0/);
    assert.match(rows[1],/手动.*手机性能 90 \(\+1\)/);
    assert.doesNotMatch(rows.join(' '),/草稿私密文案|geo-text/);
    assert.deepEqual(await page.evaluate(()=>calls.slice(-3)),['save','/api/page/build','/api/page/publish']);
    await page.evaluate(()=>{editor.meta.lang='zh-CN';editor.renderUI();});
    assert.equal(await page.$('#wb-audit-history li'),null);
    assert.match(await status(page),/过期/);
    await page.click('#wb-audit-retry');
    assert.equal(await page.$$eval('#wb-audit-history li',items=>items.length),1);
    assert.deepEqual(errors,[]);
});
