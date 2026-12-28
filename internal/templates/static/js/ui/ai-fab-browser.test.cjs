const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const {execFileSync} = require('node:child_process');
const dir = fs.mkdtempSync(path.join(require('node:os').tmpdir(), 'ai-fab-'));
test.after(() => fs.rmSync(dir, {recursive:true, force:true}));
test.before(() => execFileSync('go', ['test', '-count=1', './public/test/viewtest/templates', '-run', '^(TestAIFabPermissions|TestProductLaunch|TestL10nEntityAI)$'], {
    cwd:path.resolve(__dirname, '../../../../..'), env:{...process.env, GOWP_AI_FAB_FIXTURE:dir, GOWP_PRODUCT_LAUNCH_FIXTURE:dir}, stdio:'inherit'
}));
const fab = name => fs.readFileSync(path.join(dir, name + '.html'), 'utf8');

// 使用悬浮助手的实际骨架和打包后脚本。请求由夹具响应，不连接后台或模型。
test('助手按需读取偏好，在用户确认后单次填入原字段，不发送表单值', async t => {
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    const errors = [], calls = [], requests = [];
    let stream = 'data: {"kind":"done","answer":"AI 标题"}\n\n';
    page.on('pageerror', e => errors.push(e.message));
    await page.setRequestInterception(true);
    page.on('request', req => {
        const {pathname} = new URL(req.url());
        const name = path.basename(pathname);
        requests.push(pathname);
        if (req.isNavigationRequest()) return req.respond({contentType:'text/html;charset=utf-8',body:`<!doctype html>
        <p id="ordinary">普通资料 https://outside.test/</p><p id="marked" data-private>私有资料</p>
        <p id="mixed">普通<span hidden>私有</span>内容</p><p id="credential">token=sample</p>
        <form method="post" action="/save" id="edit">
          <label>标题<input name="title" id="title" value="private-value"></label>
          <textarea name="seoDescription"></textarea>
          <input name="price"><input type="password" name="description"><input name="id">
          <input name="subtitle" readonly><input name="metaTitle" disabled>
          <input name="excerpt" hidden><input name="description" autocomplete="current-password">
        </form>${fab('chat')}
        <script>
          localStorage.setItem('gowp.ai.wb.prefs.v1',JSON.stringify({providerKey:'local',model:'custom'}));
          window.changes = [];
          for (const type of ['input','change','submit']) document.querySelector('#edit').addEventListener(type,event=>{
              window.changes.push(type);
              event.preventDefault();
          });
        </script>
        <script src="/static/js/ui/admin-ui.bundle.min.js"></script>`});
        if (['admin-ui.bundle.min.js','ai-fab.js','ai-role.js','ai-stream.js','ai-fab-guide.js','ai-fab-launch.js','ai-model-choice.js','ai-target.js'].includes(name))
            return req.respond({contentType:'application/javascript',body:fs.readFileSync(path.join(__dirname,name))});
        if (name === 'ai-fab.css') return req.respond({contentType:'text/css',body:fs.readFileSync(path.join(__dirname,'../../css/ai-fab.css'))});
        if (pathname === '/admin/ai/actions/abc/confirm') {
            return req.respond({contentType:'application/json',body:'{"code":200,"message":"ok","data":{"status":"executed"}}'});
        }
        if (pathname === '/admin/ai/ask/stream') {
            calls.push(new URLSearchParams(req.postData()));
            return req.respond({contentType:'text/event-stream;charset=utf-8',body:stream});
        }
        return req.respond({contentType:'application/json',body:'{"code":200,"message":"ok","data":{}}'});
    });
    await page.goto('http://app.test/admin/articles/edit?token=hidden-query&projectId=p&siteId=s');
    assert.equal(requests.includes('/static/js/ui/ai-fab.js'),false);
    const toggle = '[data-ai-fab-toggle]', target = '[data-ai-fab-target]', apply = '[data-ai-fab-apply]';
    const chooseText = async selector => {
        await page.$eval(selector, el => {
            const range = document.createRange();
            range.selectNodeContents(el);
            const selection = document.getSelection();
            selection.removeAllRanges();
            selection.addRange(range);
        });
        await page.click(toggle);
    };
    const quote = '[data-ai-fab-quote]';
    await chooseText('#ordinary');
    await page.waitForSelector(quote,{visible:true});
    await page.waitForSelector(target,{visible:true});
    assert.equal(await page.$eval('[data-ai-fab-model]',el=>el.textContent),'local / custom');
    assert.equal(await page.$eval(target,el=>el.options.length),3);
    const title = () => page.$eval('#title',el=>el.value);
    const send = async () => {
        await page.type('[data-ai-fab-input]','write');
        await page.click('[data-ai-fab-send]');
        await page.waitForSelector('[data-ai-fab-send]:enabled');
    };
    await page.select(target,'1');
    await send();
    assert.equal(await title(),'private-value');
    assert.deepEqual(Object.fromEntries(calls[0]),{projectId:'p',siteId:'s',writing:'true',input:'write',ctxPath:'/admin/articles/edit',providerKey:'local',model:'custom'});
    await page.click(apply);
    assert.equal(await title(),'AI 标题');
    assert.deepEqual(await page.evaluate(()=>window.changes),['input','change']);
    await send();
    await page.$eval('#title',el=>{ el.value = '人工'; });
    await page.click(apply+':enabled');
    assert.equal(await title(),'人工');
    await send();
    await page.evaluate(()=>history.pushState(null,'','/admin/articles/edit?id=2&projectId=p&siteId=s'));
    await page.click(apply+':enabled');
    assert.equal(await title(),'人工');
    await send();
    await page.$eval('#title',el=>{ el.readOnly=true; });
    await page.click(apply+':enabled');
    assert.equal(await title(),'人工');
    await page.click(toggle);
    await page.evaluate(()=>localStorage.setItem('gowp.ai.wb.prefs.v1','{"providerKey":"local"}'));
    await page.click(toggle);
    await send();
    assert.equal(calls.at(-1).has('writing'),false);
    assert.equal(calls.at(-1).has('providerKey') || calls.at(-1).has('model'),false);
    assert.equal(await page.$(apply+':enabled'),null);
    await page.click(toggle);
    const preview = '[data-ai-fab-quote-box]';
    await chooseText('#ordinary');
    await page.click(quote);
    assert.equal(await page.$eval('[data-ai-fab-quote-text]',el=>el.textContent),'普通资料 https://outside.test/');
    assert.equal(calls.length,5);
    await page.click('[data-ai-fab-unquote]');
    assert.equal(await page.$eval(preview,el=>el.hidden),true);
    for (const selector of ['#credential','#marked','#mixed','#edit']) {
        await page.click(toggle);
        await chooseText(selector);
        await page.click(quote);
        assert.equal(await page.$eval(preview,el=>el.hidden),true);
    }
    await page.click(toggle);
    await chooseText('#ordinary');
    await page.click(quote);
    await send();
    assert.equal(calls.at(-1).get('quote'),'普通资料 https://outside.test/');
    assert.equal(calls.at(-1).get('input'),'write');
    assert.equal(requests.includes('/'),false);
    stream = 'data: {"kind":"role_match","roleMatch":{"source":"auto","reason":"profile","name":"青岚顾问","base":"support","skillKey":"knowledge_search"}}\n\ndata: {"kind":"done","answer":"按说明书答复"}\n\n';
    await send();
    assert.equal(await page.$eval('[data-fab-role-name]',el=>el.textContent),'青岚顾问');
    assert.equal(await page.$eval('[data-fab-role-skill]',el=>el.textContent),'知识检索');
    assert.equal(calls.at(-1).has('disableAutoRole'),false);
    await page.click('[data-ai-fab-auto-role]');
    stream = 'data: {"kind":"action_confirm","actionConfirm":{"actionId":"abc","method":"POST","path":"/pages","summary":"写入","wouldAffectCount":2,"previewUrl":"/preview"}}\n\ndata: {"kind":"done","answer":"请确认"}\n\n';
    await send();
    assert.equal(calls.at(-1).get('disableAutoRole'),'true');
    assert.equal(await page.$$eval('[data-fab-role-name]',els=>els.length),1);
    assert.equal(await page.$eval('.ai-action-count',el=>el.textContent),'影响 2 项');
    assert.equal(await page.$eval('.ai-action-btns a',el=>el.pathname),'/preview');
    assert.equal(requests.includes('/admin/ai/actions/abc/confirm'),false);
    await page.click('[data-ai-confirm]');
    await page.waitForSelector('.ai-action-status.is-done');
    assert.equal(await page.$eval('[data-ai-cancel]',el=>el.disabled),true);
    stream = 'data: {"kind":"text","text":"未完成"}\n\n';
    await page.select(target,'1');
    await send();
    assert.equal(await page.$(apply+':enabled'),null);
    assert.equal(await page.$eval('[data-ai-fab-input]',el=>el.value),'write');
    assert.equal(calls.at(-1).has('quote'),false);
    assert.equal(requests.includes('/admin/ai/fab/history'),false);
    assert.equal(requests.includes('/save'),false);
    assert.deepEqual(errors,[]);
});

test('同表单批量生成和逐项复核，拒绝越权字段、失效范围、坏结果、未授权提交', async t => {
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(4200);
    await page.setViewport({width:375,height:800});
    const errors=[], calls=[], history=[], unexpected=[];
    const valid = [['name','绿色旅行杯'],['subtitle','春日限定'],['seoDescription','页面摘要']];
    let result = valid;
    const fixture = `<!doctype html><meta charset="UTF-8">
        <form id="product-edit-main" method="post" action="/api/product/update">
            <input type="hidden" name="projectId" value="p"><input type="hidden" name="id" value="hidden-id">
            <input type="hidden" name="version" value="v1"><input type="hidden" name="csrf_token" value="secret">
            <label>商品<input type="text" name="name" value="private-name" maxlength="18"></label>
            <label>副标题<input name="subtitle" value="private-subtitle" maxlength="5"></label>
            <label>SEO 描述<textarea name="seoDescription">private-seo</textarea></label>
            <input name="subject"><input name="welcomeText"><input name="alt"><input name="sku">
            <input name="summary" type="password"><input name="description" style="opacity:0">
            <input name="altText" data-private><input name="seoTitle" readonly>
        </form>
        <form method="post" action="https://outside.test/update"><input name="title"></form>
        <form method="get"><input name="title"></form>
        <form method="post" action="/accounts"><input name="name"></form>
        <form method="post" action="/admin/media/edit"><input name="alt"></form>
        <form method="post" action="/api/livechat/settings"><input name="welcomeText"></form>
        <form method="post" action="/admin/mail/campaign/save"><input name="subject"></form>
        <form method="post" action="/admin/articles/update"><input name="focusKeyword"><input name="featuredImageAlt"></form>
        ${fab('history')}
        <script src="/static/js/ui/admin-ui.bundle.min.js"></script>`;
    await page.setRequestInterception(true);
    page.on('pageerror', e => errors.push(e.message));
    page.on('request',req=>{
        const url=new URL(req.url());
        const file=path.basename(url.pathname);
        if(req.isNavigationRequest())return req.respond({contentType:'text/html;charset=utf-8',body:fixture});
        if(['admin-ui.bundle.min.js','ai-fab.js','ai-role.js','ai-stream.js','ai-fab-guide.js','ai-fab-launch.js','ai-model-choice.js','ai-target.js'].includes(file))return req.respond({contentType:'application/javascript',body:fs.readFileSync(path.join(__dirname,file))});
        if(file==='ai-fab.css')return req.respond({contentType:'text/css',body:fs.readFileSync(path.join(__dirname,'../../css/ai-fab.css'))});
        if(url.pathname==='/admin/ai/fab/history')history.push(url.search);
        if(url.pathname==='/admin/ai/ask/stream'){
            calls.push(new URLSearchParams(req.postData()));
            return req.respond({contentType:'text/event-stream',body:'data: '+JSON.stringify({kind:'done',answer:JSON.stringify(result)})+'\n\n'});
        }
        if(req.method()==='POST')unexpected.push(req.url());
        return req.respond({contentType:'application/json',body:'{"code":200,"data":{"items":[]}}'});
    });
    await page.goto('http://app.test/admin/products/edit?project=p&site=s&token=other-secret');
    const toggle='[data-ai-fab-toggle]', select='[data-ai-fab-target]', extras='[data-ai-fab-fields] input';
    const accept='[data-ai-fab-accept]', checks='[data-ai-fab-preview-list] input', form='#product-edit-main';
    const values=()=>page.$eval(form,f=>['name','subtitle','seoDescription'].map(key=>f.elements.namedItem(key).value));
    await page.click(toggle);
    await page.waitForSelector(select,{visible:true});
    assert.deepEqual(await page.$eval(select,el=>Array.from(el.options).slice(1).map(o=>o.text)),
        ['商品','副标题','SEO 描述','alt','welcomeText','subject','focusKeyword','featuredImageAlt']);
    await page.select(select,'1');
    await page.click('[data-ai-fab-more] summary');
    assert.equal((await page.$$(extras)).length,2);
    await page.$$eval(extras,boxes=>boxes.forEach(c=>c.click()));
    const send=async()=>{
        await page.type('[data-ai-fab-input]','春季宣传');
        await page.click('[data-ai-fab-send]');
        await page.waitForSelector('[data-ai-fab-send]:enabled');
    };
    await send();
    await page.waitForSelector(accept);
    assert.deepEqual(history,['?projectId=p&siteId=s']);
    assert.deepEqual(Array.from(calls[0].keys()).sort(),['ctxPath','input','projectId','siteId','writing']);
    assert.equal(calls[0].get('writing'),'true');
    assert.match(calls[0].get('input'),/\["name","subtitle","seoDescription"\]$/);
    assert.doesNotMatch(calls[0].get('input'),/商品|副标题|SEO 描述|private|secret|hidden-id/);
    assert.deepEqual(await values(),['private-name','private-subtitle','private-seo']);
    assert.equal(await page.$eval(accept,el=>el.disabled),true);
    await page.$$eval(checks,boxes=>{boxes[0].click();boxes[2].click();});
    await page.click(accept);
    assert.deepEqual(await values(),['绿色旅行杯','private-subtitle','页面摘要']);
    assert.equal(await page.$eval(accept,el=>el.disabled),true);

    for (result of [
        [valid[0],valid[1]], [valid[0],valid[0],valid[2]],
        [valid[0],['#sku','篡改'],valid[2]], [valid[0],['subtitle','六个字太长啦'],valid[2]],
        [valid[0],['subtitle','a\nb'],valid[2]], [valid[0],valid[1],['seoDescription','<b>bad</b>']],
        [valid[0],valid[1],['seoDescription',false]], {name:'对象'}
    ]) {
        await send();
        assert.equal((await page.$$(accept)).length,1);
    }
    result=valid;
    for(const change of ['version','edit','url','project']){
        await send();
        await page.$$eval(checks,items=>items.at(-1).click());
        await page.$eval(form,(f,reason)=>{
            const els=f.elements;
            if(reason==='version')els.version.value='v2';
            if(reason==='edit')els.subtitle.dispatchEvent(new Event('input'));
            if(reason==='url')history.replaceState(null,'','/admin/products/edit?project=p&site=s&id=2');
            if(reason==='project')els.projectId.value='q';
        },change);
        await page.click(accept+':enabled');
        assert.match(await page.$$eval('[data-ai-fab-proposals] small',els=>els.at(-1).textContent),/已变化/);
    }
    const count=calls.length;
    await send();
    assert.equal(calls.length,count);
    assert.deepEqual(history,['?projectId=p&siteId=s']);
    assert.deepEqual(unexpected,[]);
    assert.deepEqual(errors,[]);
});

test('悬浮助手只推荐已授权后台入口，跳转后分区讲解并只读追问', async t => {
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(6000);
    await page.setViewport({width:1280,height:850});
    const calls = [], errors = [], assets = [];
    const nav = [{title:'商城',children:[
        {title:'商品管理',en:'Products',path:'/admin/products'},
        {title:'库存预警',en:'Stock alerts',path:'/admin/inventory/alerts'},
        {title:'折扣规则',path:'/admin/discounts'},
        {title:'站点管理',path:'/admin/sites'},
        {title:'页面管理',path:'/admin/pages'},
        {title:'采购入库',en:'Purchases',path:'/admin/inventory/purchases'},
        {title:'群发活动',en:'Campaigns',path:'/admin/mail/campaigns'},
        {title:'知识库',en:'Knowledge Base',path:'/admin/knowledge'},
        {title:'媒体管理',en:'Media',path:'/admin/media'},
        ...['https://external.test/','javascript:alert(1)','//elsewhere.test','/api/products','/admin/logout','/admin/../logout','/admin/private?token=1'].map(path => ({title:'商品管理',path}))
    ]}];
    page.on('pageerror',e=>errors.push(e.message));
    await page.setRequestInterception(true);
    page.on('request',req=>{
        const {pathname} = new URL(req.url()), name = path.basename(pathname);
        if(req.isNavigationRequest())return req.respond({contentType:'text/html;charset=utf-8',body:`<!doctype html>
            <html lang="zh-CN"><style>:root{--sp-md:12px;--sp-sm:8px;--sp-lg:16px;--sp-xs:4px}.ai-fab{position:fixed;bottom:16px;right:16px;}</style>
            <main id="adminMainContent">
                <div class="stat-grid" hidden>private-stat</div>
                <div class="filter-bar"><input value="private-value"></div>
                <div class="list-card-actions"><a class="btn" href="/admin/products/new?project=private-id">新建商品</a></div>
                <table class="data-table"><tr><td>private-cell</td></tr></table>
            </main>
            ${fab('chat')}<script type="application/json" id="admin-command-data">${JSON.stringify(nav)}</script>
            <script src="/static/js/ui/admin-ui.bundle.min.js"></script></html>`});
        if(['admin-ui.bundle.min.js','ai-fab.js','ai-role.js','ai-fab-guide.js','ai-fab-launch.js','ai-model-choice.js','ai-target.js','ai-stream.js'].includes(name)){
            assets.push(name);
            return req.respond({contentType:'application/javascript',body:fs.readFileSync(path.join(__dirname,name))});
        }
        if(name==='ai-fab.css')return req.respond({contentType:'text/css',body:fs.readFileSync(path.join(__dirname,'../../css/ai-fab.css'))});
        if(pathname==='/admin/ai/workbench/target'){
            const readOnly=new URLSearchParams(req.postData()).get('input').startsWith('分析');
            return req.respond({contentType:'application/json',body:JSON.stringify({code:200,data:{projectId:'p',siteId:'x',projectName:'园艺',siteName:'北区店',readOnly}})});
        }
        if(pathname==='/admin/ai/ask/stream'){
            calls.push(new URLSearchParams(req.postData()));
            return req.respond({contentType:'text/event-stream;charset=utf-8',body:'data: {"kind":"done","answer":"操作说明"}\n\n'});
        }
        return req.respond({status:404});
    });
    await page.goto('http://app.test/admin?token=private-query');
    const show = sel => page.waitForSelector(sel,{visible:true});
    const toggle = '[data-ai-fab-toggle]', prompt = '[data-ai-fab-input]', link = '[data-guide-link]';
    const ask = async text=>{
        await page.type(prompt,text);
        await page.keyboard.press('Enter');
        await show('[data-ai-fab-send]:enabled');
    };
    assert.deepEqual(assets,['admin-ui.bundle.min.js']);
    await page.click(toggle);
    await show(prompt);
    for(const [question, expected] of [['库存预警在哪','/admin/inventory/alerts'],['我想创建网站','/admin/sites'],['怎么设置折扣','/admin/discounts'],['我想补货','/admin/inventory/purchases'],['怎么群发邮件','/admin/mail/campaigns'],['Where do I import documents?','/admin/knowledge'],['How do I upload an image?','/admin/media'],['我想新增商品','/admin/products']]){
        await ask(question);
        await show(link);
        assert.deepEqual(await page.$$eval(link,els=>els.map(el=>el.getAttribute('href'))),[expected]);
    }
    assert.equal(calls.length,0);
    await Promise.all([page.waitForNavigation(),page.click(link)]);
    await show('[data-guide-tour]');
    assert.equal(await page.evaluate(()=>sessionStorage.getItem('gowp.ai.guide.v1')),null);
    assert.match(await page.$eval('[data-guide-desc]',el=>el.textContent),/新建商品/);
    assert.equal(await page.$eval('[data-guide-focus]',el=>el.textContent),'新建商品');
    assert.equal(await page.$eval('[data-guide-focus]',el=>getComputedStyle(el).outlineOffset),'2px');
    assert.equal(new URL(page.url()).pathname,'/admin/products');
    await ask('具体怎么操作？');
    assert.deepEqual(Object.fromEntries(calls[0]),{guide:'true',ctxTitle:'商品管理 · 新建商品',ctxPath:'/admin/products',input:'具体怎么操作？'});
    await page.click('[data-guide-exit]');
    assert.equal(await page.$('[data-guide-focus]'),null);
    await page.$eval('.list-card-actions a',el=>el.remove());
    await ask('我想加商品');
    await page.click(link);
    assert.equal(await page.$('[data-guide-focus]'),null);
    assert.doesNotMatch(await page.$eval('[data-guide-desc]',el=>el.textContent),/新建商品/);
    await page.click('[data-guide-next]');
    assert.equal(await page.$eval('[data-guide-focus]',el=>el.className),'filter-bar');
    await page.click('[data-guide-exit]');
    await page.$eval('[data-ai-fab]',el=>el.dataset.aiTarget='/admin/ai/workbench/target');
    await ask('分析北区店销售情况');
    await page.waitForNetworkIdle({idleTime:120});
    assert.equal(calls[1].has('guide'),false);
    assert.equal(calls[1].get('projectId'),'p');
    assert.equal(calls[1].get('siteId'),'x');
    assert.equal(calls[1].get('readOnly'),'true');
    await ask('更新北区店库存');
    await page.waitForNetworkIdle({idleTime:120});
    assert.equal(calls.length,2);
    assert.equal(await page.$eval(prompt,el=>el.value),'更新北区店库存');
    await page.$eval(prompt,el=>{el.value='';el.dispatchEvent(new Event('input'));});
    await ask('怎么进入用户管理');
    await show('[data-guide-empty]');
    assert.equal(await page.$(link),null);
    await page.click('[data-guide-find]');
    await page.setViewport({width:390,height:844});
    await ask('这页怎么用');
    await show('[data-guide-tour]');
    await page.click('[data-guide-next]');
    await show('[data-guide-compact]');
    assert.equal(await page.$eval(prompt,el=>el.getClientRects().length),0);
    await page.click('[data-guide-ask]');
    await show(prompt);
    assert.equal(await page.$eval(prompt,el=>el===document.activeElement),true);
    await page.click('[data-ai-fab-close]');
    assert.equal(await page.$('[data-guide-focus]'),null);
    assert.equal(calls.length,2);
    await page.reload();
    assert.equal(await page.$eval('[data-ai-fab-panel]',el=>el.hidden),true);
    assert.equal(assets.filter(name=>name==='ai-fab.js').length,2);
    await page.evaluate(()=>sessionStorage.setItem('gowp.ai.guide.v1',JSON.stringify({at:Date.now()-60000,path:location.pathname})));
    await page.reload();
    assert.equal(await page.$eval('[data-ai-fab-panel]',el=>el.hidden),true);
    assert.equal(assets.filter(name=>name==='ai-fab.js').length,2);
    await page.evaluate(()=>sessionStorage.setItem('gowp.ai.guide.v1',JSON.stringify({at:Date.now(),path:'/admin/unlisted'})));
    await page.goto('http://app.test/admin/unlisted');
    await page.waitForSelector('[data-ai-fab-ready]');
    assert.equal(await page.$eval('[data-ai-fab-panel]',el=>el.hidden),true);
    await page.click(toggle);
    await show(prompt);
    await ask('我想查看商品销售额趋势');
    assert.equal(calls.at(-1).get('input'),'我想查看商品销售额趋势');
    assert.equal(calls.at(-1).has('guide'),false);
    await page.setViewport({width:1280,height:850});
    await page.goto('http://app.test/admin/orders?projectId=p1&siteId=s1&token=secret');
    await page.click(toggle);
    await show(prompt);
    await ask('我想创建页面');
    assert.equal(await page.$eval(link,el=>el.getAttribute('href')),'/admin/pages?project=p1&siteId=s1');
    await ask('库存预警在哪');
    assert.equal(await page.$eval(link,el=>el.getAttribute('href')),'/admin/inventory/alerts?project=p1');
    await ask('我想新增商品');
    assert.equal(await page.$eval(link,el=>el.getAttribute('href')),'/admin/products?project=p1');
    assert.match(await page.$eval(link,el=>el.textContent),/核对工程/);
    await page.evaluate(()=>history.replaceState(null,'','/admin/orders?project=p2&site=s2&extra=private'));
    await page.click(link);
    assert.equal(new URL(page.url()).pathname,'/admin/orders');
    assert.equal(await page.$eval(link,el=>el.getAttribute('href')),'/admin/products?project=p2');
    await Promise.all([page.waitForNavigation(),page.click(link)]);
    await show('[data-guide-warning]');
    assert.equal(new URL(page.url()).search,'?project=p2');
    for (const params of ['project=p1&projectId=p2','project=p%26site%3Ds2','site=s1']) {
        await page.evaluate(query=>history.replaceState(null,'','/admin/orders?'+query),params);
        await ask('库存预警在哪');
        assert.equal(await page.$(link),null);
    }
    await page.evaluate(()=>{
        history.replaceState(null,'','/admin/orders?project=p1');
        document.getElementById('adminMainContent').insertAdjacentHTML('beforeend','<form class="filter-fields"><input type="hidden" name="project" value="p2"></form>');
    });
    await ask('库存预警在哪');
    assert.equal(await page.$(link),null);
    assert.deepEqual(errors,[]);
});

// 实际 Jet 列表、新建、创建回执和编辑页。隔离网络仅替代保存结果和模型，点击经过原生表单基座。
test('商品上线向导从菜单到创建、编辑、重读、收起与范围失效', async t => {
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(6000);
    await page.setViewport({width:1280,height:850});
    const errors = [], writes = [], questions = [];
    const edit = '/admin/products/edit', key = 'gowp.ai.guide.v1';
    let next = 'seo', reads = 0, failed = true, refuse = false;
    const settled = () => page.evaluate(async () => {
        await new Promise(resolve => requestAnimationFrame(resolve));
        await document.fonts.ready;
        const main = document.getElementById('adminMainContent');
        await Promise.all(main.getAnimations().map(animation => animation.finished));
    });
    const reload = async () => { await page.reload(); await settled(); };
    page.on('pageerror', e => errors.push(new URL(page.url()).pathname + ' ' + e.message));
    await page.setRequestInterception(true);
    page.on('request', req => {
        const {pathname} = new URL(req.url());
        const html = (body, status = 200) => req.respond({status, contentType:'text/html;charset=utf-8',body});
        if (pathname.startsWith('/static/') && /^\/static\/(?:[a-zA-Z0-9_-]+\/)+[a-zA-Z0-9_.-]+\.(?:js|css)$/.test(pathname)) {
            const asset = pathname.slice(8);
            for (const base of ['../..','../../../../../pkg/view/ui/assets']) {
                const file = path.resolve(__dirname,base,asset);
                if (fs.existsSync(file)) return req.respond({contentType:file.endsWith('.js')?'application/javascript':'text/css',body:fs.readFileSync(file)});
            }
        }
        if (pathname === '/admin/ai/ask/stream') {
            questions.push(Object.fromEntries(new URLSearchParams(req.postData())));
            return req.respond({contentType:'text/event-stream', body:'data: {"kind":"done","answer":"已讲解"}\n\n'});
        }
        if (req.method() === 'POST') writes.push(pathname);
        if (pathname === '/api/product/create') return html(fab('product-created'));
        if (pathname === '/api/product/update') {
            if (failed) return html('<p role="alert">保存失败</p>',422);
            next = 'preview';
            return html('<p role="status">保存成功</p>');
        }
        if (pathname === edit) {
            if (!req.isNavigationRequest()) {
                reads++;
                if (refuse) return html('<p>拒绝</p>',403);
            }
            return html(fab('edit').replace('data-next="seo"','data-next="'+next+'"'));
        }
        if (pathname === '/admin/products/new') return html(fab('new'));
        if (req.isNavigationRequest()) return html(fab('products'));
        return req.respond({status:404});
    });
    const visible = selector => page.waitForSelector(selector,{visible:true});
    const step = name => visible('[data-launch-step="'+name+'"] [data-launch-pick][aria-expanded=true]');
    const clickNav = async selector => {
        await Promise.all([page.waitForNavigation(),page.click(selector)]);
        await settled();
    };
    const prompt = '[data-ai-fab-input]';
    const ask = async text => {
        await visible(prompt);
        await page.type(prompt,text);
        await page.keyboard.press('Enter');
        await visible('[data-ai-fab-send]:enabled');
    };
    await page.goto('http://app.test/admin?project=pr1');
    await settled();
    await page.click('[data-ai-fab-toggle]');
    await ask('我想上架新品');
    await visible('[data-guide-link]');
    await clickNav('[data-guide-link]');
    await visible('a[data-guide-focus]');
    await page.waitForFunction(()=>{
        const target=document.querySelector('a[data-guide-focus]'), box=target.getBoundingClientRect();
        return target.contains(document.elementFromPoint(box.x+box.width/2,box.y+box.height/2));
    });
    await clickNav('a[data-guide-focus]');
    await step('basic');
    await page.click('[data-launch-next]');
    await step('price');
    assert.equal(await page.$eval('[data-guide-focus]',el=>el.id),'create-price-switch');
    await page.click('[data-launch-minimize]');
    await page.type('#create-name','仅保存到商品');
    assert.deepEqual(writes,[]);
    await clickNav('#create-product-submit');
    await step('seo');
    assert.equal(await page.$eval('#pd-seo',el=>el.open),true);
    assert.deepEqual(writes,['/api/product/create']);
    await page.click('[data-launch-ask]');
    await ask('这一步怎么做');
    assert.deepEqual(questions,[{projectId:'pr1',input:'这一步怎么做',ctxTitle:'商品上线向导 · SEO',ctxPath:edit,guide:'true'}]);
    await page.click('[data-launch-prev]');
    await step('stock');
    await page.click('[data-launch-minimize]');
    await page.click('[data-ai-fab-toggle]');
    await step('stock');
    const save = async () => {
        await visible('button[form="product-edit-main"]:enabled');
        await page.$eval('button[form="product-edit-main"]',el=>el.click());
        await page.waitForFunction(()=>!document.querySelector('button[form="product-edit-main"]').disabled);
    };
    await save();
    await step('stock');
    assert.equal(reads,0);
    failed = false;
    refuse = true;
    await save();
    await visible('[data-guide-renew]');
    await step('stock');
    refuse = false;
    await page.focus('[data-guide-renew]');
    await page.keyboard.press('Enter');
    await page.waitForFunction(()=>!document.querySelector('[data-product-launch]').hasAttribute('data-launch-stale')
        || !document.querySelector('[data-guide-renew]').hidden);
    assert.equal(reads,2);
    assert.equal(await page.$eval('[data-product-launch]',el=>el.dataset.next),'preview');
    await step('preview');
    assert.deepEqual(writes,['/api/product/create','/api/product/update','/api/product/update']);
    await page.setViewport({width:375,height:750});
    await reload();
    await step('preview');
    await visible('[data-guide-compact]');
    assert.equal(await page.$eval('[data-ai-fab-panel]',el=>el.getBoundingClientRect().left >= 0 && el.getBoundingClientRect().right <= innerWidth),true);
    await page.click('[data-launch-exit]');
    assert.equal(await page.evaluate(key=>sessionStorage.getItem(key),key),null);
    await reload();
    assert.equal(await page.$('[data-ai-fab-ready]'),null);
    await page.setViewport({width:1280,height:850});
    await save();
    assert.equal(reads,2);
    await page.click('[data-launch-open]');
    await step('preview');
    await page.waitForFunction(()=>!document.querySelector('[data-product-launch]').hasAttribute('data-launch-stale'));
    assert.equal(reads,3);
    const snapshot = await page.evaluate(key=>JSON.parse(sessionStorage.getItem(key)),key);
    assert.deepEqual(Object.keys(snapshot).sort(),['at','owner','path','product','project']);
    for (const changed of [{owner:'other'},{project:'pr2'},{product:'p2'},{at:1}]) {
        await page.evaluate((key,record)=>sessionStorage.setItem(key,JSON.stringify(record)),key,{...snapshot,...changed});
        await reload();
        assert.equal(await page.$eval('[data-ai-fab-panel]',el=>el.hidden),true);
        assert.equal(await page.evaluate(key=>sessionStorage.getItem(key),key),null);
    }
    assert.deepEqual(errors,[]);
});

test('翻译这个商品只打开授权入口，整篇与全部语言只在确认后排队且保留手工草稿',async t=>{
    const browser=await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true});
    t.after(()=>browser.close());
    const page=await browser.newPage();
    page.setDefaultTimeout(5500);
    const writes=[],errors=[];
    page.on('pageerror',e=>errors.push(e.message));
    await page.setRequestInterception(true);
    page.on('request',req=>{
        const {pathname}=new URL(req.url());
        if(/^\/static\/(?:[a-zA-Z0-9_-]+\/)+[a-zA-Z0-9_.-]+\.(?:js|css)$/.test(pathname)){
            for(const base of ['../..','../../../../../pkg/view/ui/assets']){
                const file=path.resolve(__dirname,base,pathname.slice(8));
                if(fs.existsSync(file))return req.respond({contentType:file.endsWith('.js')?'application/javascript':'text/css',body:fs.readFileSync(file)});
            }
        }
        const html=body=>req.respond({contentType:'text/html;charset=utf-8',body});
        if(req.method()==='POST'){
            writes.push([pathname,Object.fromEntries(new URLSearchParams(req.postData()))]);
            return html('<p role="status">排队成功</p>');
        }
        if(pathname==='/api/translations/ai/progress')return html('<p>排队中</p>');
        if(req.isNavigationRequest())return html(fab(pathname==='/admin/products/edit'?'edit':'translation'));
        return req.respond({status:404});
    });
    const show=s=>page.waitForSelector(s,{visible:true});
    await page.goto('http://app.test/admin/products/edit?project=pr1&product=p1');
    await page.click('[data-ai-fab-toggle]');
    await show('[data-ai-fab-input]');
    await page.type('[data-ai-fab-input]','翻译这个商品');
    await page.keyboard.press('Enter');
    await show('[data-guide-link]');
    const link=await page.$eval('[data-guide-link]',a=>[a.href,a.target]);
    assert.equal(link[1],'_blank');
    assert.equal(link[0],'http://app.test/admin/translations/edit?entityId=p1&projectId=pr1&type=product');
    assert.deepEqual(writes,[]);
    const lookup=phrase=>page.$eval('[data-guide-search]',(el,value)=>{
        el.value=value;
        el.dispatchEvent(new Event('input',{bubbles:true}));
    },phrase);
    await lookup('帮我把这个商品翻译成英文');
    assert.equal(await page.$eval('[data-guide-link]',a=>a.href),link[0]);
    for(const phrase of ['我想翻译这个商品标题为英文','帮我把这个商品翻译成英文并上架','翻译这个商品 SKU123']){
        await lookup(phrase);
        assert.equal(await page.$('[data-guide-link][target="_blank"]'),null);
    }
    await page.$eval('#adminMainContent .page-actions a[data-translate-entity]',a=>a.href='https://other.invalid/');
    await lookup('翻译这个商品');
    assert.equal(await page.$('[data-guide-link][target="_blank"]'),null);
    await page.goto(link[0]);
    const field='[name="texts"]';
    await page.type(field,'仅保留手工草稿');
    for(const [i,mode] of ['entity','all'].entries()){
        const form='.l10n-entity-ai form:has([name="mode"][value="'+mode+'"])';
        await page.click(form+' button[type=submit]');
        await show('.wb-confirm-ok');
        assert.equal(writes.length,i);
        await page.click('.wb-confirm-ok');
        await show(form+' [data-write-result] p');
        const [path,body]=writes[i];
        assert.equal(path,'/api/translations/ai');
        assert.equal(body.mode,mode);
        assert.equal(body.entityType,'product');
        assert.equal(body.entityId,'p1');
        assert.equal(body.projectId,'pr1');
        assert.equal(body.action,'enqueue');
        assert.equal(body.lang,mode==='entity'?'en-US':undefined);
        assert.equal(body.texts,undefined);
    }
    await page.click('[data-read-target="#l10n-project-progress"]');
    await show('#l10n-project-progress p');
    assert.equal(await page.$eval(field,el=>el.value),'仅保留手工草稿');
    assert.equal(writes.length,2);
    assert.deepEqual(errors,[]);
});

// 分段送达文档头，模拟浏览器准备首帧时还没收到主题声明的换页。
test('后台分段导航仅主内容入场，减少动效时直接切换', async t => {
    const theme = fs.readFileSync(path.resolve(__dirname,'../../../../../pkg/view/ui/assets/css/theme.min.css'),'utf8');
    const server = require('node:http').createServer((req, res) => {
        if (req.url === '/theme.css') {
            res.setHeader('Content-Type', 'text/css');
            return res.end(theme);
        }
        res.setHeader('Content-Type', 'text/html;charset=utf-8');
        res.write('<!doctype html><head><meta name="description" content="'+'x'.repeat(14000)+'">');
        setTimeout(() => res.end('<link rel="stylesheet" href="/theme.css"></head>'+
            '<div class="admin-layout"><main id="adminMainContent" class="admin-content">'+
            '<a href="'+(req.url === '/list' ? '/edit' : '/list')+'">换页</a></main></div>'), 90);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    t.after(() => server.close());
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    await page.evaluateOnNewDocument(() => {
        window.entries = [];
        addEventListener('animationstart', event => window.entries.push([event.target.id,event.animationName]));
    });
    await page.goto('http://127.0.0.1:'+server.address().port+'/list');
    for (const preference of ['no-preference','reduce']) {
        await page.emulateMediaFeatures([{name:'prefers-reduced-motion', value:preference}]);
        for (const target of ['/edit','/list']) {
            await Promise.all([page.waitForNavigation(), page.click('a')]);
            assert.equal(new URL(page.url()).pathname, target);
            const state = await page.evaluate(async () => {
                const main = document.querySelector('main');
                await Promise.all(main.getAnimations().map(animation => animation.finished));
                await new Promise(resolve => requestAnimationFrame(resolve));
                return {entries:window.entries, opacity:getComputedStyle(main).opacity};
            });
            assert.equal(state.opacity,'1');
            assert.deepEqual(state.entries, preference === 'reduce' ? [] : [['adminMainContent','admin-content-enter']]);
            assert.deepEqual(errors,[]);
        }
    }
    assert.doesNotMatch(theme, /@view-transition\b/);
});
