const {test}=require('node:test');
const assert=require('node:assert/strict');
const path=require('node:path');
const fs=require('node:fs');
const os=require('node:os');
const https=require('node:https');
const {execFileSync}=require('node:child_process');
const {createHash,X509Certificate}=require('node:crypto');
const puppeteer=require(process.env.GOWP_PUPPETEER_MODULE||path.join(os.homedir(),'.dsh/profiles/desktop/node_modules/puppeteer-core'));
const chromium=process.env.GOWP_CHROME||path.join(os.homedir(),'.cache/ms-playwright/chromium-1234/chrome-linux64/chrome');
const extension=path.resolve(__dirname,'../tmp/browser-extension');
const pixel=Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEUlEQVR4nGNITUtvbm5hgFAAJUgFecmqi2gAAAAASUVORK5CYII=','base64');

test('公开快照只用现有文档和缓存，隔离私密内容、拒收、旧文档与服务工作线程',async t=>{
    const dir=fs.mkdtempSync(path.join(os.tmpdir(),'gowp-snapshot-'));
    t.after(()=>fs.rmSync(dir,{recursive:true,force:true}));
    const cert=path.join(dir,'cert.pem'),key=path.join(dir,'key.pem');
    execFileSync('openssl',['req','-x509','-newkey','rsa:2048','-nodes','-keyout',key,'-out',cert,'-days','1','-subj','/CN=public.example.org','-addext','subjectAltName=DNS:public.example.org'],{stdio:'ignore'});
    const pin=createHash('sha256').update(new X509Certificate(fs.readFileSync(cert)).publicKey.export({type:'spki',format:'der'})).digest('base64');
    const requests=[];
    const server=https.createServer({cert:fs.readFileSync(cert),key:fs.readFileSync(key)},(req,res)=>{
        requests.push(req.url);
        if(req.url==='/sw.js'){
            res.writeHead(200,{'Content-Type':'application/javascript'});
            return res.end('self.onactivate=e=>e.waitUntil(self.clients.claim());self.onfetch=e=>e.waitUntil(fetch("/intercepted"))');
        }
        if(req.url.endsWith('.png')){
            res.writeHead(200,{'Content-Type':'image/png','Cache-Control':req.url==='/lost.png'?'no-store':'public, max-age=3600'});
            return res.end(pixel);
        }
        res.writeHead(200,{'Content-Type':'text/html; charset=utf-8','Set-Cookie':'redacted=privateData; Secure; HttpOnly'});
        res.end(`<!doctype html><meta charset="utf-8"><title>公开页</title><style>
        .view{height:90px;background:url(/art.png)}.view:hover{box-shadow:0 2px 3px red}.view:hover img{transform:scale(1.05)}
        .missing{height:35px;background:url(/lost.png)}.note::after{content:"NEVER-RETURN"} .invisible{opacity:0}
        :is(.view,.missing){padding:8px}.story{height:180vh;view-timeline-name:--reading}
        .story p{opacity:0;animation:rise linear both;animation-timeline:--reading;animation-range:contain}
        @keyframes rise{0%{opacity:0}100%{opacity:1}}
        .site{--width:100%;--note:NEVER-RETURN;width:var(--width);overflow:hidden}
        .swiper-wrapper{display:flex;transform:translateX(-100%);height:350px}
        .swiper-slide{flex:0 0 100%;background:url(/art.png)}
        </style><h1>公开标题</h1><main><div class="view" data-secret-note="NEVER-RETURN">图文卡片</div><div class="missing">忙碌</div>
        <img src="/item.png" width="20" height="20"><img src="/item.png" width="24" height="24" alt="">
        <h2>可见副标题</h2><nav><a href="/products">产品</a></nav><button>查看产品</button><a href="/login?token=NEVER-RETURN">入口</a>
        <div class="note">公开信息</div><p>test@example.org</p><div class="invisible">NEVER-RETURN</div>
        <div data-private>NEVER-RETURN</div><aside style="position:absolute;left:-100vw">NEVER-RETURN</aside>
        <form><input value="NEVER-RETURN"><button>NEVER-RETURN</button></form><script>window.key="NEVER-RETURN"</script>
        <div class="site"><div class="swiper-wrapper">
            <div class="swiper-slide" inert aria-hidden="true"><a href="/avoid">NEVER-RETURN</a></div>
            <div class="swiper-slide">当前轮播图</div></div></div>
        <details><summary>查看</summary><p>NEVER-RETURN</p></details>
        <details open><summary>说明</summary><p>已展开的答复</p></details>
        <div style="height:150vh"></div><h3>滚动后内容</h3>
        <section class="story"><p>滚动后显示的文字</p></section></main>`);
    });
    await new Promise(r=>server.listen(0,'127.0.0.1',r));
    t.after(()=>server.close());
    const browser=await puppeteer.launch({executablePath:chromium,pipe:true,enableExtensions:true,headless:true,protocolTimeout:30000,
        args:['--disable-background-networking','--disable-dev-shm-usage','--no-proxy-server','--disable-gpu',
            '--ignore-certificate-errors-spki-list='+pin,'--host-resolver-rules=MAP public.example.org 127.0.0.1:'+server.address().port+', MAP * ~NOTFOUND']});
    t.after(()=>browser.close());
    const id=await browser.installExtension(extension);
    const client=(await browser.extensions()).get(id);
    async function popup(tab,action){
        await tab.bringToFront();
        const wait=browser.waitForTarget(t=>t.url()==='chrome-extension://'+id+'/popup.html',{timeout:5000});
        await client.triggerAction(tab);
        const page=await (await wait).asPage();
        page.setDefaultTimeout(8000);
        await page.waitForSelector('#'+action+':not([hidden])');
        const previous=await page.$eval('#message',n=>n.textContent);
        await page.focus('#'+action);await page.keyboard.press('Enter');
        await page.waitForFunction(previous=>document.querySelector('#message').textContent!==previous,{},previous);
        await page.waitForFunction(action=>!document.querySelector('#'+action).disabled,{},action);
        const message=await page.$eval('#message',n=>n.textContent);
        await page.close();
        return message;
    }
    const work=await browser.newPage();
    await work.setRequestInterception(true);
    work.on('request',r=>r.respond({contentType:'text/html',body:'<main data-wb-browser data-wb-stream-url><input type="checkbox" data-wb-browser-use></main>'}));
    await work.goto('http://127.0.0.1:4567/admin?tab=ai');
    await work.evaluate(()=>{
        globalThis.messages=[];
        addEventListener('message',({data:d})=>{
            if(d?.from!=='extension'||!['snapshotStart','snapshot','snapshotCancel'].includes(d.kind))return;
            messages.push(d);
            if(d.kind==='snapshotCancel'||window.ignore)return;
            const ok=d.kind!==window.reject;
            postMessage({channel:d.channel,from:'workbench',kind:'snapshotAck',id:d.id,ok,reason:ok?undefined:'busy'},location.origin);
        });
    });
    await popup(work,'connect');
    const target=await browser.newPage();
    await target.goto('https://public.example.org/inspect',{waitUntil:'networkidle0'});
    const before=requests.slice();
    await work.evaluate(()=>window.reject='snapshotStart');
    assert.match(await popup(target,'snapshot'),/正忙/);
    assert.deepEqual(await work.evaluate(()=>messages.map(m=>m.kind)),['snapshotStart']);
    await work.evaluate(()=>{window.reject='';messages=[]});
    assert.match(await popup(target,'snapshot'),/已暂存/);
    const result=await work.evaluate(()=>messages.at(-1));
    assert.equal(result.kind,'snapshot');
    const mhtml=Buffer.from(result.data,'base64').toString();
    const pieces=mhtml.split(/Content-Transfer-Encoding: base64\r\n\r\n/).slice(1).map(m=>Buffer.from(m.split('\r\n--')[0],'base64'));
    const text=pieces.slice(0,2).join(' ');
    assert.match(text,/公开标题/);assert.match(text,/滚动后内容/);assert.match(text,/:hover/);
    assert.equal((text.match(/class="swiper-slide/g)||[]).length,2);
    assert.match(text,/当前轮播图/);
    assert.match(text,/已展开的答复/);
    assert.match(text,/滚动后显示的文字/);
    assert.match(text,/animation-timeline:--rf/);
    assert.doesNotMatch(text,/avoid|NEVER-RETURN|privateData|redacted|test@example|<script|<form|token=/);
    assert.ok(mhtml.includes('Content-Location: https://public.example.org/item.png'),result.resources+' 张图片');
    assert.ok(mhtml.includes('Content-Location: https://public.example.org/art.png'),'应命中已缓存的 CSS 背景图');
    assert.doesNotMatch(mhtml,/Content-Location: .*lost.png/);
    assert.equal(result.resources,2);
    assert.equal(result.missing,1);
    assert.deepEqual(requests,before,'缓存未命中不能回源');
    await work.evaluate(()=>{window.reject='snapshot';messages=[]});
    assert.match(await popup(target,'snapshot'),/正忙/);
    await work.evaluate(()=>{window.reject='';messages=[]});
    await work.evaluate(()=>{window.ignore=true});
    const pending=popup(target,'snapshot').catch(()=>null);
    await work.waitForFunction(()=>messages.at(-1)?.kind==='snapshotStart',{polling:40,timeout:4500});
    await target.evaluate(()=>history.pushState({},'', '/changed'));
    await work.waitForFunction(()=>messages.at(-1)?.kind==='snapshotCancel',{polling:40,timeout:4000});
    await pending;
    assert.deepEqual(await work.evaluate(()=>messages.map(m=>m.kind)),['snapshotStart','snapshotCancel']);
    await target.goto('https://public.example.org/inspect',{waitUntil:'networkidle0'});
    await work.evaluate(()=>{window.ignore=false;messages=[]});
    await target.evaluate(async()=>{await navigator.serviceWorker.register('/sw.js');await navigator.serviceWorker.ready});
    await target.waitForFunction(()=>navigator.serviceWorker.controller!=null);
    const next=requests.slice();
    assert.match(await popup(target,'snapshot'),/已暂存/);
    assert.equal(await work.evaluate(()=>messages.at(-1).resources),1);
    assert.deepEqual(requests,next,'禁止由服务工作线程截取缓存查询');
    await work.evaluate(()=>{messages=[]});
    await target.evaluate(()=>document.body.insertAdjacentHTML('beforeend','<input type="password">'));
    assert.match(await popup(target,'snapshot'),/无法取得/);
    assert.equal(await work.evaluate(()=>messages.length),0);
});
