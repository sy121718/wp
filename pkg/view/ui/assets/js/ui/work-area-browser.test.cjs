const test = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
const root = path.resolve(__dirname, '../../../../../..');
const bundle = fs.readFileSync(path.join(root, 'internal/templates/static/js/ui/admin-ui.bundle.min.js'));
const css = ['theme', 'ui'].map(name => fs.readFileSync(path.join(__dirname, '../../css', name + '.min.css'), 'utf8')).join('\n');

function fixture() {
    return `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="csrf-token" content="test"><style>${css}</style></head>
<body data-ui-surface="console"><div class="admin-layout"><div class="admin-main"><header class="admin-topbar">后台</header>
<main class="admin-content"><div class="work-area" data-work-area>
<nav class="work-nav">
    <div class="work-nav-head" data-work-save-first="请先保存" data-work-save-wait="编辑器尚未就绪" data-work-deferred="保存其余部分后刷新"><strong>目录</strong><button type="button" data-work-toggle aria-expanded="true">切换</button></div>
    <a href="#basic">名称</a><a href="#rich">正文</a><a href="#seo">SEO</a><a href="#options">选项</a><a href="#logs">更改记录</a><a href="#actions">保存操作</a>
</nav>
<div class="work-body stack">
    <form id="f1" class="stack" method="post" action="/save" data-write data-write-target="result" data-write-swap="innerHTML"
          data-dirty-guard data-work-main data-work-save='#first'>
        <div data-write-result></div><div data-write-status hidden></div><input type="hidden" name="id" value="1">
        <section id="basic" class="card card-body" style="min-height:900px"><input name="name" id="name"></section>
        <section id="rich" class="rich-editor-field" data-rich-editor="description">
            <input type="hidden" id="description" name="description" value="&lt;div&gt;初始内容&lt;/div&gt;">
            <trix-editor input="description" class="trix-content rich-editor"></trix-editor>
        </section>
        <details id="seo" class="card card-body"><summary>SEO</summary><input name="seo" id="meta"></details>
    </form>
    <section id="options" data-work-freeze-area class="card card-body" style="min-height:930px">
        <input name="extra" form="f1" data-work-section="basic" id="extra">
        <button type="submit" form="f2" id="second">保存选项</button>
        <form id="f2" method="post" action="/options" data-write data-write-target="result" data-write-swap="innerHTML"
              data-dirty-guard data-work-freeze data-write-reload data-work-save='#second'>
            <div data-write-result></div><div data-write-status hidden></div>
            <input data-work-watch id="price">
        </form>
    </section>
</div>
<aside class="work-side stack">
    <div id="actions" class="work-actions card card-body">
        <div data-work-pending hidden><div data-work-links></div></div>
        <button type="submit" form="f1" id="first" data-shortcut="ctrl+s">保存名称</button>
    </div>
    <a id="next" href="#canvas" data-save-before="f1">进画布</a>
    <button id="create" type="submit" name="mode" value="visual" form="target">生成</button>
    <form id="target" hidden data-write method="post" action="/create" data-save-before="f1" data-confirm="确定生成？"
          data-write-target="result" data-write-swap="innerHTML"><div data-write-result></div></form>
    <div class="card card-body" style="min-height:850px">摘要</div>
    <details id="logs" data-work-refresh><summary>记录</summary>
        <div id="widget" data-widget data-read-src="/logs" data-read-trigger="load" data-read-swap="innerHTML" data-read-target="this"></div>
    </details>
</aside>
</div></main></div></div><dialog><input></dialog><script src="/bundle"></script></body></html>`;
}

async function openFixture(t, {loadMenu = true, loadEditor = true} = {}) {
    const writes = [];
    const state = {error:false, payloads:[]};
    let reads = 0;
    let waitForReply;
    const delayed = new Promise(resolve => { waitForReply = resolve; });
    const server = http.createServer((req, res) => {
        if (req.method === 'POST') {
            writes.push(req.url);
            let body = '';
            req.on('data', chunk => { body += chunk; });
            req.on('end', () => state.payloads.push(new URLSearchParams(body)));
            const reply = () => {
                const code = state.error ? 422 : 200;
                res.writeHead(code, {'Content-Type':'application/json', 'X-UI-Action':'1'});
                res.end(JSON.stringify({code, message:'操作结果', data:state.error ? {fields:{seo:'请检查'}} : {}}));
            };
            if (req.url === '/wait') waitForReply(reply);
            else reply();
            return;
        }
        if (req.url === '/logs') {
            res.writeHead(200, {'Content-Type':'text/html'});
            res.end('<p>记录 ' + (++reads) + '</p>');
            return;
        }
        const filename = req.url.split('?')[0];
        if (filename === '/bundle' || /^\/static\/js\/ui\/(work-area|rich-editor-boot)\.js$/.test(filename)) {
            res.writeHead(200, {'Content-Type':'application/javascript'});
            if ((!loadMenu && filename.endsWith('/work-area.js')) || (!loadEditor && filename.endsWith('/rich-editor-boot.js'))) res.end('');
            else res.end(filename === '/bundle' ? bundle : fs.readFileSync(path.join(__dirname, path.basename(filename))));
            return;
        }
        if (/^\/static\/(js\/rich-editor\/[\w-]+\.js|css\/rich-editor\.css|vendor\/trix\/trix\.(css|umd\.min\.js))$/.test(filename)) {
            res.writeHead(200, {'Content-Type':filename.endsWith('.css') ? 'text/css' : 'application/javascript'});
            res.end(fs.readFileSync(path.join(root, 'internal/templates', filename)));
            return;
        }
        if (req.url !== '/') { res.writeHead(404); res.end(); return; }
        res.writeHead(200, {'Content-Type':'text/html; charset=utf-8'});
        res.end(fixture());
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    t.after(() => server.close());
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true, args:['--no-sandbox']});
    t.after(() => browser.close());
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    page.setDefaultTimeout(5000);
    const activate = selector => page.$eval(selector, el => el.click());
    const edit = (selector, value) => page.$eval(selector, (el, val) => {
        el.focus();
        el.value = val;
        el.dispatchEvent(new Event('input', {bubbles:true}));
    }, value);
    const save = () => page.evaluate(() => document.activeElement.dispatchEvent(new KeyboardEvent('keydown', {key:'s', ctrlKey:true, bubbles:true, cancelable:true})));
    const pending = () => page.$$eval('[data-work-links] a', links => links.map(a => a.hash));
    await page.setViewport({width:1400,height:800});
    await page.goto(`http://127.0.0.1:${server.address().port}/#seo`);
    if (loadEditor) await page.waitForSelector('.sre-statusbar');
    return {state, writes, delayed, page, edit, activate, pending, save, errors};
}

test('工作区分区导航、关联控件、分表保存与刷新保护', {timeout:30000}, async t => {
    const {state, writes, delayed, page, edit, activate, pending, save, errors} = await openFixture(t);
    await page.waitForSelector('#seo[open]');
    assert.deepEqual(await pending(), [], '富文本回显不能标脏');
    assert.equal(await page.$eval('.work-nav', el => getComputedStyle(el).flexDirection), 'column');
    assert.equal(await page.evaluate(() => window.scrollY), 0);
    await activate('[data-work-toggle]');
    assert.equal(await page.$eval('[data-work-toggle]', el => el.ariaExpanded), 'false');
    await activate('[data-work-toggle]');
    await activate('a[href="#logs"]');
    await page.waitForSelector('#widget p');
    assert.equal(await page.evaluate(() => document.querySelector('#logs').getBoundingClientRect().top >= document.querySelector('#actions').getBoundingClientRect().bottom), true);
    await page.goBack();
    await page.waitForSelector('[aria-current][href="#seo"]');
    await page.goForward();
    await page.waitForSelector('[aria-current][href="#logs"]');
    await edit('#extra', '1');
    assert.deepEqual(await pending(), ['#basic']);
    await edit('#extra', '');
    assert.deepEqual(await pending(), []);
    await edit('#name', 'a');
    await edit('#price', '123');
    assert.deepEqual(await pending(), ['#basic','#options']);
    await page.evaluate(() => document.querySelector('dialog').showModal());
    await save();
    await page.evaluate(() => document.querySelector('dialog').close());
    assert.deepEqual(writes, []);
    await page.focus('#name');
    await page.$eval('#f1', el => el.action = '/wait');
    await save();
    await page.waitForSelector('#f1[aria-busy]');
    await edit('#name', 'ab');
    const release = await delayed;
    release();
    await page.waitForSelector('#f1:not([aria-busy])');
    assert.deepEqual(await pending(), ['#basic','#options']);
    await page.waitForFunction(() => document.querySelector('#widget').textContent.includes('2'));
    await page.$eval('#f1', el => el.action = '/save');
    await page.$eval('#seo', el => el.open = false);
    state.error = true;
    await save();
    await page.waitForSelector('#seo[open] #meta[aria-invalid="true"]');
    assert.deepEqual(await pending(), ['#basic','#options']);
    state.error = false;
    await page.focus('#price');
    await save();
    await page.waitForSelector('[data-work-notice]');
    assert.deepEqual(writes, ['/wait','/save','/options']);
    assert.deepEqual(await pending(), ['#basic']);
    assert.equal(await page.$eval('#options', el => el.inert), true);
    await activate('#second');
    assert.equal(writes.length, 3);
    await page.focus('#name');
    await page.$eval('.admin-content', el => el.scrollTop = 450);
    const basicTop = () => page.$eval('#basic', el => el.getBoundingClientRect().top);
    const beforeSave = await basicTop();
    await Promise.all([page.waitForNavigation(), save()]);
    await page.waitForSelector('[aria-current]');
    assert.ok(Math.abs(await basicTop() - beforeSave) < 2, '清除错误摘要并刷新后，当前正文仍应留在原位');
    assert.deepEqual(writes, ['/wait','/save','/options','/save']);
    await page.waitForSelector('.sre-statusbar');
    await page.type('trix-editor', 'x');
    await page.waitForSelector('[data-work-links] [href="#rich"]');
    assert.deepEqual(await pending(), ['#rich']);
    await page.setViewport({width:768,height:850});
    await page.evaluate(() => window.WBUI.toast('保存成功', {type:'success'}));
    await page.click('.work-nav [href="#logs"]');
    await page.waitForSelector('.work-nav [href="#logs"][aria-current]');
    await page.setViewport({width:390,height:760});
    await page.waitForFunction(() => getComputedStyle(document.querySelector('.work-side')).position === 'static');
    await activate('a[href="#actions"]');
    assert.equal(await page.evaluate(() => {
        const rect = document.querySelector('#first').getBoundingClientRect();
        return rect.top >= document.querySelector('.work-nav').getBoundingClientRect().bottom && rect.bottom < innerHeight &&
            document.querySelector('.work-area').scrollWidth <= document.querySelector('.work-area').clientWidth;
    }), true);
    assert.deepEqual(errors, []);
});

test('先保存再切换不依赖懒加载，失败、重入和在途修改均不能放行', {timeout:30000}, async t => {
    const {state, writes, delayed, page, edit, activate, errors} = await openFixture(t, {loadMenu:false});
    const setAction = value => page.$eval('#f1', (form, path) => form.action = path, value);
    const hasConfirm = () => page.$eval('body', el => !!el.querySelector('.wb-confirm[open]'));
    const hash = () => page.evaluate(() => location.hash);
    await activate('#next');
    assert.equal(await hash(), '#canvas');
    assert.deepEqual(writes, []);
    await page.evaluate(() => history.replaceState(null, '', '#seo'));
    await edit('#price', '13');
    await activate('#next');
    await page.waitForSelector('.wb-toast.is-error');
    assert.equal(await hash(), '#seo');
    await edit('#price', '');
    await edit('#name', 'a');
    await page.$eval('#first', button => button.disabled = true);
    await activate('#create');
    assert.equal(await hasConfirm(), false);
    await page.$eval('#first', button => button.disabled = false);
    await page.$eval('#name', field => field.setCustomValidity('检查名称'));
    await activate('#create');
    assert.deepEqual(writes, []);
    await page.$eval('#name', field => field.setCustomValidity(''));
    state.error = true;
    await activate('#create');
    await page.waitForSelector('#meta[aria-invalid="true"]');
    assert.equal(await hasConfirm(), false);
    assert.deepEqual(writes, ['/save']);
    state.error = false;
    await setAction('/wait');
    await activate('#create');
    await activate('#create');
    await activate('#next');
    await edit('#name', 'b');
    (await delayed)();
    await page.waitForSelector('#f1:not([aria-busy])');
    assert.equal(await hasConfirm(), false);
    assert.equal(await hash(), '#seo');
    assert.deepEqual(writes, ['/save', '/wait']);
    await setAction('/save');
    await activate('#create');
    await page.waitForSelector('.wb-confirm[open]');
    assert.deepEqual(writes, ['/save', '/wait', '/save']);
    await activate('.wb-confirm-cancel');
    await page.waitForSelector('.wb-confirm:not([open])');
    assert.equal(writes.length, 3);
    await activate('#create');
    await page.waitForSelector('.wb-confirm[open]');
    await activate('.wb-confirm-ok');
    await page.waitForSelector('#target:not([aria-busy])');
    assert.deepEqual(writes, ['/save', '/wait', '/save', '/create']);
    assert.equal(state.payloads.at(-1).get('mode'), 'visual');
    await page.type('trix-editor', 'x');
    await page.waitForFunction(() => document.querySelector('#description').value.includes('x'));
    await activate('#next');
    await page.waitForFunction(() => location.hash === '#canvas');
    assert.deepEqual(writes, ['/save', '/wait', '/save', '/create', '/save']);
    assert.ok(state.payloads.at(-1).get('description').includes('x'));
    assert.deepEqual(errors, []);
});

test('正文尚未就绪时不提交临时内容，也不打开画布', {timeout:30000}, async t => {
    const {page, edit, activate, writes, errors} = await openFixture(t, {loadEditor:false});
    await edit('#name', 'changed');
    await activate('#next');
    await page.waitForSelector('.wb-toast.is-error');
    assert.equal(await page.$eval('.wb-toast-text', el => el.textContent), '编辑器尚未就绪');
    assert.equal(await page.evaluate(() => location.hash), '#seo');
    assert.deepEqual(writes, []);
    assert.deepEqual(errors, []);
});

for (const replace of ['保存端点', '切换目标']) test('先保存再切换忽略已替换的' + replace, {timeout:30000}, async t => {
    const {page, edit, activate, delayed, writes, errors} = await openFixture(t);
    await page.$eval('#f1', form => form.action = '/wait');
    await edit('#name', 'changed');
    await activate('#next');
    if (replace === '切换目标') await page.$eval('#next', anchor => anchor.href = '#unexpected');
    else await page.$eval('#f1', form => form.action = '/superseded');
    (await delayed)();
    await page.waitForSelector('#f1:not([aria-busy])');
    assert.equal(await page.evaluate(() => location.hash), '#seo');
    assert.deepEqual(writes, ['/wait']);
    assert.deepEqual(errors, []);
});
