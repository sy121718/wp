const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const {execFileSync} = require('node:child_process');
const dir = fs.mkdtempSync(path.join(require('node:os').tmpdir(), 'ai-fab-'));
test.after(() => fs.rmSync(dir, {recursive:true, force:true}));
test.before(() => execFileSync('go', ['test', '-count=1', './public/test/viewtest/templates', '-run', '^TestAIFabPermissions$'], {
    cwd:path.resolve(__dirname, '../../../../..'), env:{...process.env, GOWP_AI_FAB_FIXTURE:dir}, stdio:'inherit'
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
        if (['admin-ui.bundle.min.js','ai-fab.js','ai-stream.js'].includes(name))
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
    stream = 'data: {"kind":"action_confirm","actionConfirm":{"actionId":"abc","method":"POST","path":"/pages","summary":"写入","wouldAffectCount":2,"previewUrl":"/preview"}}\n\ndata: {"kind":"done","answer":"请确认"}\n\n';
    await send();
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
        if(['admin-ui.bundle.min.js','ai-fab.js','ai-stream.js'].includes(file))return req.respond({contentType:'application/javascript',body:fs.readFileSync(path.join(__dirname,file))});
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
