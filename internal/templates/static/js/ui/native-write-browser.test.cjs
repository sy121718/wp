const { test } = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

// 直接加载生产入口，验证无 HTMX 时控件注册顺序、请求编码和交换时序。
test('后台原生写入与组合更新', async t => {
    const calls = [];
    let stream;
    const server = http.createServer(async (req,res) => {
        const url = new URL(req.url, 'http://localhost');
        if (url.pathname === '/api/livechat/stream') {
            res.writeHead(200, {'Content-Type':'text/event-stream'});
            stream = res;
            res.write(': ready\n\n');
            return;
        }
        let body = '';
        for await (const part of req) body += part;
        const route = url.pathname;
        calls.push({route, body, headers:req.headers});
        if (url.searchParams.has('delay')) await new Promise(resolve => setTimeout(resolve, 250));
        res.setHeader('Content-Type','text/html; charset=utf-8');
        if (route === '/') return res.end('<!DOCTYPE html><title>后台</title>');
        if (route === '/fail') {
            res.statusCode = 403;
            return res.end('<div role="alert" data-ui-error>拒绝<div id="side" data-write-oob="innerHTML">错误</div></div>');
        }
        if (route === '/detail') return res.end('<section data-livechat-conv-id="42" data-livechat-src="/detail"><em>新状态</em><div class="livechat-messages">新消息</div><textarea name="content"></textarea></section>');
        if (route === '/private') return res.end('<span role="status"><b data-wb-private>一次性口令</b></span>');
        if (route === '/regions') {
            const side = '<input id="side" data-write-oob="outerHTML" value="新版本">';
            const extra = '<div id="extra" data-write-oob="innerHTML"><b>更新</b></div>';
            const invalid = {
                missing:side,
                duplicate:side+side,
                other:side+extra.replace('extra','outside'),
                nested:side+'<div>'+extra+'</div>',
                event:side+extra.replace('<b>','<b onclick="window.bad=1">'),
                script:side+extra+'<script>window.bad=1</script>',
                swap:side+extra.replace('innerHTML','delete'),
            };
            return res.end('<p role="status"><span data-wb-private>一次性令牌</span></p>'+(invalid[url.searchParams.get('bad')] ?? side+extra));
        }
        if (route === '/loop') return res.end('<form method="post" data-write data-write-auto action="/unwanted" data-write-target="this" data-write-swap="outerHTML"></form>');
        return res.end('<p role="status">完成</p>');
    });
    await new Promise(resolve => server.listen(0,'127.0.0.1',resolve));
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true,args:['--no-sandbox','--disable-gpu']});
    t.after(async () => {
        stream?.end();
        await browser.close();
        server.close();
    });
    const errors = [];
    async function setup(t, html) {
        const p = await browser.newPage();
        t.after(() => p.close());
        p.on('pageerror', error => errors.push(error.message));
        await p.goto('http://127.0.0.1:'+server.address().port);
        // 首次打开本地空白页沿用浏览器导航超时，交互从装载夹具起按原时限验收。
        p.setDefaultTimeout(4500);
        await p.setContent('<meta name="csrf-token" content="meta"><div data-request-progress hidden></div>'+html);
        await p.evaluate(() => {
            window.doneCount = window.savedCount = 0;
            document.addEventListener('wb:request-end', () => doneCount++);
            document.addEventListener('write:success', () => savedCount++);
        });
        await p.addScriptTag({path:path.join(__dirname, 'admin-ui.bundle.min.js')});
        assert.equal(await p.evaluate(() => typeof window.htmx), 'undefined');
        return p;
    }
    const done = (p,n) => p.waitForFunction(n => doneCount === n, {}, n);
    await t.test('首屏评分与动态评分各提交一次，可手工重试，响应不能递归自提交',async t => {
        const auto = '<form data-write data-write-auto action="/score" method="post" data-write-target="result" data-write-swap="innerHTML"><button>评分</button><div data-write-result></div><div data-write-status hidden></div></form>';
        const p = await setup(t,auto);
        await done(p,1);
        await p.evaluate(auto => {
            document.body.insertAdjacentHTML('beforeend',auto);
            for(let i=0;i<2;i++) document.dispatchEvent(new CustomEvent('wb:rescan',{detail:{el:document.body}}));
        },auto);
        await done(p,2);
        await p.click('form button');
        await done(p,3);
        assert.equal(calls.filter(c=>c.route==='/score').length,3);
        await p.evaluate(()=>{const f=document.querySelector('form'); f.action='/loop'; f.requestSubmit();});
        await done(p,4);
        assert.equal(await p.evaluate(()=>savedCount),3);
        assert.equal(calls.some(c=>c.route==='/unwanted'),false);
    });
    await t.test('确认后只携带指定字段，跨表单保留重复值和当前令牌，缺失来源直接拒绝',async t => {
        const p = await setup(t,`<form id="list"><input name="ids" value="1"><input name="ids" value="2"><input disabled name="ids" value="3"><input name="csrf_token" value="other"></form>
            <form id="fields"><input name="secret" value="never"></form><input name="remark" form="fields" value="note">
            <form id="send" data-write method="post" action="/bulk" data-write-include="list fields:remark" data-write-target="result" data-write-swap="innerHTML">
            <input name="csrf_token" value="mine"><p data-write-status hidden></p><div data-write-result></div></form>
            <button form="send" type="submit" name="intent" value="go" data-confirm="确认？">确定</button>`);
        await p.click('[form=send]'); await p.click('.wb-confirm-cancel');
        await p.waitForSelector('dialog:not([open])');
        assert.equal(calls.some(c=>c.route==='/bulk'),false);
        await p.click('[form=send]'); await p.click('.wb-confirm-ok');
        await done(p,1);
        const requests = calls.filter(c=>c.route==='/bulk');
        assert.equal(requests.length,1);
        assert.equal(requests[0].headers['x-csrf-token'],'mine');
        assert.deepEqual([...new URLSearchParams(requests[0].body)],[['csrf_token','mine'],['intent','go'],['ids','1'],['ids','2'],['remark','note']]);
        await p.evaluate(()=>{document.querySelector('#list').remove();send.requestSubmit();});
        await p.waitForSelector('[data-write-status]:not([hidden])');
        assert.equal(calls.filter(c=>c.route==='/bulk').length,1);
    });
    await t.test('独立提交按钮要求 POST，空动作与异常覆盖不发送',async t => {
        const p = await setup(t,`<form data-write id="ops" method="post"><button id="go" formaction="/command" formmethod="post" data-write-target="#out" data-write-swap="innerHTML">执行</button><div data-write-status hidden></div></form><div id="out"></div>`);
        await p.evaluate(()=>{
            ops.requestSubmit();
            go.setAttribute('formmethod','get'); ops.requestSubmit(go);
            go.setAttribute('formmethod','post'); ops.method='get'; ops.requestSubmit(go);
            ops.method='post';
            ops.dataset.confirm='父表单确认';
        });
        assert.equal(calls.some(c=>c.route==='/command'),false);
        await p.click('#go');
        await done(p,1);
        assert.equal(calls.filter(c=>c.route==='/command').length,1);
        assert.equal(await p.$eval('#out',node=>node.textContent),'完成');
    });
    await t.test('抽屉按钮提交外部表单，错误留在抽屉，关闭后忽略迟到响应',async t => {
        const p=await setup(t,`<form id="article"><input name="title" value="草稿"></form>
            <form id="score" method="post" action="/status" data-write data-write-target="#result" data-write-swap="innerHTML" data-write-include="article" hidden>
                <p data-write-status hidden></p>
            </form>
            <div id="panel" data-drawer aria-hidden="false"><div data-write-host><p id="local" data-write-status hidden></p>
                <button type="submit" form="score">评分</button></div>
                <div id="result">原内容</div></div>`);
        await p.evaluate(()=>{score.action='/fail';score.requestSubmit(document.querySelector('button[form=score]'));});
        await done(p,1);
        assert.deepEqual(await p.evaluate(()=>[local.hidden,score.querySelector('p').hidden,result.textContent]),[false,true,'原内容']);
        await p.evaluate(()=>{
            score.action='/scoring?delay';
            score.requestSubmit(document.querySelector('button[form=score]'));
            panel.setAttribute('aria-hidden','true');
        });
        await done(p,2);
        assert.equal(new URLSearchParams(calls.find(c=>c.route==='/scoring').body).get('title'),'草稿');
        assert.deepEqual(await p.evaluate(()=>[savedCount,result.textContent]),[0,'原内容']);
    });
    await t.test('原生成功事件默认仅通知宿主，显式主题快照保留提交值且不含令牌',async t => {
        const p=await setup(t,`<form id="theme" data-write method="post" action="/theme?delay" data-write-target="result" data-write-swap="innerHTML">
            <input name="csrf_token" value="private"><input name="color" value="red"><div data-write-result></div></form>`);
        await p.evaluate(()=>{
            window.sent=[];
            document.addEventListener('write:success',e=>{const {owner,...rest}=e.detail;sent.push(rest);});
            theme.requestSubmit();
        });
        await done(p,1);
        await p.evaluate(()=>{
            theme.dataset.writeSnapshot='';
            theme.requestSubmit();
            theme.elements.color.value='green';
        });
        await done(p,2);
        await p.evaluate(()=>{
            theme.insertAdjacentHTML('beforeend','<input name="secret" type="password" value="protected">');
            theme.requestSubmit();
        });
        await done(p,3);
        assert.deepEqual(await p.evaluate(()=>sent),[{}, {requestBody:'color=red'}, {}]);
    });
    await t.test('多个目标全部验证后才交换，拒绝部分更新，较新的单区写入使整批旧响应失效',async t => {
        const p = await setup(t,`<form id="batch" method="post" data-write action="/regions" data-write-regions="side extra" data-write-target="#main" data-write-swap="innerHTML"><div data-write-status hidden></div></form>
            <form id="fresh" method="post" data-write action="/newer" data-write-target="#extra" data-write-swap="innerHTML"></form>
            <div id="main">原值</div><input id="side" value="旧版本"><div id="extra">原列表</div><div id="outside">不要改</div>`);
        await p.evaluate(()=>{window.messages=[];WBUI.toast=text=>messages.push(text);});
        const snapshot = () => p.evaluate(()=>[main.textContent,side.value,extra.textContent,outside.textContent,savedCount]);
        let n=0;
        for(const url of ['/fail', ...['missing','duplicate','other','nested','event','script','swap'].map(k=>'/regions?bad='+k)]) {
            await p.evaluate(url=>{batch.action=url;batch.requestSubmit();},url);
            await done(p,++n);
            assert.deepEqual(await snapshot(),['原值','旧版本','原列表','不要改',0],url);
            assert.equal(await p.$eval('[data-write-status]',el=>el.hidden),false);
        }
        await p.evaluate(()=>{batch.action='/regions?delay';batch.requestSubmit(); fresh.requestSubmit();});
        await done(p,n+=2);
        assert.deepEqual(await snapshot(),['原值','旧版本','完成','不要改',1]);
        await p.evaluate(()=>{batch.action='/regions'; batch.requestSubmit();});
        await done(p,++n);
        assert.deepEqual(await snapshot(),['一次性令牌','新版本','更新','不要改',2]);
        assert.equal(await p.$('[data-write-oob]'),null);
        await p.evaluate(()=>{fresh.action='/private';fresh.requestSubmit();});
        await done(p,++n);
        assert.equal(await p.evaluate(()=>messages.some(text=>text.includes('一次性'))),false);
    });
    await t.test('删除只有成功时移除目标，失败时恢复按钮',async t => {
        const p = await setup(t,`<section id="card"><form id="del" method="post" action="/fail" data-write data-write-target="#card" data-write-swap="delete"><button>删除</button><div data-write-status hidden></div></form></section>`);
        await p.click('#del button');await done(p,1);
        await p.waitForSelector('#del button:enabled');
        assert.equal(await p.evaluate(()=>savedCount),0);
        await p.evaluate(()=>{del.action='/delete';del.requestSubmit();});
        await done(p,2);
        assert.equal(await p.$('#card'),null);
        assert.equal(await p.evaluate(()=>savedCount),1);
    });
    await t.test('客服 SSE 只刷新当前会话，有草稿时仅更新消息', async t => {
        const p=await setup(t,`<div id="livechat-workbench" data-project-id="1"><div id="livechat-detail">
            <section data-livechat-conv-id="42" data-livechat-src="/detail"><em>旧状态</em><div class="livechat-messages">原消息</div><textarea name="content"></textarea></section>
            </div></div>`);
        const connected=p.waitForResponse(r=>r.url().includes('/api/livechat/stream'));
        await p.addScriptTag({path:path.join(__dirname,'livechat_inbox.js')});
        await connected;
        stream.write('data: {"conversationId":"other"}\n\ndata: {"conversationId":"42"}\n\n');
        await done(p,1);
        assert.equal(await p.$eval('em',el=>el.textContent),'新状态');
        await p.type('textarea','草稿');
        await p.$eval('.livechat-messages',el=>el.textContent='等待');
        stream.write('event: status\ndata: {"conversationId":"42"}\n\n');
        await done(p,2);
        assert.equal(await p.$eval('textarea',el=>el.value),'草稿');
        assert.equal(await p.$eval('.livechat-messages',el=>el.textContent),'新消息');
        assert.equal(calls.filter(c=>c.route==='/detail').length,2);
    });
    assert.deepEqual(errors,[]);
});
