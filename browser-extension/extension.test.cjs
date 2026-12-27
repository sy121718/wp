const {test}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const home=require('node:os').homedir();
const puppeteer=require(process.env.GOWP_PUPPETEER_MODULE||path.join(home,'.dsh/profiles/desktop/node_modules/puppeteer-core'));
const extension=path.resolve(__dirname,'../tmp/browser-extension');
const chromium=process.env.GOWP_CHROME||path.join(home,'.cache/ms-playwright/chromium-1234/chrome-linux64/chrome');
test('工作台须主动连接，授权单页仅允许可见文本与经用户确认的同页操作',async t=>{
 const browser=await puppeteer.launch({executablePath:chromium,headless:true,pipe:true,enableExtensions:true,
   args:['--disable-background-networking','--no-proxy-server','--disable-dev-shm-usage','--disable-gpu'],protocolTimeout:25000});
 t.after(()=>browser.close());
 const id=await browser.installExtension(extension);
 const client=(await browser.extensions()).get(id);
 const root='chrome-extension://'+id+'/';
 const pageAt=async (url,body)=>{
   const page=await browser.newPage();
   page.setDefaultTimeout(5000);
   await page.setRequestInterception(true);
   page.on('request',r=>r.respond({contentType:'text/html; charset=utf-8',body:'<!doctype html><meta charset="utf-8">'+body}));
   await page.goto(url);return page;
 };
 async function popup(page,action){
    await page.bringToFront();
    const next=browser.waitForTarget(t=>t.url()===root+'popup.html',{timeout:5000});
    await client.triggerAction(page);
    const item=await (await next).asPage();
    item.setDefaultTimeout(5000);
    await item.waitForFunction(()=>document.getElementById('status').textContent!=='检查连接'||document.getElementById('message').textContent);
    if(action){
        const selector='#'+action;
        assert.equal(await item.$eval(selector,n=>n.hidden),false,await item.$eval('body',el=>el.innerText));
        await item.click(selector);
        await item.waitForFunction(sel=>!document.querySelector(sel).disabled,{},selector);
        assert.equal(await item.$eval(selector,n=>n.hidden),true,await item.$eval('body',el=>el.innerText));
    }
    const status=await item.$eval('body',n=>n.innerText);
    await item.close();return status;
 }
 const admin=await pageAt('http://127.0.0.1:4567/admin?tab=ai','<div data-wb-stream-url></div><details open data-wb-browser><input type="checkbox" data-wb-browser-use></details>');
 const target=await pageAt('https://example.org/public','<h1>公开标题</h1><div hidden>隐藏区域</div><p>访客说明</p><form><input value="PRIVATE"><p>账户资料</p></form><p>邮箱 alice@example.org</p><details><summary>查看尺寸</summary><p>尺寸范围</p></details><div style="height:2000px"></div>');
 await admin.evaluate(()=>{
    window.statusEvents=[];
    window.addEventListener('message',e=>{if(e.data?.from==='extension'&&e.data?.kind==='status')window.statusEvents.push(e.data)});
    window.ask=(kind,job)=>new Promise(resolve=>{
        const id=crypto.randomUUID();
        const timer=setTimeout(()=>resolve({timeout:true}),24000);
        const listen=e=>{
            if(e.data.from!=='extension'||e.data.id!==id)return;
            clearTimeout(timer);removeEventListener('message',listen);resolve(e.data);
        };
        addEventListener('message',listen);
        postMessage({channel:'gowp.local.browser.v1',from:'workbench',kind,id,job,turn:'b'.repeat(64)},location.origin);
    });
 });
 const ask=(kind,job)=>admin.evaluate((kind,job)=>window.ask(kind,job),kind,job);
 const job=(action,arg={})=>ask('job',{action,token:'a'.repeat(64),...arg});
 await popup(admin,'connect');
 assert.equal((await ask('status')).admin,'http://127.0.0.1:4567');
 assert.equal((await job('observe')).ok,false);
 assert.equal((await job('audit')).ok,false);
 assert.equal((await job('render',{width:10})).ok,false);
 const page=await job('render',{html:'<main><section style="height:960px;background:#fdeedb"><h1>Hello</h1></section></main>',width:390,height:844,limit:15000});
 assert.equal(page.ok,true);
 assert.match(page.result.png,/^iVBOR/);
 await admin.evaluate(()=>{
    window.framesReceived=[];
    addEventListener('message',({data:d})=>{
        if(d?.channel!=='gowp.local.browser.v1'||d.from!=='extension'||!['snapshotStart','snapshot','snapshotCancel'].includes(d.kind))return;
        window.framesReceived.push(d);
        if(d.kind!=='snapshotCancel')postMessage({channel:d.channel,from:'workbench',kind:'snapshotAck',id:d.id,ok:!window.rejectSnapshot,reason:window.rejectSnapshot?'busy':undefined},location.origin);
    })
 });

 await popup(target,'snapshot');
 const returned=await admin.evaluate(()=>window.framesReceived);
 assert.deepEqual(returned.map(m=>m.kind),['snapshotStart','snapshot']);
 assert.match(returned[0].id,/^[a-f0-9]{64}$/);
 assert.equal(returned[1].id,returned[0].id);
 assert.equal(returned[1].url,'https://example.org/public');
 const mime=Buffer.from(returned[1].data,'base64').toString();
 assert.match(mime,/^Snapshot-Content-Location: https:\/\/example.org\/public\r\n/);
 const doc=Buffer.from(mime.split('Content-Transfer-Encoding: base64\r\n\r\n')[1].split('\r\n--')[0],'base64').toString();
 assert.match(doc,/公开标题/);
 assert.doesNotMatch(doc,/PRIVATE|账户资料|隐藏区域|alice|<form|<script|尺寸范围/);
 assert.equal((await ask('status')).target,'');
 await popup(target,'grant');
 await admin.bringToFront();
 assert.equal((await ask('start')).ok,false);
 await admin.click('[data-wb-browser-use]');
 assert.equal((await ask('start')).ok,true);
 await admin.evaluate(()=>history.pushState({},'', '/admin?tab=ai&task=test-id'));
 await target.evaluate(()=>document.body.insertAdjacentHTML('beforeend',`
    <main><a href="#program">预约参观</a><a href="/trial">Try for free</a><a href="/info">相关资料</a>
    <a href="/account">立即购买</a><a href="/plans" data-private>咨询</a></main>
    <nav><a href="/contact">联系</a></nav><footer><a href="/download">下载</a></footer>
    <img width="60" height="40"><img width="60" height="40" alt=""><h2 style="opacity:0">PRIVATE</h2>
    <form><button>PRIVATE</button></form>`));
 const audited=await job('audit');
 assert.equal(audited.ok,true);
 assert.deepEqual(audited.result.audit.headings,[{level:1,text:'公开标题'}]);
 assert.deepEqual(audited.result.audit.actions,['预约参观','Try for free']);
 assert.equal(audited.result.audit.navLinks,1);
 assert.equal(audited.result.audit.images,2);
 assert.equal(audited.result.audit.missingAlt,1);
 assert.equal(audited.result.text,'');
 assert.equal(audited.result.confirmed,false);
 assert.doesNotMatch(JSON.stringify(audited),/PRIVATE|账户资料|隐藏区域|alice|访客说明/);
 assert.equal((await job('audit',{delta:80})).ok,false);
 const snapshot=await job('observe');
 assert.equal(snapshot.ok,true);
 assert.match(snapshot.result.text,/公开标题/);
 assert.doesNotMatch(JSON.stringify(snapshot.result),/PRIVATE|账户资料|隐藏区域|alice/);
 const link=snapshot.result.refs.find(r=>r.role==='summary');
 assert.ok(link);
 assert.equal((await job('click',{ref:'r00000000000000000000'})).ok,false);
 const rejected=browser.waitForTarget(t=>t.url().startsWith(root+'confirm.html#'),{timeout:5000});
 const requestDenied=job('click',{ref:link.ref});
 const denyDialog=await (await rejected).asPage();
 await denyDialog.waitForSelector('#approve:enabled',{timeout:5000});
 await denyDialog.click('#deny').catch(()=>{});
 assert.equal((await requestDenied).ok,false);
 assert.equal(await target.$eval('details',n=>n.open),false);
 const next=browser.waitForTarget(t=>t.url().startsWith(root+'confirm.html#') && t!==denyDialog.target(),{timeout:5000});
 const request=job('click',{ref:link.ref});
 const dialog=await (await next).asPage();
 await dialog.waitForSelector('#approve:enabled',{timeout:5000});
 assert.match(await dialog.$eval('body',n=>n.innerText),/查看尺寸/);
 await dialog.click('#approve').catch(()=>{});
 const clicked=await request;
 assert.equal(clicked.result?.confirmed,true);
 assert.equal(await target.$eval('details',n=>n.open),true);
 assert.equal((await job('scroll',{delta:901})).ok,false);
 assert.equal((await job('scroll',{delta:240})).ok,true);
 await ask('finish');
 assert.equal((await job('observe')).ok,false);
 assert.equal((await job('audit')).ok,false);
 await popup(target,'grant');
 await target.goto('https://example.org/other');
 await admin.waitForFunction(()=>window.statusEvents.at(-1)?.target==='');
 assert.equal((await ask('status')).target,'');
 const account=await pageAt('https://example.org/cart','<h1>购物车</h1>');
 assert.doesNotMatch(await popup(account),/这是公开页/);
 await popup(admin,'disconnect');
 assert.equal((await ask('status')).ok,false);
});
