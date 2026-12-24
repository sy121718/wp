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

async function start(t, markup, files) {
    const server = http.createServer((req,res) => {
        res.writeHead(200, {'Content-Type':'text/html; charset=utf-8'});
        res.end('<!doctype html><html><body>' + markup + '</body></html>');
    });
    await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
    t.after(()=>server.close());
    const browser = await puppeteer.launch({executablePath:CHROME, headless:true,args:['--no-sandbox','--disable-gpu']});
    t.after(()=>browser.close());
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', err=>errors.push(err.message));
    t.after(()=>assert.deepEqual(errors,[]));
    await page.goto('http://127.0.0.1:'+server.address().port+'/');
    // 故意忽略 AbortSignal，模拟取消到达时响应已经入队。
    await page.evaluate(()=>{
        window.queue = [];
        window.signals = [];
        window.fetch = (url, init) => {
            signals.push(init?.signal);
            return new Promise(resolve=>queue.push((body, type='text/html')=>resolve(new Response(body,{
                headers:{'Content-Type':type,'X-Request-Id':'trace-1'}
            }))));
        };
    });
    for (const name of files) await page.addScriptTag({path:path.join(UI_SRC,name+'.js')});
    page.setDefaultTimeout(4000);
    return page;
}

test('后台并发、抽屉作废与脱敏的请求时间线',{skip:skipReason},async t=>{
    const page = await start(t,`
      <button id="first" data-read-src="/slow?value=SECRET" data-read-target="#result">1</button>
      <button id="second" data-read-src="/fast" data-read-target="#result">2</button>
      <div id="result"></div>
      <button id="open" data-drawer-open data-drawer-src="/drawer">3</button>
      <div data-drawer-mask hidden></div>
      <aside data-drawer data-write-host hidden aria-hidden="true">
        <button type="button" data-drawer-close>close</button>
        <div data-write-status hidden></div>
        <div id="panel" data-drawer-body></div>
      </aside>`,['interaction-debug','_util','primitives','request','tabs','read','drawer','index']);
    assert.equal(await page.evaluate(()=>typeof window.htmx),'undefined');
    await page.click('#first');
    await page.waitForFunction(()=>queue.length===1);
    await page.click('#second');
    await page.waitForFunction(()=>queue.length===2);
    await page.evaluate(()=>queue[1]('<p>新结果</p>'));
    await page.waitForFunction(()=>document.querySelector('#result').textContent==='新结果');
    await page.evaluate(()=>queue[0]('<p>SECRET</p>'));
    await page.waitForFunction(()=>interactionDebug.records().filter(x=>x.stage==='finish').length===2);
    assert.equal(await page.$eval('#result',el=>el.textContent),'新结果');
    await page.click('#open');
    await page.waitForFunction(()=>queue.length===3);
    await page.click('[data-drawer-close]');
    assert.equal(await page.evaluate(()=>signals[2].aborted),true);
    await page.evaluate(()=>queue[2]('<form data-drawer-fragment>SECRET</form>'));
    await page.waitForFunction(()=>interactionDebug.records().filter(x=>x.stage==='finish').length===3);
    assert.equal(await page.$eval('#panel',el=>el.childElementCount),0);
    const log = await page.evaluate(()=>interactionDebug.records());
    assert.ok(log.some(e=>e.stage==='discarded'));
    assert.ok(log.some(e=>e.stage==='stale'));
    assert.ok(log.some(e=>e.requestID==='trace-1'&&e.status===200));
    assert.equal(JSON.stringify(log).includes('SECRET'),false);
    assert.equal(await page.$$eval('[aria-busy=true]',els=>els.length),0);
});

test('集合翻页保留静态地址，退回后忽略迟到响应和非法类型',{skip:skipReason},async t=>{
    const page = await start(t,`
      <div class="sky-loop-paged" data-sky-loop-endpoint="/items">
        <div class="sky-loop-page" id="p1">静态一</div>
        <div class="sky-loop-page" id="p2">静态二</div>
        <nav class="sky-loop-pager"><a href="#p1" data-loop-page="/items?page=1">1</a>
        <a href="#p2" data-loop-page="/items?page=2">2</a></nav>
      </div>`,['site-loop']);
    await page.click('a[href="#p1"]');
    await page.waitForFunction(()=>queue.length===1);
    await page.click('a[href="#p2"]');
    await page.waitForFunction(()=>queue.length===2);
    await page.evaluate(()=>{
        queue[1]('<div id="p2" class="sky-loop-page"><p>最新</p></div>');
        queue[0]('<div id="p1" class="sky-loop-page"><p>迟到</p></div>');
    });
    await page.waitForFunction(()=>document.querySelector(':target').textContent==='最新');
    await page.goBack();
    await page.waitForFunction(()=>queue.length===3);
    await page.evaluate(()=>queue[2]('<div id="p1" class="sky-loop-page"><p>错误</p></div>','application/json'));
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>resolve())));
    assert.equal(new URL(page.url()).hash,'#p1');
    assert.equal(await page.$eval(':target',el=>el.textContent),'静态一');
});

test('手动挂载与扫描共用实例，卸载中断拖动、标尺和长按，支持同节点重挂', {skip:skipReason}, async t => {
    const page = await start(t, `<section id="host">
        <label data-wb-scrub-for="num">数值</label><input id="num" value="5">
        <input type="range" class="wb-range">
        <div data-wb-stepper><button data-stepper-inc>+</button><input value="1"></div>
    </section>`, ['_util', 'scrub', 'vernier']);
    const result = await page.evaluate(async () => {
        const host = document.querySelector('#host'), input = host.querySelector('#num');
        const handle = host.querySelector('label'), slider = host.querySelector('.wb-range');
        const step = host.querySelector('[data-wb-stepper] input');
        let changes = 0;
        step.addEventListener('change', () => changes++);
        const fire = (target, type, x = 0) => target.dispatchEvent(new PointerEvent(type, {clientX:x, button:0}));
        const tipCount = () => document.querySelectorAll('.wb-vernier-tip').length;
        const old = WBUI.scrub.attach(input, {handle});
        const oldSlider = WBUI.vernier.attach(slider);
        WBUI.scan(host);
        fire(handle, 'pointerdown');
        fire(window, 'pointermove', 30);
        fire(slider, 'pointerdown');
        fire(host.querySelector('button'), 'pointerdown');
        const before = [input.value, tipCount(), step.value];
        WBUI.dispose(host);
        fire(window, 'pointermove', 60);
        await new Promise(resolve => setTimeout(resolve, 480));
        const after = [input.value, tipCount(), step.value, changes, document.documentElement.hasAttribute('data-wb-scrubbing')];
        WBUI.scan(input);
        WBUI.scan(slider);
        old(); oldSlider();
        fire(input, 'pointerdown');
        fire(window, 'pointermove', 30);
        fire(slider, 'pointerdown');
        const again = [input.value, tipCount()];
        WBUI.dispose(host);
        return {before, after, again};
    });
    assert.deepEqual(result, {before:['10',1,'2'], after:['10',0,'2',0,false], again:['15',1]});
});

test('调试按需开启，仅记录请求和控件异常分类，限制条数并可清空', {skip:skipReason}, async t => {
    const page = await start(t, '<div id="out">SECRET</div>', ['_util', 'request']);
    assert.equal(await page.evaluate(() => typeof window.interactionDebug), 'undefined');
    await page.addScriptTag({path:path.join(UI_SRC, 'interaction-debug.js')});
    const result = await page.evaluate(async () => {
        const target = document.getElementById('out');
        const request = () => WBUI.writeBase.request({
            method:'GET', action:'/read?token=SECRET', target, onError() {}
        });
        window.fetch = async () => { throw new Error('SECRET'); };
        await request();
        window.fetch = async () => new Response('SECRET', {headers:{
            'Content-Type':'application/json', 'X-Request-Id':'SECRET/private'
        }});
        await request();
        window.fetch = async () => new Response('<div data-ui-error>SECRET</div>', {
            status:403, headers:{'Content-Type':'text/html'}
        });
        await request();
        window.fetch = async () => {
            target.remove();
            return new Response('<p>SECRET</p>', {headers:{'Content-Type':'text/html'}});
        };
        await request();
        WBUI.register(() => { throw new Error('SECRET'); });
        const errors = WBUI.scan(target);
        const trace = interactionDebug.begin('SECRET');
        trace('SECRET');
        trace('failed', target, target, 'SECRET');
        const entries = interactionDebug.records();
        const frozen = entries.every(Object.isFrozen);
        for (let i = 0; i < 201; i++) trace('response', 200);
        const size = interactionDebug.records().length;
        interactionDebug.clear();
        return {entries, frozen, size, remaining:interactionDebug.records().length, errors:errors.length};
    });
    assert.equal(JSON.stringify(result).includes('SECRET'), false);
    assert.equal(result.errors, 1);
    assert.equal(result.frozen, true);
    assert.equal(result.size, 200);
    assert.equal(result.remaining, 0);
    assert.deepEqual(result.entries.filter(e=>e.reason).map(e=>e.reason), ['network','content-type','http','detached']);
    assert.equal(result.entries.filter(e=>e.stage==='control-error').length, 1);
    for (const id of [1,2,3,4]) {
        const stages = result.entries.filter(e=>e.id===id).map(e=>e.stage);
        assert.deepEqual(stages, ['start', ...(id===1 ? [] : ['response']), id===4 ? 'stale' : 'failed', 'finish']);
    }
});

test('后台真实入口首屏按需加载一次微图表，新增根节点可直接增强', {skip:skipReason}, async t => {
    const chart = '<span data-wb-sparkline data-points="1,4,2"><svg class="stat-spark-svg"></svg></span>';
    const page = await start(t, '<meta name="asset-version" content="chart-v1">' + chart + chart, []);
    const imports = [];
    await page.setRequestInterception(true);
    page.on('request', req => {
        const url = new URL(req.url());
        if (url.pathname !== '/static/js/ui/micro_charts.js') return req.continue();
        imports.push(url.pathname + url.search);
        return req.respond({contentType:'text/javascript', body:fs.readFileSync(path.join(UI_SRC, 'micro_charts.js'))});
    });
    const bundle = path.resolve(UI_SRC, '../../../../../../internal/templates/static/js/ui/admin-ui.bundle.min.js');
    await page.addScriptTag({path:bundle});
    await page.waitForFunction(() => document.querySelectorAll('.stat-spark-dot').length === 2);
    await page.evaluate(html => document.body.insertAdjacentHTML('beforeend', html), chart);
    await page.waitForFunction(() => document.querySelectorAll('.stat-spark-dot').length === 3);
    assert.deepEqual(await page.evaluate(() => {
        WBUI.scan();
        return Array.from(document.querySelectorAll('[data-wb-sparkline]'), el => el.querySelectorAll('.stat-spark-dot').length);
    }), [1, 1, 1]);
    assert.deepEqual(imports, ['/static/js/ui/micro_charts.js?v=chart-v1']);
});

test('原生操作只接受明确的 Action，字段、明细和成功反馈不替换片段', {skip:skipReason}, async t => {
    const page = await start(t, `
      <meta name="csrf-token" content="token"><div data-request-progress data-msg-error="Please retry"></div>
      <section id="panel"><form method="post" data-write action="/save" data-write-target="result" data-write-swap="innerHTML">
      <div data-write-result>keep</div><p data-write-status hidden></p>
      <div class="form-field"><input name="title" value="draft" aria-describedby="hint">
      <p class="form-error" id="title-error" hidden></p></div><button>submit</button></form></section>
      <div id="rows">existing</div>`, ['_util','interaction-debug','request','native-form']);
    await page.evaluate(() => {
        window.successes = 0; window.swaps = 0; window.notes = [];
        document.addEventListener('write:success', () => successes++);
        document.addEventListener('wb:before-swap', () => swaps++);
        WBUI.toast = (message, opts) => notes.push([opts.type, message]);
        window.form = document.querySelector('form');
        window.box = form.querySelector('[data-write-status]');
        window.field = form.querySelector('input');
        window.send = (body, status = 200, marker = '1', type = 'application/json; charset=utf-8') => new Promise(resolve => {
            window.fetch = () => Promise.resolve(new Response(JSON.stringify(body), {status, headers:{
                'Content-Type':type, ...(marker ? {'X-UI-Action':marker} : {})
            }}));
            document.addEventListener('wb:request-end', () => setTimeout(resolve, 0), {once:true});
            form.requestSubmit();
        });
    });
    const bad = '<img src=x onerror=alert(1)>';
    const failure = await page.evaluate(async bad => {
        await send({code:422, message:'Invalid', data:{fields:{title:bad}, items:[{id:'4',name:'B',message:'Rejected'}]}},422);
        return [successes,swaps,field.value,document.activeElement===field,field.getAttribute('aria-invalid'),
            field.getAttribute('aria-describedby'),document.querySelector('.form-error').textContent,
            box.textContent,document.querySelectorAll('img').length,notes.length];
    }, bad);
    assert.deepEqual(failure.slice(0,7), [0,0,'draft',true,'true','hint title-error',bad]);
    assert.match(failure[7], /Invalid.*B.*Rejected/s);
    assert.deepEqual(failure.slice(8), [0,0]);
    assert.deepEqual(await page.evaluate(() => {
        field.dispatchEvent(new Event('input',{bubbles:true}));
        return [field.hasAttribute('aria-invalid'),field.getAttribute('aria-describedby'),document.querySelector('.form-error').hidden];
    }), [false,'hint',true]);
    const rejected = await page.evaluate(async () => {
        const good = {code:200,message:'done'};
        for (const args of [[good,200,''],[good,200,'0'],[good,200,'1','text/html'],[good,422],
            [{...good,data:null}],[{code:200,message:' '}],[{...good,data:{next:'/bad'}}],[{...good,data:{fields:{title:'no'}}}],
            [{...good,data:{items:[{message:1}]}}],[{...good,html:'<b>bad</b>'}]]) await send(...args);
        for (const [key, value] of [['target','#rows'],['swap','outerHTML'],['nav','a'],['regions','rows']]) {
            const name = 'data-write-' + key;
            const old = form.getAttribute(name);
            form.setAttribute(name,value);
            await send(good);
            if (old) form.setAttribute(name,old); else form.removeAttribute(name);
        }
        return [successes,swaps,document.querySelector('#rows').textContent,box.textContent];
    });
    assert.deepEqual(rejected,[0,0,'existing','Please retry']);
    const accepted = await page.evaluate(async bad => {
        notes.length = 0;
        await send({code:200,message:'saved'});
        form.dataset.writeFeedback = 'inline';
        await send({code:201,message:bad},201);
        const inline = [box.hidden,box.textContent,box.querySelector('img') === null];
        form.dataset.writeFeedback = 'silent';
        form.dataset.writeClose = '#panel';
        await send({code:200,message:'silent'});
        return [successes,swaps,notes,inline,box.hidden,document.querySelector('#panel').hidden,
            form.querySelector('[data-write-result]').textContent,field.value];
    },bad);
    assert.deepEqual(accepted,[3,0,[['success','saved']],[false,bad,true],true,true,'keep','draft']);
});

test('访客 Action 仅轮换当前会话凭证，丢弃过期结果；批量失败无错误区时可逐项阅读', {skip:skipReason}, async t => {
    const page = await start(t, `
        <form method="post" data-write action="/save" data-write-target="result" data-write-feedback="silent"
              data-write-swap="innerHTML" data-write-session="visitor"><div data-write-result>keep</div><button>OK</button></form>`,
        ['_util','request','native-form','confirm']);
    const facts = await page.evaluate(async () => {
        const form = document.querySelector('form');
        const session = window.WPSiteSession = {csrfToken:'one'};
        const calls = [];
        let successes = 0;
        document.addEventListener('write:success', () => successes++);
        const submit = async (code, data, changeSession = false) => {
            let answer;
            window.fetch = (_, opts) => new Promise(resolve => {
                calls.push(opts.headers['X-CSRF-Token']);
                answer = resolve;
            });
            const end = new Promise(resolve => document.addEventListener('wb:request-end', () => setTimeout(resolve,0), {once:true}));
            form.requestSubmit();
            form.requestSubmit();
            if (changeSession) window.WPSiteSession = {csrfToken:'new'};
            answer(new Response(JSON.stringify({code, message:'Feedback', data}), {status:code, headers:{
                'Content-Type':'application/json','X-UI-Action':'1','X-CSRF-Token':'rotated'
            }}));
            await end;
        };
        await submit(200);
        await submit(200,undefined,true);
        await submit(409,{items:[{id:'77',message:'<b>first</b>'},{name:'other',message:'second'}]});
        const dialog = document.querySelector('dialog[open]');
        return [successes,calls,session.csrfToken,window.WPSiteSession.csrfToken,
            dialog?.textContent,dialog?.querySelector('b') === null,form.textContent];
    });
    assert.deepEqual(facts.slice(0,4), [1,['one','rotated','new'],'rotated','rotated']);
    assert.match(facts[4], /77.*<b>first<\/b>.*other.*second/s);
    assert.deepEqual(facts.slice(5), [true,'keepOK']);
});

test('懒加载期间原节点移除重挂或页面离开，不重放旧点击，恢复后只激活一次', {skip:skipReason}, async t => {
    const page = await start(t, '<button id="switcher">开关</button>', ['_util','index']);
    for (const suspend of [false,true]) {
        const result = await page.evaluate(async suspend => {
            const button = document.querySelector('#switcher');
            let resolve, clicks = 0, runs = 0;
            const url = '/static/js/ui/test-' + suspend + '.js';
            window.__wbuiImport = () => new Promise(done => {
                resolve = () => { WBUI.register(scope => {if (scope === document) runs++}); done(); };
            });
            WBUI.lazy({url,selector:'#switcher',events:['click'],onLoaded:() => clicks++});
            button.click();
            if (suspend) window.dispatchEvent(new PageTransitionEvent('pagehide',{persisted:true}));
            else {
                button.remove();
                await new Promise(done => setTimeout(done,0));
                document.body.append(button);
            }
            resolve();
            await WBUI.loadModule(url);
            const before = runs;
            if (suspend) window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}));
            return [clicks,before,runs];
        },suspend);
        assert.deepEqual(result,[0,suspend?0:1,1]);
    }
});
