const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const http = require('node:http');
const { launch } = require('./puppeteer.cjs');

async function sourceAudit(dir) {
    const received = new Map(), waiting = new Map(), held = new Map();
    const server = http.createServer(async (req, res) => {
        const url = new URL(req.url, 'http://localhost');
        if (url.pathname === '/') { res.setHeader('Content-Type', 'text/html'); res.end('<!doctype html><html><body></body></html>'); return; }
        if (url.pathname === '/favicon.ico') { res.writeHead(204); res.end(); return; }
        let body = ''; for await (const chunk of req) body += chunk;
        const key = url.searchParams.get('key') || url.pathname;
        received.set(key, { body, headers:req.headers }); waiting.get(key)?.();
        if (url.searchParams.has('hold')) await new Promise(resolve => held.set(key, resolve));
        if (url.pathname === '/network') { req.socket.destroy(); return; }
        if (url.pathname === '/redirect') { res.writeHead(302, { Location: '/' }); res.end(); return; }
        if (url.pathname === '/json') { res.setHeader('Content-Type', 'application/json'); res.end('{"ok":true}'); return; }
        res.setHeader('Content-Type', 'text/html; charset=utf-8');
        if (url.pathname === '/hx') res.setHeader('HX-Redirect', '/forbidden');
        const status = new RegExp('^/status/([0-9]+)$').exec(url.pathname);
        if (status) res.statusCode = Number(status[1]);
        if (url.pathname === '/document') res.end('<!doctype html><html><body>login</body></html>');
        else if (status) res.end('<div role="alert" data-ui-error>rejected</div>');
        else res.end('<p data-saved>saved</p>');
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const base = 'http://127.0.0.1:' + server.address().port;
    const browser = await launch({ headless: true, args: ['--no-sandbox', '--disable-gpu'] });
    const errors = [], completed = [];
    const rule = (id, value = 'success', options = {}) => ({ trigger: { type: 'submit', target: id }, actions: [{ type: 'settext', target: 'output-' + id, value }], ...options });
    const form = (id, endpoint = '/save', options = {}) => '<form id="' + id + '" data-wb-wf-target="' + id + '" method="post" action="' + endpoint + '" data-write-target="' + (options.outer ? 'this' : options.target || '#result-' + id) + '" data-write-swap="' + (options.outer ? 'outerHTML' : 'innerHTML') + '" data-write-sync="replace" data-write data-write-session="visitor"><input name="title" value="keep"><input name="kind" value="vip"><button type="submit">保存 ' + id + '</button><div data-write-status hidden></div></form><div id="result-' + id + '">original</div><p data-wb-wf-text="heading" data-wb-wf-target="output-' + id + '">unchanged</p><script type="application/json" data-wb-wf="' + id + '" ' + (options.preview ? 'data-wb-wf-preview' : '') + '>' + JSON.stringify({ rules: options.rules || [rule(id)] }) + '</script>';
    async function setup(markup, options = {}) {
        const p = await browser.newPage();
        p.on('pageerror', error => errors.push(error.message));
        await p.goto(base);
        await p.setContent('<meta name="csrf-token" content="test">' + markup);
        await p.evaluate(options => {
            window.finals = 0; window.successes = []; window.starts = []; window.submits = [];
            window.WBUI = { toast() {} };
            window.WPSiteSession = { csrfToken: 'visitor-token' };
            window.WPSitePreview = { active: !!options.preview };
            document.addEventListener('submit', e => window.submits.push(e.target));
            document.addEventListener('write:start', e => window.starts.push(e.detail));
            document.addEventListener('wb:request-end', () => window.finals++);
            document.addEventListener('write:success', e => window.successes.push(e.detail));
        }, options);
        for (const name of ['request.js', 'native-form.js', 'workflow.js']) await p.addScriptTag({path:path.join(dir, name)});
        await p.evaluate(() => initWorkflows());
        assert.equal(await p.evaluate(() => typeof window.htmx), 'undefined');
        return p;
    }
    const output = (p, id) => p.$eval('[data-wb-wf-target="output-' + id + '"]', e => e.textContent);
    async function settle(p, count = 1) {
        await p.waitForFunction(n => window.finals >= n, { timeout: 5000 }, count);
        assert.equal(await p.evaluate(() => window.successes.some(s => wfPendingSubmits.has(s.requestKey))), false, '已兑现的请求不应保留规则');
    }
    async function waitReceived(key) { if (!received.has(key)) await new Promise(resolve => waiting.set(key, resolve)); }
    async function test(name, fn) { await fn(); completed.push(name); console.log('SOURCE-PASS ' + name); }
    try {
        await test('替换文字只改文本载体，保留图标、副标题和旧结构', async () => {
            const p = await setup(form('legacy') + `
                <section data-wb-wf-target="group"><dialog data-wb-wf-target="modal"><strong>对话框</strong></dialog></section>
                <button data-wb-wf-target="button" data-wb-wf-text="button"><i></i><span class="bt-text">确认</span></button>
                <h2 data-wb-wf-target="title" data-wb-wf-text="heading"><span class="sky-heading-main"><em class="sky-heading-highlight" aria-label="旧"><span class="sky-h-seg">旧</span></em></span><small>副标题</small></h2>
                <div data-wb-wf-target="plain" data-wb-wf-text="plaintext"><p>内容</p></div>
                <div data-wb-wf-target="rich" data-wb-wf-text="plaintext"><p><b>富文本</b></p></div>`);
            await p.evaluate(() => window.__wbWorkflow.run({actions:
                ['legacy','group','modal','button','title','plain','rich'].map(target => ({type:'settext',target,value:'<新>'}))}));
            assert.equal(await p.$eval('form input', e => e.value),'keep');
            assert.equal(await p.$eval('section dialog strong', e => e.textContent),'对话框');
            for (const selector of ['button > i + .bt-text','h2 .sky-heading-highlight','[data-wb-wf-target="plain"] > p']) {
                assert.equal(await p.$eval(selector, e => e.innerHTML), '&lt;新&gt;');
            }
            assert.equal(await p.$('h2 [aria-label]'),null);
            assert.equal(await p.$eval('h2 small', e => e.textContent),'副标题');
            assert.equal(await p.$eval('p b', e => e.textContent),'富文本');
            await p.close();
        });
        await test('文末双脚本按所属节点绑定默认 submit', async () => {
            const markup = ['a', 'b'].map(id => form(id, '/save', { rules: [rule(id, 'success', { trigger: { type: 'submit' } })] }).replace('data-wb-wf-target="' + id + '"', 'class="sky-c-' + id + '"')).join('');
            const scripts = markup.match(/<script\b[^>]*>[\s\S]*?<\/script>/g);
            const p = await setup(markup.replace(/<script\b[^>]*>[\s\S]*?<\/script>/g, '') + scripts.join(''));
            await p.click('#a button'); await settle(p); assert.equal(await output(p, 'a'), 'success'); assert.equal(await output(p, 'b'), 'unchanged');
            await p.click('#b button'); await settle(p, 2); assert.equal(await output(p, 'b'), 'success'); await p.close();
        });
        await test('显式 trigger.target 优先于脚本所属节点', async () => {
            const p = await setup(form('a', '/save', { rules: [rule('b')] }) + form('b', '/save', { rules: [] }));
            await p.click('#a button'); await settle(p); assert.equal(await output(p, 'b'), 'unchanged');
            await p.click('#b button'); await settle(p, 2); assert.equal(await output(p, 'b'), 'success'); await p.close();
        });
        await test('所属节点缺失不误绑定相邻表单', async () => {
            const markup = form('a', '/save', { rules: [] }).replace(/<script\b[^>]*>[\s\S]*?<\/script>/g, '');
            const orphan = '<script type="application/json" data-wb-wf="missing">' + JSON.stringify({ rules: [rule('a', 'wrong', { trigger: { type: 'submit' } })] }) + '</script>';
            const p = await setup(markup.replace('</form>', '</form>' + orphan));
            assert.equal(await p.evaluate(() => wfSubmitBindings.has(document.querySelector('#a'))), false);
            await p.click('#a button'); await settle(p); assert.equal(await output(p, 'a'), 'unchanged'); await p.close();
        });
        await test('200 HTML 成功与原成功载荷', async () => {
            const p = await setup(form('a')); await p.click('#a button'); await settle(p);
            assert.equal(await p.$eval('#result-a', e => e.textContent), 'saved');
            assert.equal(await output(p, 'a'), 'success');
            assert.deepEqual(await p.evaluate(() => {
                const [start] = window.starts, [end] = window.successes;
                return {owner:end.owner.id, same:start.owner === end.owner && start.requestKey === end.requestKey,
                    before:Object.keys(start).sort(), after:Object.keys(end).sort(), opaque:Object.isFrozen(end.requestKey) && !Reflect.ownKeys(end.requestKey).length};
            }), { owner:'a', same:true, before:['owner','requestKey'], after:['owner','requestKey'], opaque:true });
            assert.equal(received.get('/save').body, 'title=keep&kind=vip');
            assert.equal(received.get('/save').headers['x-csrf-token'], 'visitor-token');
            assert.equal(received.get('/save').headers['hx-request'], undefined);
            await p.close();
        });
        for (const mode of ['requestSubmit', 'click', 'Enter']) await test(mode + ' 保留原生 submit 触发', async () => {
            const p = await setup(form('a'));
            if (mode === 'requestSubmit') await p.$eval('#a', e => e.requestSubmit());
            else if (mode === 'Enter') { await p.focus('#a input[name=title]'); await p.keyboard.press('Enter'); }
            else await p.click('#a button');
            await settle(p); assert.equal(await output(p, 'a'), 'success');
            assert.equal(await p.evaluate(() => window.submits.length === 1 && window.submits[0] === window.starts[0].owner), true);
            console.log('SUBMIT-CTX ' + mode + ' submit'); await p.close();
        });
        await test('非 submit 请求不兑现表单提交规则', async () => {
            const p = await setup(form('a').replace('<input name="title"', '<button type="button" id="other">局部操作</button><input name="title"'));
            await p.evaluate(() => document.querySelector('#other').addEventListener('click', () => {
                WBUI.writeBase.request({method:'GET',action:'/save',target:document.querySelector('#result-a'),swap:'innerHTML'});
            }));
            await p.click('#other'); await settle(p);
            assert.equal(await p.$eval('#result-a', e => e.textContent), 'saved');
            assert.equal(await p.evaluate(() => window.successes.length + window.starts.length + window.submits.length), 0);
            assert.equal(await output(p, 'a'), 'unchanged');
            await p.close();
        });
        await test('双表单乱序不串规则', async () => {
            const p = await setup(form('a', '/save?key=a&hold=1') + form('b', '/save?key=b&hold=1'));
            await p.click('#a button'); await waitReceived('a'); await p.click('#b button'); await waitReceived('b');
            held.get('b')(); await settle(p); assert.equal(await output(p, 'a'), 'unchanged'); assert.equal(await output(p, 'b'), 'success');
            held.get('a')(); await settle(p, 2); assert.equal(await output(p, 'a'), 'success'); await p.close();
        });
        await test('同表单多规则按序且 once 只兑现一次', async () => {
            const rules = [rule('a', 'first', { once: true }), rule('a', 'second'), { trigger: { type: 'submit', target: 'a' }, once: true, actions: [{ type: 'toggle', target: 'toggle' }] }];
            const p = await setup(form('a', '/save', { rules }) + '<div data-wb-wf-target="toggle" hidden>toggle</div>');
            for (let n = 1; n <= 2; n++) { await p.click('#a button'); await settle(p, n); assert.equal(await output(p, 'a'), 'second'); assert.equal(await p.$eval('[data-wb-wf-target=toggle]', e => e.hidden), false); }
            await p.close();
        });
        await test('共享目标迟到响应只执行最新规则', async () => {
            const p = await setup(form('a', '/save?key=old&hold=1', { target: '#shared' }) + form('b', '/save?key=new&hold=1', { target: '#shared' }) + '<div id="shared">original</div>');
            await p.click('#a button'); await waitReceived('old'); await p.click('#b button'); await waitReceived('new'); held.get('new')(); await settle(p);
            held.get('old')(); await settle(p, 2); assert.equal(await output(p, 'a'), 'unchanged'); assert.equal(await output(p, 'b'), 'success'); assert.equal(await p.evaluate(() => window.successes.length), 1); await p.close();
        });
        await test('outerHTML 后原 owner 脱离仍按请求键兑现', async () => {
            const p = await setup(form('a', '/save', { outer: true })); await p.click('#a button'); await settle(p);
            assert.equal(await p.$('#a'), null); assert.equal(await output(p, 'a'), 'success');
            assert.equal(await p.evaluate(() => window.successes[0].owner.isConnected), false); await p.close();
        });
        for (const endpoint of ['/status/422', '/status/500', '/json', '/document', '/redirect', '/hx', '/network']) await test(endpoint + ' 零成功动作', async () => {
            const p = await setup(form('a', endpoint)); await p.click('#a button'); await settle(p);
            assert.equal(await output(p, 'a'), 'unchanged'); assert.equal(await p.$eval('#result-a', e => e.textContent), 'original'); assert.equal(await p.evaluate(() => window.successes.length), 0); assert.equal(await p.$eval('#a input', e => e.value), 'keep'); await p.close();
        });
        await test('取消请求最终清理且后续成功无陈旧规则', async () => {
            const p = await setup(form('a') + form('b'));
            await p.$eval('#a', f => f.addEventListener('submit', e => e.preventDefault()));
            await p.click('#a button'); assert.equal(await p.evaluate(() => window.starts.length), 0); await p.click('#b button'); await settle(p);
            assert.equal(await output(p, 'a'), 'unchanged'); assert.equal(await output(p, 'b'), 'success'); await p.close();
        });
        await test('abort 请求最终清理', async () => {
            const p = await setup(form('a', '/save?key=abort&hold=1'));
            await p.click('#a button'); await waitReceived('abort');
            await p.evaluate(() => window.dispatchEvent(new Event('pagehide'))); await settle(p); held.get('abort')();
            assert.equal(await output(p, 'a'), 'unchanged'); assert.equal(await p.evaluate(() => window.successes.length), 0); await p.close();
        });
        await test('预览不发写请求且不运行规则', async () => {
            const p = await setup(form('a', '/save?key=preview', { preview: true }), { preview: true }); await p.click('#a button');
            assert.equal(await p.evaluate(() => window.starts.length), 0); assert.equal(received.has('preview'), false);
            assert.equal(await output(p, 'a'), 'unchanged'); assert.equal(await p.evaluate(() => window.successes.length), 0); await p.close();
        });
        await test('只按提交时的条件判断，提交后的编辑不改变本次资格', async () => {
            const condition = { leaves: [{ source: 'field', key: 'kind', op: 'eq', value: 'vip' }] };
            const p = await setup(form('a', '/save?key=condition&hold=1', { rules: [rule('a', 'success', { when: condition, once: true })] }));
            await p.click('#a button'); await waitReceived('condition'); await p.$eval('[name=kind]', e => { e.value = 'basic'; }); held.get('condition')(); await settle(p); assert.equal(await output(p, 'a'), 'success');
            await p.close();
            const other = await setup(form('a', '/save?key=initially-false&hold=1', { rules: [rule('a', 'success', { when: condition })] }));
            await other.$eval('[name=kind]', e => { e.value = 'basic'; });
            await other.click('#a button'); await waitReceived('initially-false');
            await other.$eval('[name=kind]', e => { e.value = 'vip'; });
            held.get('initially-false')(); await settle(other);
            assert.equal(await output(other, 'a'), 'unchanged');
            await other.close();
        });
        await test('flex 容器使用 hidden 规则后点击 toggle 真正隐藏与恢复', async () => {
            const rules = [{ trigger: { type: 'click', target: 'flexBtn' }, actions: [{ type: 'toggle', target: 'flexBox' }] }];
            const markup = '<style>.sky-c-flexBox{display:flex}[data-wb-wf-target][hidden]{display:none !important}</style>' +
                '<button type="button" data-wb-wf-target="flexBtn">切换</button>' +
                '<div class="sky-c-flexBox" data-wb-wf-target="flexBox">内容</div>' +
                '<script type="application/json" data-wb-wf="flexBtn">' + JSON.stringify({ rules }) + '</script>';
            const p = await setup(markup);
            assert.equal(await p.$eval('.sky-c-flexBox', e => getComputedStyle(e).display), 'flex');
            await p.click('[data-wb-wf-target="flexBtn"]');
            assert.equal(await p.$eval('.sky-c-flexBox', e => ({ hidden: e.hidden, display: getComputedStyle(e).display })).then(v => v.hidden && v.display === 'none'), true);
            await p.click('[data-wb-wf-target="flexBtn"]');
            assert.equal(await p.$eval('.sky-c-flexBox', e => ({ hidden: e.hidden, display: getComputedStyle(e).display })).then(v => !v.hidden && v.display === 'flex'), true);
            await p.close();
        });
        assert.deepEqual(errors, []); console.log('WORKFLOW-SOURCE-OK ' + completed.length);
    } finally { for (const release of held.values()) release(); await browser.close(); await new Promise(resolve => server.close(resolve)); }
}

async function editorAudit(base) {
    const browser = await launch({ headless: true, args: ['--no-sandbox', '--disable-gpu'] });
    const out = process.env.GOWP_WORKFLOW_SCREENSHOTS || '/tmp/gowp-workflow-polish'; fs.mkdirSync(out, { recursive: true });
    const page = await browser.newPage(), errors = [], responses = [], consoleErrors = [];
    page.on('pageerror', error => errors.push(error.message));
    let leavingVerifiedEditor = false;
    page.on('dialog', async dialog => {
        console.log('EDITOR-DIALOG ' + dialog.type());
        if (leavingVerifiedEditor && dialog.type() === 'beforeunload') await dialog.accept();
        else { errors.push('非预期弹窗：' + dialog.message()); await dialog.dismiss(); }
    });
    page.on('console', message => { if (message.type() === 'error') consoleErrors.push(message.text()); });
    page.on('response', response => { if (response.status() >= 400) responses.push({ status: response.status(), url: response.url() }); });
    async function settled() { await page.waitForNetworkIdle({ idleTime: 150 , timeout: 3000}).catch(()=>{}); await page.waitForFunction(() => !document.querySelector('#wb-canvas')?.dataset.geometryValidating && !window.__wb?._geometryPendingPatch); }
    async function panel() {
        if (await page.evaluate(() => matchMedia('(max-width: 760px)').matches && !document.querySelector('#wb-main.is-panel-open'))) {
            await page.tap('.wb-mobile-library');
        }
        await page.evaluate(() => window.__wb.select('formA')); await settled();
        const tab = await page.waitForSelector('[data-tab="logic"]', { visible: true });
        await tab.focus(); await page.keyboard.press('Enter'); await settled();
        await page.waitForSelector('.wb-wf', { visible: true });
    }
    async function workflow() { return page.evaluate(() => JSON.parse(JSON.stringify(window.__wb.findNode('formA').props.advanced.workflow))); }
    async function button(text, scope = '.wb-wf') {
        const handle = await page.evaluateHandle((text, scope) => Array.from(document.querySelectorAll(scope + ' button')).find(e => e.textContent.trim() === text || e.title === text), text, scope);
        const element = handle.asElement(); assert.ok(element, '控件存在 ' + text); await element.click(); await settled();
    }
    async function audit(label, selector) {
        const value = await page.$eval(selector, el => {
            const style = getComputedStyle(el), rect = el.getBoundingClientRect();
            return { viewport: innerWidth, scrollWidth: document.documentElement.scrollWidth, rect: rect.toJSON(), display: style.display, font: style.fontSize, color: style.color, overflow: style.overflow, text: el.innerText };
        });
        console.log('DOM-STYLE ' + label + ' ' + JSON.stringify(value)); await page.screenshot({ path: out + '/' + label + '.png', fullPage: true }); return value;
    }
    try {
        await page.setViewport({ width: 1440, height: 1000, hasTouch: true }); await page.goto(base + '/editor', { waitUntil: 'networkidle0' });
        await page.waitForFunction(() => window.__wb?.doc.root.length === 4); await panel();
        assert.equal((await workflow()).rules[0].trigger.type, 'submit');
        const input = await page.$('.wb-wf-act input[type=text]'); assert.ok(input);
        await input.click(); await page.keyboard.down('Control'); await page.keyboard.press('KeyA'); await page.keyboard.up('Control'); await page.keyboard.type('申请 A 已确认'); await page.keyboard.press('Tab'); await settled();
        assert.equal((await workflow()).rules[0].actions[0].value, '申请 A 已确认');
        await page.click('#wb-undo'); await settled(); assert.equal((await workflow()).rules[0].actions[0].value, '申请 A 已提交');
        await page.click('#wb-redo'); await settled(); assert.equal((await workflow()).rules[0].actions[0].value, '申请 A 已确认'); await panel();
        await button('＋ 添加规则'); assert.equal((await workflow()).rules.length, 2);
        await button('上移', '.wb-wf-rule:nth-child(2)'); assert.equal((await workflow()).rules[0].trigger.type, 'click');
        await button('下移', '.wb-wf-rule:nth-child(1)'); assert.equal((await workflow()).rules[0].trigger.type, 'submit');
        const enabled = await page.$('.wb-wf-rule:nth-child(2) .wb-wf-switch input'); await enabled.click(); await settled(); assert.equal((await workflow()).rules[1].disabled, true);
        await button('删除这条规则', '.wb-wf-rule:nth-child(2)'); assert.equal((await workflow()).rules.length, 2);
        await button('删除这条规则', '.wb-wf-rule:nth-child(2)'); assert.equal((await workflow()).rules.length, 1);
        const once = await page.$('.wb-wf-rule-foot input'); await once.focus(); await page.keyboard.press('Space'); await settled(); assert.equal((await workflow()).rules[0].once, undefined);
        await (await page.$('.wb-wf-rule-foot input')).click(); await settled(); assert.equal((await workflow()).rules[0].once, true);
        console.log('EDITOR-EDIT-HISTORY-OK');
        const saved = await page.evaluate(() => JSON.stringify(window.__wb.doc));
        const saving = page.waitForResponse(response => response.url().endsWith('/api/page/draft/save')); await page.click('#wb-save-draft'); assert.equal((await saving).status(), 200); await settled();
        await page.reload({ waitUntil: 'networkidle0' }); await page.waitForFunction(() => window.__wb?.doc.root.length === 4);
        assert.equal(await page.evaluate(() => JSON.stringify(window.__wb.doc)), saved); console.log('SAVE-REOPEN-OK');
        for (const width of [1440, 768, 375]) {
            await page.setViewport({ width, height: 1000, hasTouch: true }); await panel();
            await audit('editor-' + width, '.wb-wf');
            const once = await page.$('.wb-wf-rule-foot input');
            if (width === 375) { await once.tap(); await settled(); await page.waitForSelector('.wb-wf-rule-foot input'); await (await page.$('.wb-wf-rule-foot input')).tap(); await settled(); }
            else { await once.focus(); await page.keyboard.press('Space'); await settled(); await page.keyboard.press('Space'); await settled(); }
            assert.equal((await workflow()).rules[0].once, true);
            console.log('EDITOR-TOGGLE-OK ' + width);
        }
        // 开关往返后编辑器仍可能标为 dirty。核对文档未变，离开时只确认原生离页提示。
        assert.equal(await page.evaluate(() => JSON.stringify(window.__wb.doc)), saved);
        // 插入一枚按钮，用可见入口创建带确认、取消按钮的弹窗，沿着确认按钮继续配置分支。
        await page.setViewport({ width:1440, height:1000, hasTouch:true });
        const owner = await page.evaluate(() => {
            window.__wb.insertComponent({type:'core.button',props:{text:'申请资料',action:'internal',value:'/'}});
            return window.__wb.selectedId;
        });
        await settled();
        await page.click('[data-tab=logic]');
        await page.waitForSelector('.wb-wf-quick', {visible:true});
        const selectedRule = () => page.evaluate(() => window.__wb.findNode(window.__wb.selectedId).props.advanced.workflow.rules[0]);
        const create = async () => { await page.click('.wb-wf-quick'); await settled(); };
        const dialogs = () => page.evaluate(() => window.__wb.doc.root.filter(n => n.type === 'core.dialog'));
        await create();
        const first = (await dialogs())[0];
        assert.ok(first.props.hideTrigger && !first.props.modalId);
        assert.equal((await selectedRule()).trigger.block,true);
        assert.deepEqual((await selectedRule()).actions,[{type:'openDialog',target:first.id}]);
        await page.click('#wb-undo'); await settled();
        assert.equal((await dialogs()).length,0);
        await page.click('#wb-redo'); await settled();
        assert.equal((await dialogs()).length,1);
        const [confirm,cancel] = first.children[1].children;
        const jump = async id => {
            await page.click('.wb-wf-jump[data-node="' + id + '"]');
            await page.waitForFunction(id => window.__wb.selectedId === id, {}, id);
            await settled();
        };
        await audit('dialog-created','.wb-wf');
        assert.match(await page.$eval('.wb-wf-summary', el => el.textContent),/点击「申请资料」.*打开弹窗「请确认」/s);
        // 打开弹窗切到替换文字，不能继承弹窗目标或破坏内部结构。
        await page.select('.wb-wf-act select[aria-label="动作"]', 'settext'); await settled();
        assert.equal((await selectedRule()).actions[0].target, undefined);
        const textTargets = await page.$$eval('.wb-wf-act select[aria-label="目标"] option', opts => opts.map(o => o.value));
        assert.ok(textTargets.includes(confirm.id) && !textTargets.includes(first.id) && !textTargets.includes(first.children[1].id));
        await page.click('#wb-undo'); await settled();
        assert.deepEqual((await selectedRule()).actions,[{type:'openDialog',target:first.id}]);
        await jump(confirm.id);
        assert.equal((await selectedRule()).actions[0].type,'closeDialog');
        await button('＋ 加条件');
        await page.select('.wb-wf-cond select[aria-label="来源"]', 'viewport'); await settled();
        assert.equal((await selectedRule()).when.leaves[0].value,'768');
        await page.select('.wb-wf-cond select[aria-label="来源"]', 'device'); await settled();
        await page.select('.wb-wf-cond select[aria-label="比较"]', 'in'); await settled();
        await page.click('.wb-wf-devices input'); await settled();
        assert.equal((await selectedRule()).when.leaves[0].value,'mobile,desktop');
        await page.select('.wb-wf-cond select[aria-label="比较"]', 'eq'); await settled();
        assert.equal((await selectedRule()).when.leaves[0].value,'mobile');
        await button('＋ 加否则');
        await button('删除这条条件');
        assert.ok((await selectedRule()).when && (await selectedRule()).otherwise.length === 1);
        await button('＋ 添加动作','[data-branch=otherwise]');
        await page.select('[data-branch=otherwise] .wb-wf-act .wb-wf-field select', 'closeDialog');
        await settled();
        await button('下移','[data-branch=otherwise] .wb-wf-act');
        assert.deepEqual((await selectedRule()).otherwise.map(a => a.type),['show','closeDialog']);
        await button('删除这个动作','[data-branch=otherwise] .wb-wf-act');
        assert.deepEqual((await selectedRule()).otherwise,[{type:'closeDialog',target:first.id}]);
        const summary = await page.$eval('.wb-wf-summary', el => el.textContent);
        for (const label of ['确认','手机','否则','关闭弹窗','请确认']) assert.ok(summary.includes(label), summary);
        await audit('dialog-branch','.wb-wf');
        await create();
        const second = (await dialogs())[1];
        assert.ok(second && second.id !== first.id);
        assert.notEqual(first.props.title, second.props.title);
        const targets = await page.$$eval('.wb-wf-rule:nth-child(2) .wb-wf-act select[aria-label="目标"] option', opts => opts.map(o => o.value));
        assert.ok(!targets.includes(first.id) && targets.includes(second.id), '打开弹窗不允许选择当前按钮的上级弹窗');
        await jump(owner);
        assert.equal((await selectedRule()).actions[0].target,first.id);
        await jump(cancel.id);
        assert.equal((await selectedRule()).actions[0].target,first.id);
        await page.evaluate(id => { window.__wb.toggleLocked(id); window.__wb.syncInspector(); },cancel.id); await settled();
        assert.ok(await page.$eval('.wb-wf-quick', b => b.disabled));
        await page.evaluate(id => { window.__wb.toggleLocked(id); window.__wb.syncInspector(); },cancel.id); await settled();
        const response = page.waitForResponse(r => r.url().endsWith('/api/page/draft/save'));
        await page.click('#wb-save-draft');
        assert.equal((await response).status(),200);
        await settled();
        await page.reload({waitUntil:'networkidle0'});
        assert.equal((await dialogs()).length,2);
        console.log('EDITOR-DIALOG-BRANCH-OK');
        assert.equal(await page.evaluate(async base => { const response = await fetch(base + '/publish', { method: 'POST' }); await response.text(); return response.status; }, base), 204);
        console.log('STATIC-PUBLICATION-OK');
        leavingVerifiedEditor = true;
        for (const width of [1440, 768, 375]) {
            await page.setViewport({ width, height: 1000, hasTouch: true }); await page.goto(base + '/published', { waitUntil: 'networkidle0' });
            leavingVerifiedEditor = false;
            await page.waitForFunction(() => window.WPSiteSession?.csrfToken && !document.querySelector('.sky-c-formA button').disabled);
            assert.equal(await page.$$eval('[data-wb-geometry],#wb-inspector,[data-wb-bridge]', els => els.length), 0);
            assert.equal(await page.$eval('.sky-c-outputA', el => el.textContent.trim()), '等待申请 A');
            const geometry = await audit('published-' + width, '.sky-c-formA'); assert.ok(geometry.scrollWidth <= width, '静态发布无横向溢出 ' + width);
            assert.equal(await page.evaluate(() => typeof window.htmx), 'undefined');
            await page.evaluate(() => { window.successes = []; document.addEventListener('write:success', event => window.successes.push(event.detail)); });
            if (width === 375) await page.tap('.sky-c-formA button');
            else if (width === 768) { await page.focus('.sky-c-formA input[name=name]'); await page.keyboard.press('Enter'); }
            else await page.click('.sky-c-formA button');
            await page.waitForFunction(() => document.querySelector('.sky-c-outputA')?.textContent === '申请 A 已确认');
            assert.equal(await page.$('.sky-c-formA'), null); assert.equal(await page.evaluate(() => window.successes[0].owner.isConnected), false);
            assert.equal(await page.$eval('.sky-c-outputB', el => el.textContent.trim()), '等待申请 B');
            await page.click('.sky-c-formB button'); await page.waitForFunction(() => document.querySelector('.sky-c-outputB')?.textContent === '申请 B 已提交');
            assert.equal(await page.evaluate(() => window.successes.length), 2);
            await audit('submitted-' + width, '.sky-c-outputA');
            const open = () => page.click('.sky-c-' + owner);
            const opened = (id, value) => page.waitForFunction((id,value) => document.getElementById('sky-dlg-' + id)?.open === value, {}, id, value);
            await open(); await opened(first.id,true);
            await page.click('.sky-c-' + cancel.id); await opened(first.id,false);
            await open(); await opened(first.id,true);
            await page.click('.sky-c-' + confirm.id); await opened(second.id,true);
            await page.keyboard.press('Escape'); await opened(second.id,false);
            assert.equal(page.url(),base + '/published');
        }
        assert.deepEqual(errors, []); assert.deepEqual(consoleErrors, []); assert.deepEqual(responses, []);
        console.log('NETWORK-CONSOLE-ERRORS []'); console.log('SCREENSHOTS ' + out); console.log('WORKFLOW-POLISH-OK');
    } catch (error) {
        console.error('WORKFLOW-ERROR', error, {errors, responses, consoleErrors});
        await page.screenshot({ path: out + '/failure.png', fullPage: true });
        console.log('FAIL-DOM ' + await page.evaluate(() => (document.querySelector('.wb-wf')?.outerHTML || document.body.innerText).slice(0, 2400)));
        throw error;
    }
    finally { await browser.close(); }
}

(async () => {
    if (process.argv[2] === '--source') await sourceAudit(process.argv[3]);
    else await editorAudit(process.argv[2]);
})().catch(error => { console.error(error); process.exitCode = 1; });
