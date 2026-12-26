const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));
const ui = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');

for (const [entry, prefix, side] of [['template', 'tpl', 'Left'], ['automation', 'auto', 'Palette']]) {
    test(entry + ' 侧栏切换、重复保存、迟到回执与失败重试', async t => {
        const browser = await puppeteer.launch({ executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless: true });
        t.after(() => browser.close());
        const page = await browser.newPage();
        const errors = [];
        let treeRequests = 0;
        page.on('pageerror', err => errors.push(err.message));
        await page.setRequestInterception(true);
        page.on('request', req => {
            const file = new URL(req.url()).pathname.replace(/^\/static\/js/, '');
            if (file === '/template/tree.js') treeRequests++;
            if (/^\/(automation|template|ui)\/[\w-]+\.js$/.test(file)) {
                return req.respond({ contentType: 'application/javascript', body: require('node:fs').readFileSync(file === '/ui/context-menu.js' ? path.join(ui, 'context-menu.js') : path.join(__dirname, '..', file)) });
            }
            return req.respond({contentType:'text/html', body:`<!doctype html><meta charset="utf-8">
                <template id="mail-canvas-texts">
                    <span data-mail-text="mcText">Text &amp; links</span>
                    <span data-mail-text="mcWaitMinutes">Delay ({count} min)</span>
                    <span data-mail-text="mcSaveFailed">失败 {reason}</span>
                </template>
                <aside id="${prefix}${side}" data-tabs>
                  <div role="tablist"><button id="blocks" role="tab" aria-selected="true" aria-controls="tplBlocksPane">组件</button>
                  <button role="tab" aria-controls="tplTreePane">结构</button></div>
                  <div id="tplBlocksPane"><div id="tplPalette"></div></div>
                  <div id="tplTreePane" hidden><div id="tplTree"></div></div>
                </aside><button id="${prefix}Toggle${side}"></button>
                <button id="${prefix}Close${side}"></button><button id="${prefix}Expand${side}Tab" hidden></button>
                <input id="${prefix}Name" value="初稿"><button id="${prefix}Save"></button><span id="${prefix}Status"></span>
                <input id="tplKey" value="sample"><input id="tplSubject" value="标题"><input id="tplVars" value="custom">`});
        });
        await page.goto('http://canvas.test/');
        for (const file of ['_util.js', 'request.js', 'tabs.js']) await page.addScriptTag({path:path.join(ui, file)});
        await page.evaluate(entry => import('/' + entry + '/index.js').then(() => true), entry);
        if (entry === 'template') {
            await page.evaluate(() => window.WBUI.scan(document));
            assert.match(await page.$eval('.tpl-palette-card', el => el.textContent), /Text & links/);
            await page.click('.tpl-palette-card');
            assert.equal(treeRequests,0);
            await page.focus('#blocks');
            await page.keyboard.press('End');
            await page.waitForSelector('.tpl-tree-row',{timeout:4000});
            await page.keyboard.press('Home');
            await page.keyboard.press('End');
            assert.equal(treeRequests,1);
        } else {
            assert.equal(await page.evaluate(async () => {
                const {nodeSummary} = await import('/automation/render.js');
                return nodeSummary({type:'delay', params:{minutes:15}});
            }), 'Delay (15 min)');
        }
        const result = await page.evaluate(async (p, side) => {
            const el = suffix => document.getElementById(p + suffix);
            el('Close' + side).click();
            const collapsed = el(side).dataset.collapsed;
            el('Expand' + side + 'Tab').click();
            const expanded = el('Toggle' + side).getAttribute('aria-pressed');
            const payloads = [];
            let respond;
            window.fetch = (_, init) => new Promise(resolve => {
                payloads.push(JSON.parse(init.body));
                respond = (data, status) => resolve(new Response(JSON.stringify({code:status, message:'', data}),
                    {status, headers:{'Content-Type':'application/json'}}));
            });
            const finish = async (data, status = 200) => {
                respond(data, status);
                for (let i = 0; el('Save').disabled && i < 120; i++) await new Promise(requestAnimationFrame);
                if (el('Save').disabled) throw new Error('保存按钮未恢复');
            };
            el('Save').click();
            document.dispatchEvent(new KeyboardEvent('keydown', {ctrlKey:true, key:'s'}));
            el('Name').value = '修改后';
            el('Name').dispatchEvent(new Event('input'));
            const receipt = {id:8, version:1, status:'draft', name:'初稿', triggerType:'manual', triggerFrequency:'every_time'};
            await finish(receipt);
            const pending = el('Status').textContent;
            el('Save').click();
            await finish({}, 409);
            const conflict = el('Status').textContent;
            el('Save').click();
            await finish({});
            const invalid = el('Status').textContent;
            el('Save').click();
            await finish({...receipt, version:2, name:'修改后'});
            return {collapsed, expanded, pending, conflict, invalid, payloads, saved:el('Status').textContent};
        }, prefix, side);
        assert.deepEqual(errors, []);
        assert.equal(result.collapsed, '1');
        assert.equal(result.expanded, 'true');
        assert.equal(result.payloads.length, 4);
        assert.equal(result.payloads[1].name, '修改后');
        assert.match(result.pending, /未保存/);
        assert.match(result.conflict, /刷新|失败/);
        assert.match(result.invalid, /失败/);
        assert.match(result.saved, /已保存/);
        if (prefix === 'tpl') {
            assert.equal(result.payloads[1].baseVersion, 1);
            assert.deepEqual(result.payloads[1].variables, ['custom', 'name']);
        } else assert.equal(result.payloads[1].id, 8);
    });
}
