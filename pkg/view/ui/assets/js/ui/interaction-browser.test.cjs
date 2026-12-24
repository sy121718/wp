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
