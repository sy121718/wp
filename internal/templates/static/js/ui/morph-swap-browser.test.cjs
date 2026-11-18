// innerMorph 的真实浏览器判据（工作台面板同形宿主）。
//
// 工作台的页面设置 / 评分 / 全局面板用 hx-swap="innerMorph" 把服务端片段
// 换进稳定 ID 的目标。这里用仓内 htmx 4 与写基座跑真实 Chrome，锁定两件事：
//
//   1. 同值片段换入时，焦点元素保持同一节点，输入值与光标不重置；
//   2. 服务端值与本地不同时，焦点内的输入不被覆盖（htmx 的 ignoreActiveValue），
//      失焦字段照常以服务端为准；失焦后再换入则全部跟随服务端。
//
// 这些是 morph 的取舍而不是「所有状态都保留」：媒体 / iframe 状态不在本用例内，
// 工作台面板也没有这类元素。下拉 / 复选框的 selected 属性同步另有取舍（见报告），
// 本用例只把「焦点输入与文本域」这两类已确认的稳定行为钉住，不把未确认的状态
// 写成断言。
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const puppeteer = require('/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');

const hostHTML = `<meta name="csrf-token" content="morph-token">
<form id="morph-form" data-write hx-post="/panel?mode=same"
      hx-trigger="morph:refresh from:body" hx-target="#morph-content"
      hx-swap="innerMorph" hx-sync="this:replace">
  <p data-write-status role="status" hidden></p>
  <div id="morph-content">
    <div class="wb-field"><label>标题</label>
      <input id="morph-title" name="title" type="text" value="原标题"></div>
    <div class="wb-field"><label>描述</label>
      <textarea id="morph-desc" name="desc" rows="3">原描述</textarea></div>
    <p data-status>初始</p>
  </div>
</form>`;

function panel(values, seq) {
    return `<div class="wb-field"><label>标题</label>
      <input id="morph-title" name="title" type="text" value="${values.title}"></div>
    <div class="wb-field"><label>描述</label>
      <textarea id="morph-desc" name="desc" rows="3">${values.desc}</textarea></div>
    <p data-status data-seq="${seq}">已刷新</p>`;
}

function startServer() {
    const seen = [];
    let seq = 0;
    const server = http.createServer(async (req, res) => {
        let body = '';
        for await (const chunk of req) body += chunk;
        const url = new URL(req.url, 'http://localhost');
        seen.push({ path: url.pathname, url: req.url, body });
        if (url.pathname === '/') {
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end(`<!doctype html><html lang="zh-CN"><body>${hostHTML}
<script>${fs.readFileSync(path.join(UI_SRC, 'htmx.min.js'), 'utf8')}</script>
<script>${fs.readFileSync(path.join(UI_SRC, 'write-base.js'), 'utf8')}</script>
<script>htmx.process(document.body); window.__ready = true;</script>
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
            seq += 1;
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end(panel(values, seq));
            return;
        }
        res.statusCode = 404;
        res.end('not found');
    });
    return new Promise(resolve => {
        server.listen(0, '127.0.0.1', () => resolve({ server, seen, origin: `http://127.0.0.1:${server.address().port}`, nextSeq: () => seq + 1 }));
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
            uniqueIds: new Set(ids).size === ids.length,
            formConnected: !!document.getElementById('morph-form') && document.getElementById('morph-form').isConnected,
        };
    });
}

async function refresh(page, mode, wantSeq) {
    await page.evaluate(m => {
        const form = document.getElementById('morph-form');
        form.setAttribute('hx-post', '/panel?mode=' + m);
        htmx.process(form);
        document.body.dispatchEvent(new CustomEvent('morph:refresh', { bubbles: true }));
    }, mode);
    await page.waitForFunction(seq => document.querySelector('[data-status]')?.getAttribute('data-seq') === String(seq), { timeout: 4000 }, wantSeq);
    await page.waitForFunction(() => document.getElementById('morph-form')?.getAttribute('aria-busy') !== 'true', { timeout: 4000 });
    await new Promise(resolve => setTimeout(resolve, 80));
}

test('innerMorph：同值换入保留焦点、光标与选中，失焦后才跟随服务端', async () => {
    const { server, seen, origin, nextSeq } = await startServer();
    const browser = await puppeteer.launch({
        executablePath: '/usr/bin/google-chrome', headless: true,
        args: ['--no-sandbox', '--disable-gpu'],
    });
    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 1280, height: 900 });
        await page.goto(origin);
        await page.waitForFunction(() => window.__ready && window.htmx && window.WBUI?.writeBase);

        // 用户编辑：标题追加文本并选中一段、描述追加文本。
        await page.click('#morph-title');
        await page.type('#morph-title', 'ABC');
        await page.evaluate(() => document.getElementById('morph-title').setSelectionRange(1, 3));
        await page.click('#morph-desc');
        await page.type('#morph-desc', 'DEF');
        await page.focus('#morph-title');
        await page.evaluate(() => {
            document.getElementById('morph-title').setSelectionRange(1, 3);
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
        await page.close();
    } finally {
        await browser.close();
        await new Promise(resolve => server.close(resolve));
    }
});
