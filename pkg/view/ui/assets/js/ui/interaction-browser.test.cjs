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

test('后台低频控件按需加载，局部根重挂时清理监听与隐私状态', {skip:skipReason}, async t => {
    const page = await start(t, '<main></main>', []);
    const requested = [];
    const modules = ['privacy_mask', 'aspect_lock', 'push_range', 'inline_edit', 'split_button', 'guarded_switch'];
    await page.setRequestInterception(true);
    page.on('request', req => {
        const name = path.basename(new URL(req.url()).pathname, '.js');
        if (!modules.includes(name)) return req.continue();
        requested.push(name);
        return req.respond({contentType:'text/javascript', body:fs.readFileSync(path.join(UI_SRC, name + '.js'))});
    });
    await page.addScriptTag({path:path.resolve(UI_SRC, '../../../../../../internal/templates/static/js/ui/admin-ui.bundle.min.js')});
    await page.evaluate(() => WBUI.scan());
    assert.deepEqual(requested, []);
    await page.evaluate(() => {
        document.querySelector('main').innerHTML = `
          <div data-wb-private><button data-private-toggle>显示</button></div>
          <div data-wb-aspect-lock data-locked="1"><input data-aspect-w value="20"><input data-aspect-h value="10"></div>`;
        WBUI.scan();
        WBUI.scan();
    });
    await page.waitForSelector('[data-private-toggle][aria-pressed="false"]');
    await page.waitForFunction(() => document.querySelector('[data-aspect-w]').value === '20' &&
        performance.getEntriesByType('resource').some(r => r.name.includes('/aspect_lock.js')));
    await page.evaluate(() => WBUI.loadModule('/static/js/ui/aspect_lock.js'));
    await page.click('[data-private-toggle]');
    assert.deepEqual(await page.evaluate(() => {
        const section = document.querySelector('main');
        const mask = section.firstElementChild;
        const button = mask.firstElementChild;
        const lock = section.lastElementChild;
        const width = lock.firstElementChild;
        const height = lock.lastElementChild;
        let changes = 0;
        height.addEventListener('change', () => changes++);
        const states = [mask.dataset.revealed];
        WBUI.dispose(section);
        button.click();
        states.push(mask.dataset.revealed);
        width.dispatchEvent(new Event('input'));
        states.push(changes);
        for (const root of [mask, lock]) {
            WBUI.scan(root);
            WBUI.scan(root);
        }
        button.click();
        width.value = '80';
        width.dispatchEvent(new Event('input'));
        return [...states, mask.dataset.revealed, changes, height.value];
    }), ['1', '0', 0, '1', 1, '40']);
    assert.deepEqual(requested.sort(), ['aspect_lock', 'privacy_mask']);
});

test('调拨换仓立即清空旧候选，迟到响应和卸载后的响应不能改写明细', {skip:skipReason}, async t => {
    const page = await start(t, `<form>
        <select data-transfer-from><option>A</option><option>B</option><option>C</option></select>
        <div data-transfer-lines data-transfer-options-url="/stock" data-stock-label="{sku}（可售 {count}）">
            <datalist id="transfer-stock-options"></datalist>
            <div data-transfer-line-template hidden>
                <select class="form-select" disabled data-wb-native data-line-stock data-options-from="transfer-stock-options">
                    <option value="">选择货品</option>
                </select>
                <input type="number" disabled data-line-qty>
                <button type="button" disabled data-line-remove>删除</button>
            </div>
            <div data-transfer-lines-body></div>
            <button type="button" data-transfer-line-add>加一行</button>
            <span hidden data-transfer-lines-empty>空仓</span>
        </div>
    </form>`, ['_util', 'request', 'select']);
    await page.addScriptTag({path:path.resolve(UI_SRC, '../../../../../../internal/templates/static/js/ui/transfer_lines.js')});
    await page.evaluate(() => {
        window.root = document.querySelector('[data-transfer-lines]');
        window.changeWarehouse = name => {
            const from = document.querySelector('[data-transfer-from]');
            from.value = name;
            from.dispatchEvent(new Event('change'));
        };
        window.reply = async (i, stockId) => {
            queue[i](JSON.stringify({code:200, message:'', data:[{stockId, name:stockId, skuCode:'SKU', availableQuantity:2}]}), 'application/json');
            await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
        };
        WBUI.scan(root);
        WBUI.scan(root);
        changeWarehouse('A');
    });
    const options = () => page.evaluate(() => Array.from(document.querySelectorAll('[data-transfer-line] [data-line-stock]'),
        el => [...el.options, ...document.getElementById(el.dataset.optionsFrom).options].map(option => option.value)));
    await page.evaluate(() => reply(0, 'A'));
    assert.deepEqual(await options(), [['', 'A']]);
    assert.equal(await page.evaluate(() => {
        const select = root.querySelector('[data-transfer-line] [data-line-stock]');
        WBUI.select.setValue(select, 'A');
        return select.value;
    }), 'A');
    await page.evaluate(() => changeWarehouse('B'));
    await page.click('[data-transfer-line-add]');
    assert.deepEqual(await options(), [[''], ['']]);
    await page.evaluate(async () => {
        changeWarehouse('C');
        await reply(2, 'C');
        await reply(1, 'B');
    });
    assert.deepEqual(await options(), [['', 'C']]);
    assert.deepEqual(await page.evaluate(async () => {
        changeWarehouse('A');
        WBUI.dispose(root);
        WBUI.scan(root);
        await reply(3, 'A');
        return [queue.length, signals[3].aborted];
    }), [4, true]);
    assert.deepEqual(await options(), [['']]);
});

test('授权树和令牌选择器复用计数，折叠与禁用项分别按原口径处理', {skip:skipReason}, async t => {
    const page = await start(t, `<form class="perm-drawer">
      <span data-selected-count data-selected-template="已选 {n}"></span>
      <button type="button" data-perm-all>全选</button>
      <div data-perm-tree><input type="checkbox" data-perm-node checked disabled>
        <input type="checkbox" data-perm-node hidden></div>
      </form>
      <div data-perm-picker>
        <span data-selected-count data-selected-template="选择 {n}"></span>
        <input type="checkbox" data-perm-picker-item checked disabled>
        <input type="checkbox" data-perm-picker-item checked hidden>
      </div>`, ['_util', 'check_count']);
    for (const name of ['perm-tree', 'perm-picker']) {
        await page.addScriptTag({path:path.resolve(UI_SRC, '../../../../../../internal/templates/static/js/ui/' + name + '.js')});
    }
    await page.evaluate(() => WBUI.scan());
    const counts = () => page.$$eval('[data-selected-count]', labels => labels.map(el => el.textContent));
    assert.deepEqual(await counts(), ['已选 0', '选择 2']);
    await page.click('[data-perm-all]');
    assert.deepEqual(await counts(), ['已选 1', '选择 2']);
});

test('采购明细只复制本表单的模板，替换明细容器后旧监听不再生效', {skip:skipReason}, async t => {
    const form = id => `<form id="${id}">
        <section data-purchase-lines><div data-po-line><input value="初始"></div></section>
        <button type="button" data-po-line-add>添加</button>
        <template data-po-line-template><div data-po-line><input value="${id}"></div></template>
    </form>`;
    const page = await start(t, form('first') + form('second'), ['_util']);
    await page.addScriptTag({path:path.resolve(UI_SRC, '../../../../../../internal/templates/static/js/ui/purchase_lines.js')});
    await page.evaluate(() => {
        WBUI.scan();
        const old = document.querySelector('#second section');
        window.oldRows = old;
        WBUI.dispose(old);
        const next = old.cloneNode(true);
        old.replaceWith(next);
        WBUI.scan(next);
        WBUI.scan(next);
    });
    await page.click('#second [data-po-line-add]');
    assert.deepEqual(await page.evaluate(() => [
        oldRows.childElementCount, ...Array.from(document.querySelectorAll('form input'), input => input.value)
    ]), [1, '初始', '初始', 'second']);
});
