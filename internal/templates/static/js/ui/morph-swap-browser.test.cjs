// 使用工作台实际的 Idiomorph、编辑器内核和公共控件包。空表单只负责发起请求，面板内编辑不触发表单提交。
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const puppeteer = require('/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const editor = path.join(__dirname, '../../../../..', 'pkg/builder/editor/assets/js/editor');
const scripts = new Map([
    ['/core.js', path.join(editor,'core.js')],
    ['/i18n.js', path.join(editor,'i18n.js')],
    ['/catalog.js', path.join(editor,'catalog.js')],
    ['/idiomorph.js', path.join(__dirname,'../../vendor/idiomorph/idiomorph.min.js')],
    ['/admin.js', path.join(__dirname,'admin-ui.bundle.min.js')],
]);

const requestForm = id => `<form id="${id}" data-write method="post" action="/panel?mode=same" novalidate
      data-write-builder="settings" data-write-target="#morph-content"
      data-write-swap="morph" data-write-sync="replace"></form>`;
const hostHTML = `<meta name="csrf-token" content="morph-token">
<div data-write-host><p data-write-status role="status" hidden></p>
  ${requestForm('morph-form')}${requestForm('password-form')}
  <div id="morph-content">${panel({title:'原标题',desc:'原描述'}, 0)}</div>
</div>`;

function panel(values, seq) {
    return `<div class="wb-field"><label>标题</label>
      <input id="morph-title" name="title" type="text" value="${values.title}"></div>
    <div class="wb-field"><label>描述</label>
      <textarea id="morph-desc" name="desc" rows="3">${values.desc}</textarea></div>
    <details id="fold" data-wb-section="appearance"><summary>外观</summary>展开内容</details>
    <div id="scroll" style="height:60px;overflow:auto"><div style="height:600px"></div></div>
    <script type="application/json" id="presets">{"seq":${seq}}</script>
    <p data-status data-seq="${seq}">已刷新</p>`;
}

function startServer() {
    const seen = [];
    const cancelled = [];
    let seq = 0;
    const server = http.createServer(async (req, res) => {
        let body = '';
        for await (const chunk of req) body += chunk;
        const url = new URL(req.url, 'http://localhost');
        seen.push({ path: url.pathname, url: req.url, body, token:req.headers['x-csrf-token'] });
        if (scripts.has(url.pathname)) {
            res.setHeader('Content-Type','text/javascript');
            res.end(fs.readFileSync(scripts.get(url.pathname)));
            return;
        }
        if (url.pathname === '/') {
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end(`<!doctype html><html lang="zh-CN"><body>${hostHTML}
<script src="/idiomorph.js"></script><script src="/admin.js"></script>
<script type="module">
import {morphHTML} from '/core.js';
WBUI.morphHTML=morphHTML;
WBUI.writeBase.registerPayloadBuilder('settings', form => ({owner:form.id,accessPassword:'hidden-draft'}));
window.replies=[];
window.exposed=[];
document.addEventListener('write:success',e=>{
    window.exposed.push(Object.keys(e.detail));
    window.replies.push(e.detail.owner.id);
});
window.__ready=true;
</script>
</body></html>`);
            return;
        }
        if (url.pathname === '/panel') {
            const mode = url.searchParams.get('mode');
            const values = mode === 'stale'
                ? { title: '服务端标题', desc: '服务端描述' }
                : mode === 'final'
                    ? { title: '最终标题', desc: '最终描述' }
                    : { title: '原标题ABC', desc: '原描述DEF' };
            const n = ++seq;
            if (mode === 'slow') {
                res.once('close', () => { if (!res.writableEnded) cancelled.push(n); });
                await new Promise(resolve => setTimeout(resolve, 450));
                if (res.destroyed) return;
            }
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            if (mode === 'fail') {
                res.statusCode = 422;
                res.end('<p data-ui-error role="alert">校验失败</p>');
            } else if (mode === 'unsafe') {
                res.end('<script>window.bad=true;</script>');
            } else res.end(panel(values, n));
            return;
        }
        res.statusCode = 404;
        res.end('not found');
    });
    return new Promise(resolve => {
        server.listen(0, '127.0.0.1', () => resolve({ server, seen, cancelled, origin: `http://127.0.0.1:${server.address().port}`, nextSeq: () => seq + 1 }));
    });
}

async function state(page) {
    return page.evaluate(() => {
        const title = document.getElementById('morph-title');
        const ids = Array.from(document.querySelectorAll('[id]')).map(node => node.id);
        return {
            titleSameNode: title === window.__titleNode,
            active: document.activeElement && document.activeElement.id,
            title: title.value,
            selection: [title.selectionStart, title.selectionEnd],
            desc: document.getElementById('morph-desc').value,
            seq: document.querySelector('[data-status]')?.getAttribute('data-seq'),
            open: document.getElementById('fold').open,
            scroll: document.getElementById('scroll').scrollTop,
            presets: JSON.parse(document.getElementById('presets').textContent).seq,
            uniqueIds: new Set(ids).size === ids.length,
            formConnected: !!document.getElementById('morph-form') && document.getElementById('morph-form').isConnected,
        };
    });
}

async function submit(page, mode, id='morph-form') {
    await page.evaluate((m,id) => {
        const form = document.getElementById(id);
        form.action='/panel?mode='+m;
        form.requestSubmit();
    }, mode, id);
}

async function refresh(page, mode, wantSeq) {
    await submit(page,mode);
    await page.waitForFunction(seq => document.querySelector('[data-status]')?.getAttribute('data-seq') === String(seq), { timeout: 4000 }, wantSeq);
    await page.waitForFunction(() => document.getElementById('morph-form')?.getAttribute('aria-busy') !== 'true', { timeout: 4000 });
    await new Promise(resolve => setTimeout(resolve, 80));
}

test('工作台原生更新：同值换入保留焦点、光标与选中，失焦后才跟随服务端', async () => {
    const { server, seen, origin, nextSeq } = await startServer();
    const browser = await puppeteer.launch({
        executablePath: '/usr/bin/google-chrome', headless: true,
        args: ['--no-sandbox', '--disable-gpu'],
    });
    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 1280, height: 900 });
        await page.goto(origin);
        await page.waitForFunction(() => window.__ready && !window.htmx && window.WBUI?.writeBase, {timeout:4000});

        // 用户编辑：标题追加文本并选中一段、描述追加文本。
        await page.click('#morph-title');
        await page.type('#morph-title', 'ABC');
        await page.evaluate(() => document.getElementById('morph-title').setSelectionRange(1, 3));
        await page.click('#morph-desc');
        await page.type('#morph-desc', 'DEF');
        await page.focus('#morph-title');
        await page.evaluate(() => {
            document.getElementById('morph-title').setSelectionRange(1, 3);
            document.getElementById('fold').open=true;
            document.getElementById('scroll').scrollTop=240;
            window.__titleNode = document.getElementById('morph-title');
        });

        // 第一次：服务端返回与本地一致的值。节点身份与全部状态都应保留。
        await refresh(page, 'same', nextSeq());
        const same = await state(page);
        assert.equal(same.titleSameNode, true, '同值换入不应重建焦点输入节点');
        assert.equal(same.active, 'morph-title', '焦点必须留在原输入');
        assert.equal(same.title, '原标题ABC', '焦点输入的值不能被同值片段重置');
        assert.deepEqual(same.selection, [1, 3], '光标选择区间必须保留');
        assert.equal(same.desc, '原描述DEF');
        assert.equal(same.open,true);
        assert.equal(same.scroll,240);
        assert.equal(same.presets,1);
        assert.equal(same.uniqueIds, true, 'morph 不得产生重复 id');
        assert.equal(same.formConnected, true, '宿主表单必须仍可用');

        // 第二次：服务端是旧值。焦点内输入不被覆盖（ignoreActiveValue），
        // 失焦字段以服务端为准；这正是 morph 的取舍，必须可验证。
        await refresh(page, 'stale', nextSeq());
        const stale = await state(page);
        assert.equal(stale.titleSameNode, true);
        assert.equal(stale.active, 'morph-title');
        assert.equal(stale.title, '原标题ABC', '焦点内输入不得被服务端的旧值覆盖');
        assert.deepEqual(stale.selection, [1, 3], '交换后光标区间不得跳走');
        assert.equal(stale.desc, '服务端描述', '失焦字段应跟随服务端');
        assert.equal(stale.uniqueIds, true);

        // 第三次：失焦后再换入，标题也应跟随服务端。
        await page.evaluate(() => document.getElementById('morph-title').blur());
        await refresh(page, 'final', nextSeq());
        const final = await state(page);
        assert.notEqual(final.active, 'morph-title', '失焦后焦点不应回到输入');
        assert.equal(final.title, '最终标题', '失焦后输入应跟随服务端');
        assert.equal(final.desc, '最终描述');
        assert.equal(final.uniqueIds, true);

        // 三次请求都真实发出，且每次只发一次。
        assert.equal(seen.filter(entry => entry.path === '/panel').length, 3);
        assert.ok(seen.filter(entry => entry.path === '/panel').every(entry=>entry.token==='morph-token'));
        assert.deepEqual(await page.evaluate(()=>window.replies),Array(3).fill('morph-form'));
        assert.deepEqual(await page.evaluate(()=>window.exposed),Array(3).fill(['owner']));
        assert.ok(seen.filter(entry=>entry.path==='/panel').every(entry=>JSON.parse(entry.body).accessPassword==='hidden-draft'));
        await page.close();
    } finally {
        await browser.close();
        await new Promise(resolve => server.close(resolve));
    }
});

test('同目标取消旧请求，跨表单替换保持最新结果；失败与可执行脚本均不覆盖草稿',async () => {
    const {server,origin,seen,cancelled}=await startServer();
    const browser=await puppeteer.launch({executablePath:'/usr/bin/google-chrome',headless:true,args:['--no-sandbox','--disable-gpu']});
    try {
        const page=await browser.newPage();
        page.setDefaultTimeout(4000);
        await page.goto(origin);
        await page.waitForFunction(()=>window.__ready);
        for (const [index,id] of ['morph-form','password-form'].entries()) {
            const started=page.waitForRequest(r=>r.url().endsWith('mode=slow'));
            await submit(page,'slow');
            await started;
            await submit(page,'final',id);
            await page.waitForFunction(n=>window.replies.length===n,{},index+1);
            await page.waitForFunction(()=>!document.querySelector('[aria-busy=true]'));
        }
        await new Promise(resolve=>setTimeout(resolve,500));
        assert.deepEqual(cancelled,[1,3]);
        assert.deepEqual(await page.evaluate(()=>window.replies),['morph-form','password-form']);
        assert.equal((await state(page)).seq,'4');
        await page.focus('#morph-title');
        await page.type('#morph-title','草稿');
        const draft=await state(page);
        for (const mode of ['fail','unsafe']) {
            await submit(page,mode);
            await page.waitForFunction(()=>!document.querySelector('[aria-busy=true]'));
            assert.match(await page.$eval('[data-write-status]',el=>el.textContent),mode==='fail'?/校验失败/:/有效 HTML/);
            assert.deepEqual(await state(page),draft);
        }
        assert.equal(await page.evaluate(()=>window.bad),undefined);
        assert.deepEqual(await page.evaluate(()=>window.replies),['morph-form','password-form']);
        assert.equal(seen.filter(entry=>entry.path==='/panel').length,6);
    } finally {
        await browser.close();
        await new Promise(resolve=>server.close(resolve));
    }
});
