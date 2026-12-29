const test = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');

const chromePath = process.env.GOWP_CHROME || '/usr/bin/google-chrome';
const puppeteerModule = process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core';
const puppeteer = require(puppeteerModule);

const repoRoot = path.resolve(__dirname, '../../../../..');
const themeSettingsJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/theme-settings.js'), 'utf8');
const themeCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/theme.min.css'), 'utf8');

function pageHtml() {
    return `<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}</style></head>
<body>
<button type="button" data-theme-discard disabled>放弃未保存变更</button>
<section class="card card-body theme-preview-card" data-theme-preview-card>
  <div class="theme-preview-stage" data-theme-preview-scope>
    <div class="theme-preview-surface">
      <h3 class="theme-preview-heading">示例主题</h3>
      <p class="theme-preview-body">正文 <a class="theme-preview-link" href="#theme-settings-form">链接</a></p>
      <input type="text" class="theme-preview-input" value="输入框" readonly>
      <button type="button" class="theme-preview-btn">按钮</button>
    </div>
  </div>
</section>
<script type="application/json" id="theme-settings-json">{"colors":{"primary":"#114488"},"button":{"radius":"8px"}}</script>
<form id="theme-settings-form" data-project-id="proj-a">
  <div class="form-field"><label class="form-label" for="p">主色</label><input id="p" name="colors.primary" type="text"></div>
  <div class="form-field"><label class="form-label" for="b">背景</label><input id="b" name="colors.background" type="text"></div>
  <div class="form-field"><label class="form-label" for="r">按钮圆角</label><select id="r" name="button.radius"><option value="">默认</option><option value="4px">4px</option><option value="8px">8px</option><option value="999px">胶囊</option></select></div>
  <div class="form-field"><label class="form-label" for="header">页头模板</label><select id="header" name="headerTemplateId"><option value="">默认</option><option value="h1">页头</option></select></div>
</form>
<script>${themeSettingsJs}</script>
</body></html>`;
}

test('Group F: 主题设置实时预览作用域隔离、继承/覆盖区分、单项复位、安全过滤与放弃未保存变更', async () => {
    const server = http.createServer((req, res) => {
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(pageHtml());
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const url = `http://127.0.0.1:${server.address().port}/`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        await page.goto(url, { waitUntil: 'domcontentloaded' });

        // 1. 初始状态：primary/radius 为 override，background 为 inherited；discard 按钮禁用；预览变量仅在 scope 上。
        const init = await page.evaluate(() => ({
            pState: document.getElementById('p').closest('.form-field').dataset.themeState,
            bState: document.getElementById('b').closest('.form-field').dataset.themeState,
            discardDisabled: document.querySelector('[data-theme-discard]').disabled,
            scopePrimary: document.querySelector('[data-theme-preview-scope]').style.getPropertyValue('--tp-primary'),
            rootPrimary: document.documentElement.style.getPropertyValue('--tp-primary'),
            bodyPrimary: document.body.style.getPropertyValue('--tp-primary'),
        }));
        assert.equal(init.pState, 'override');
        assert.equal(init.bState, 'inherited');
        assert.equal(init.discardDisabled, true);
        assert.equal(init.scopePrimary, '#114488');
        assert.equal(init.rootPrimary, '', '不得污染 :root');
        assert.equal(init.bodyPrimary, '', '不得污染 body');

        // 2. 编辑颜色和圆角 -> 仅 preview scope 更新，discard 启用；注入非法 CSS 值被拦截。
        await page.evaluate(() => {
            const p = document.getElementById('p');
            p.value = '#aa2233';
            p.dispatchEvent(new Event('input', { bubbles: true }));
            const b = document.getElementById('b');
            b.value = 'red;background:url(evil)';
            b.dispatchEvent(new Event('input', { bubbles: true }));
            const r = document.getElementById('r');
            r.value = '999px';
            r.dispatchEvent(new Event('change', { bubbles: true }));
        });
        const edited = await page.evaluate(() => ({
            discardDisabled: document.querySelector('[data-theme-discard]').disabled,
            scopePrimary: document.querySelector('[data-theme-preview-scope]').style.getPropertyValue('--tp-primary'),
            scopeBg: document.querySelector('[data-theme-preview-scope]').style.getPropertyValue('--tp-bg'),
            scopeRadius: document.querySelector('[data-theme-preview-scope]').style.getPropertyValue('--tp-btn-radius'),
            rootPrimary: document.documentElement.style.getPropertyValue('--tp-primary'),
        }));
        assert.equal(edited.discardDisabled, false);
        assert.equal(edited.scopePrimary, '#aa2233');
        assert.equal(edited.scopeBg, '', '非法 CSS 值不得写入预览变量');
        assert.equal(edited.scopeRadius, '999px');
        assert.equal(edited.rootPrimary, '');

        // 3. 单项复位 primary -> 回到 inherited，预览变量移除。
        await page.click('[data-theme-field-reset="colors.primary"]');
        const afterReset = await page.evaluate(() => ({
            pVal: document.getElementById('p').value,
            pState: document.getElementById('p').closest('.form-field').dataset.themeState,
            scopePrimary: document.querySelector('[data-theme-preview-scope]').style.getPropertyValue('--tp-primary'),
        }));
        assert.equal(afterReset.pVal, '');
        assert.equal(afterReset.pState, 'inherited');
        assert.equal(afterReset.scopePrimary, '');

        // 4. 放弃未保存变更 -> 全部恢复初始快照并禁用 discard。
        await page.click('[data-theme-discard]');
        const afterDiscard = await page.evaluate(() => ({
            pVal: document.getElementById('p').value,
            bVal: document.getElementById('b').value,
            rVal: document.getElementById('r').value,
            discardDisabled: document.querySelector('[data-theme-discard]').disabled,
            scopePrimary: document.querySelector('[data-theme-preview-scope]').style.getPropertyValue('--tp-primary'),
            scopeRadius: document.querySelector('[data-theme-preview-scope]').style.getPropertyValue('--tp-btn-radius'),
        }));
        assert.equal(afterDiscard.pVal, '#114488');
        assert.equal(afterDiscard.bVal, '');
        assert.equal(afterDiscard.rVal, '8px');
        assert.equal(afterDiscard.discardDisabled, true);
        assert.equal(afterDiscard.scopePrimary, '#114488');
        assert.equal(afterDiscard.scopeRadius, '8px');

        // 5. 全表单基线（headerTemplateId + submit 在途新改动 + write:success/write:error）。
        const flow = await page.evaluate(() => {
            const form = document.getElementById('theme-settings-form');
            const p = document.getElementById('p');
            const h = document.getElementById('header');
            const d = document.querySelector('[data-theme-discard]');
            h.value = 'h1';
            h.dispatchEvent(new Event('change', { bubbles: true }));
            const headerOnlyDiscardDisabled = d.disabled;

            // 模拟提交 #123456 期间用户又改成了 #778899，随后 write:success 返回确认。
            p.value = '#123456';
            p.dispatchEvent(new Event('input', { bubbles: true }));
            form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
            p.value = '#778899';
            p.dispatchEvent(new Event('input', { bubbles: true }));
            form.dispatchEvent(new CustomEvent('write:success', { bubbles: true }));
            const dirtyAfterInflightEdit = !d.disabled;
            const valKeptAfterSave = p.value;

            // 放弃应回到已确认提交的 #123456 与 h1，而不是旧基线 #114488。
            d.click();
            const afterDiscardSaved = { primary: p.value, header: h.value, disabled: d.disabled };

            // 模拟保存失败：基线不得推进。
            p.value = '#abcdef';
            p.dispatchEvent(new Event('input', { bubbles: true }));
            form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
            form.dispatchEvent(new CustomEvent('write:error', { bubbles: true }));
            d.click();
            const afterErrorDiscard = p.value;

            return { headerOnlyDiscardDisabled, dirtyAfterInflightEdit, valKeptAfterSave, afterDiscardSaved, afterErrorDiscard };
        });
        assert.equal(flow.headerOnlyDiscardDisabled, false, '仅改 headerTemplateId 也必须启用放弃按钮');
        assert.equal(flow.dirtyAfterInflightEdit, true, '提交期间新改动必须保持未保存态');
        assert.equal(flow.valKeptAfterSave, '#778899', '保存成功后不得覆盖提交期间的新改动');
        assert.deepEqual(flow.afterDiscardSaved, { primary: '#123456', header: 'h1', disabled: true });
        assert.equal(flow.afterErrorDiscard, '#123456', '保存失败不得推进基线');
    } finally {
        await browser.close();
        server.close();
    }
});

test('Group F (统一基线): 保存期间继续编辑并回车、失败、重试、成功后放弃，两种脚本顺序均一致', async () => {
    const bundleJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/admin-ui.bundle.min.js'), 'utf8');
    for (const reversed of [false, true]) {
        let posted = [];
        let mode = 'hold-ok';
        let finish;
        const server = http.createServer((req, res) => {
            if (req.method === 'POST') {
                let data = '';
                req.on('data', c => data += c);
                req.on('end', () => {
                    posted.push(data);
                    if (mode === 'fail-422') {
                        res.writeHead(422, { 'Content-Type': 'text/html; charset=utf-8' });
                        res.end('<div role="alert" data-ui-error><p>保存失败</p></div>');
                        return;
                    }
                    if (mode === 'ok-now') {
                        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
                        res.end('<div>保存成功</div>');
                        return;
                    }
                    finish = () => {
                        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
                        res.end('<div>保存成功</div>');
                    };
                });
                return;
            }
            const scripts = reversed
                ? `<script>${themeSettingsJs}</script><script>${bundleJs}</script>`
                : `<script>${bundleJs}</script><script>${themeSettingsJs}</script>`;
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            res.end(`<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}</style></head>
<body>
<button type="button" data-theme-discard disabled>放弃未保存变更</button>
<script type="application/json" id="theme-settings-json">{"colors":{"primary":"#114488"},"button":{"radius":"8px"}}</script>
<button form="theme-settings-form" id="save" type="submit">保存</button>
<form data-write data-dirty-guard method="post" action="/save" data-write-target="result" data-write-swap="innerHTML" id="theme-settings-form" data-project-id="proj-a">
  <input type="hidden" name="csrf_token" value="tok">
  <div class="form-field"><label class="form-label" for="p">主色</label><input id="p" name="colors.primary" type="text"></div>
  <div class="form-field"><label class="form-label" for="b">背景</label><input id="b" name="colors.background" type="text"></div>
  <div class="form-field"><label class="form-label" for="r">按钮圆角</label><select id="r" name="button.radius"><option value="">默认</option><option value="4px">4px</option><option value="8px">8px</option><option value="999px">胶囊</option></select></div>
  <select name="headerTemplateId" id="header"><option value="">默认</option><option value="h1">页头</option></select>
  <div data-write-status hidden></div><div data-write-result hidden></div>
</form>
${scripts}
</body></html>`);
        });
        await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
        const url = `http://127.0.0.1:${server.address().port}/`;
        const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
        try {
            const page = await browser.newPage();
            await page.goto(url, { waitUntil: 'networkidle0' });
            await page.evaluate(() => {
                window.done = 0;
                document.addEventListener('write:success', () => { window.done++; });
            });
            const edit = (val) => page.$eval('#p', (p, v) => {
                p.value = v;
                p.dispatchEvent(new Event('input', { bubbles: true }));
            }, val);

            // 1) 提交 #123456，在途改为 #778899 并按 Enter（重复提交必须忽略）
            await edit('#123456');
            await page.click('#save');
            for (let n = 0; n < 50 && !finish; n++) await new Promise(r => setTimeout(r, 20));
            assert.ok(finish, '应捕获在途请求');
            await edit('#778899');
            await page.focus('#p');
            await page.keyboard.press('Enter');
            await new Promise(r => setTimeout(r, 60));
            finish();
            await page.waitForFunction(() => window.done === 1, { timeout: 2500 });

            const flags = await page.$eval('form', f => ({
                guard: f.dataset.dirty,
                saved: f.dataset.saveState,
                discardEnabled: !document.querySelector('[data-theme-discard]').disabled,
            }));
            assert.equal(posted.length, 1, `reversed=${reversed}: 重复回车不得发出第二次 POST`);
            assert.equal(flags.guard, '1', `reversed=${reversed}: 未提交改动必须保持 data-dirty="1"`);
            assert.notEqual(flags.saved, 'saved', `reversed=${reversed}: 未提交改动不得标 saved`);
            assert.equal(flags.discardEnabled, true, `reversed=${reversed}: 放弃按钮必须可用`);

            // 2) 改为 #000000 后放弃 -> 回到已确认的 #123456 且清除 data-dirty
            await edit('#000000');
            await page.click('[data-theme-discard]');
            const afterDiscard = await page.$eval('#p', p => ({
                val: p.value,
                guard: document.querySelector('form').dataset.dirty || null,
            }));
            assert.deepEqual(afterDiscard, { val: '#123456', guard: null });

            // 3) 保存失败 422 -> 基线仍为 #123456，放弃回到 #123456
            mode = 'fail-422';
            await edit('#223344');
            await page.click('#save');
            await page.waitForSelector('[data-write-status]:not([hidden])', { timeout: 2500 });
            const afterFail = await page.$eval('form', f => ({ guard: f.dataset.dirty, saved: f.dataset.saveState }));
            assert.equal(afterFail.guard, '1');
            assert.notEqual(afterFail.saved, 'saved');
            await page.click('[data-theme-discard]');
            assert.equal(await page.$eval('#p', p => p.value), '#123456');

            // 4) 重试保存成功 -> 基线推进到 #334455，清脏且标 saved
            mode = 'ok-now';
            await edit('#334455');
            await page.click('#save');
            await page.waitForFunction(() => window.done === 2, { timeout: 2500 });
            const afterRetry = await page.$eval('form', f => ({
                guard: f.dataset.dirty || null,
                saved: f.dataset.saveState,
                discardDisabled: document.querySelector('[data-theme-discard]').disabled,
            }));
            assert.deepEqual(afterRetry, { guard: null, saved: 'saved', discardDisabled: true });
        } finally {
            await browser.close();
            server.close();
        }
    }
});

test('Group F (前端取消提交): 首次 submit 被 preventDefault 拦截后，再保存须使用真正提交的基线', async () => {
    const bundleJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/admin-ui.bundle.min.js'), 'utf8');
    let posted = [];
    let finish;
    const server = http.createServer((req, res) => {
        if (req.method === 'POST') {
            let data = '';
            req.on('data', c => data += c);
            req.on('end', () => {
                posted.push(data);
                finish = () => {
                    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
                    res.end('<div>保存成功</div>');
                };
            });
            return;
        }
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(`<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}</style></head>
<body>
<button type="button" data-theme-discard disabled>放弃未保存变更</button>
<script type="application/json" id="theme-settings-json">{"colors":{"primary":"#114488"},"button":{"radius":"8px"}}</script>
<button form="theme-settings-form" id="save" type="submit">保存</button>
<form data-write data-dirty-guard method="post" action="/save" data-write-target="result" data-write-swap="innerHTML" id="theme-settings-form" data-project-id="proj-a">
  <input type="hidden" name="csrf_token" value="tok">
  <div class="form-field"><label class="form-label" for="p">主色</label><input id="p" name="colors.primary" type="text"></div>
  <div class="form-field"><label class="form-label" for="b">背景</label><input id="b" name="colors.background" type="text"></div>
  <div class="form-field"><label class="form-label" for="r">按钮圆角</label><select id="r" name="button.radius"><option value="">默认</option><option value="4px">4px</option><option value="8px">8px</option><option value="999px">胶囊</option></select></div>
  <select name="headerTemplateId" id="header"><option value="">默认</option><option value="h1">页头</option></select>
  <div data-write-status hidden></div><div data-write-result hidden></div>
</form>
<script>${bundleJs}</script><script>${themeSettingsJs}</script>
</body></html>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const url = `http://127.0.0.1:${server.address().port}/`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        await page.goto(url, { waitUntil: 'networkidle0' });
        await page.evaluate(() => {
            window.done = false;
            document.addEventListener('write:success', () => { window.done = true; });
        });
        const edit = (val) => page.$eval('#p', (p, v) => {
            p.value = v;
            p.dispatchEvent(new Event('input', { bubbles: true }));
        }, val);
        await page.$eval('form', f => f.addEventListener('submit', e => e.preventDefault(), { once: true }));
        await edit('#112233');
        await page.click('#save');
        await edit('#123456');
        await page.click('#save');
        for (let n = 0; n < 50 && !finish; n++) await new Promise(r => setTimeout(r, 20));
        assert.ok(finish, '第二次提交应真实发出请求');
        finish();
        await page.waitForFunction(() => window.done, { timeout: 2500 });
        const flags = await page.$eval('form', f => ({
            guard: f.dataset.dirty || null,
            dirty: !document.querySelector('[data-theme-discard]').disabled,
        }));
        await edit('#000000');
        await page.click('[data-theme-discard]');
        const primary = await page.$eval('#p', p => p.value);
        assert.deepEqual({ ...flags, primary, count: posted.length }, { guard: null, dirty: false, primary: '#123456', count: 1 });
    } finally {
        await browser.close();
        server.close();
    }
});

test('Group F (动态菜单行): 删行保护、增删回原状、四行上限撤销与保存后再修改', async () => {
    const bundleJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/admin-ui.bundle.min.js'), 'utf8');
    const server = http.createServer((req, res) => {
        if (req.method === 'POST') {
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            res.end('<div>保存成功</div>');
            return;
        }
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(`<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}</style></head>
<body>
<button type="button" data-theme-discard disabled>放弃未保存变更</button>
<script type="application/json" id="theme-settings-json">{"colors":{"primary":"#114488"},"button":{"radius":"8px"}}</script>
<button form="theme-settings-form" id="save" type="submit">保存</button>
<form data-write data-dirty-guard method="post" action="/save" data-write-target="result" data-write-swap="innerHTML" id="theme-settings-form" data-project-id="proj-a">
  <input type="hidden" name="csrf_token" value="tok">
  <div class="form-field"><label class="form-label" for="p">主色</label><input id="p" name="colors.primary" type="text"></div>
  <div data-write-status hidden></div><div data-write-result hidden></div>
  <button type="button" data-mb-custom-add>添加</button>
  <div data-mb-custom-list>
    <div data-mb-custom-row>
      <input name="mobileToolbarCustomLabel" value="客服">
      <input name="mobileToolbarCustomURL" value="/help">
      <select name="mobileToolbarCustomIcon"><option value="chat">消息</option></select>
      <button type="button" data-mb-custom-del>移除</button>
    </div>
  </div>
  <template data-mb-custom-tpl>
    <div data-mb-custom-row>
      <input name="mobileToolbarCustomLabel" value="客服">
      <input name="mobileToolbarCustomURL" value="/help">
      <select name="mobileToolbarCustomIcon"><option value="chat">消息</option></select>
      <button type="button" data-mb-custom-del>移除</button>
    </div>
  </template>
</form>
<script>${bundleJs}</script><script>${themeSettingsJs}</script>
</body></html>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const url = `http://127.0.0.1:${server.address().port}/`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        await page.goto(url, { waitUntil: 'networkidle0' });
        await page.evaluate(() => {
            window.savedCount = 0;
            document.addEventListener('write:success', () => { window.savedCount++; });
        });
        const state = () => page.evaluate(() => ({
            count: document.querySelectorAll('[data-mb-custom-row]').length,
            canDiscard: !document.querySelector('[data-theme-discard]').disabled,
            guarded: window.WBUI.dirty.any(),
            addDisabled: document.querySelector('[data-mb-custom-add]').disabled,
        }));

        // 1) 删除已保存菜单行 -> 触发未保存保护；放弃 -> 完整恢复
        await page.click('[data-mb-custom-del]');
        const removed = await state();
        await page.click('[data-theme-discard]');
        const restored = await state();
        assert.deepEqual(removed, { count: 0, canDiscard: true, guarded: true, addDisabled: false });
        assert.deepEqual(restored, { count: 1, canDiscard: false, guarded: false, addDisabled: false });

        // 2) 新增一行后再移除新增行 -> 回到原状（无脏、禁用放弃）
        await page.click('[data-mb-custom-add]');
        assert.equal((await state()).guarded, true);
        await page.$$eval('[data-mb-custom-del]', btns => btns[btns.length - 1].click());
        assert.deepEqual(await state(), { count: 1, canDiscard: false, guarded: false, addDisabled: false });

        // 3) 触达 4 行上限 -> 添加按钮禁用；放弃 -> 恢复 1 行并重新启用添加按钮
        await page.click('[data-mb-custom-add]');
        await page.click('[data-mb-custom-add]');
        await page.click('[data-mb-custom-add]');
        assert.deepEqual(await state(), { count: 4, canDiscard: true, guarded: true, addDisabled: true });
        await page.click('[data-theme-discard]');
        assert.deepEqual(await state(), { count: 1, canDiscard: false, guarded: false, addDisabled: false });

        // 4) 新增并改文案 -> 保存成功 -> 再删除 -> 放弃应恢复为已保存的 2 行及新文案
        await page.click('[data-mb-custom-add]');
        await page.$$eval('input[name="mobileToolbarCustomLabel"]', inputs => {
            inputs[1].value = '工单';
            inputs[1].dispatchEvent(new Event('input', { bubbles: true }));
        });
        await page.click('#save');
        await page.waitForFunction(() => window.savedCount === 1, { timeout: 2500 });
        assert.deepEqual(await state(), { count: 2, canDiscard: false, guarded: false, addDisabled: false });
        await page.$$eval('[data-mb-custom-del]', btns => btns[1].click());
        assert.deepEqual(await state(), { count: 1, canDiscard: true, guarded: true, addDisabled: false });
        await page.click('[data-theme-discard]');
        const afterDiscardSaved = await page.evaluate(() => ({
            count: document.querySelectorAll('[data-mb-custom-row]').length,
            labels: Array.from(document.querySelectorAll('input[name="mobileToolbarCustomLabel"]')).map(i => i.value),
            canDiscard: !document.querySelector('[data-theme-discard]').disabled,
            guarded: window.WBUI.dirty.any(),
        }));
        assert.deepEqual(afterDiscardSaved, { count: 2, labels: ['客服', '工单'], canDiscard: false, guarded: false });
    } finally {
        await browser.close();
        server.close();
    }
});

test('Group F (增强下拉同步): 键盘选择全局模板/圆角/动态菜单后放弃或单项复位，显示与 aria-selected 一致且零写请求', async () => {
    const bundleJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/admin-ui.bundle.min.js'), 'utf8');
    let posts = 0;
    const server = http.createServer((req, res) => {
        if (req.method === 'POST') {
            posts++;
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            res.end('<div>ok</div>');
            return;
        }
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(`<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}</style></head>
<body>
<button type="button" data-theme-discard disabled>放弃未保存变更</button>
<script type="application/json" id="theme-settings-json">{"colors":{"primary":"#114488"},"button":{"radius":"8px"}}</script>
<button form="theme-settings-form" id="save" type="submit">保存</button>
<form data-write data-dirty-guard method="post" action="/save" data-write-target="result" data-write-swap="innerHTML" id="theme-settings-form" data-project-id="proj-a">
  <input type="hidden" name="csrf_token" value="tok">
  <div class="form-field"><label class="form-label" for="r">按钮圆角</label><select id="r" name="button.radius" class="form-select"><option value="">默认</option><option value="4px">4px</option><option value="8px">8px</option><option value="999px">胶囊</option></select></div>
  <select name="headerTemplateId" class="form-select" id="tsf-headerTemplateId"><option value="">默认</option><option value="h1">页头</option></select>
  <select name="footerTemplateId" class="form-select" id="tsf-footerTemplateId"><option value="">默认</option><option value="f1">页脚</option></select>
  <select name="announcementTemplateId" class="form-select" id="tsf-announcementTemplateId"><option value="">默认</option><option value="a1">公告</option></select>
  <select name="popupTemplateId" class="form-select" id="tsf-popupTemplateId"><option value="">默认</option><option value="p1">弹窗</option></select>
  <div data-write-status hidden></div><div data-write-result hidden></div>
  <button type="button" data-mb-custom-add>添加</button>
  <div data-mb-custom-list>
    <div data-mb-custom-row>
      <input name="mobileToolbarCustomLabel" value="客服">
      <input name="mobileToolbarCustomURL" value="/help">
      <select name="mobileToolbarCustomIcon" class="form-select" id="tsf-mb-icon"><option value="chat">消息</option><option value="phone">电话</option></select>
      <button type="button" data-mb-custom-del>移除</button>
    </div>
  </div>
  <template data-mb-custom-tpl>
    <div data-mb-custom-row>
      <input name="mobileToolbarCustomLabel" value="客服">
      <input name="mobileToolbarCustomURL" value="/help">
      <select name="mobileToolbarCustomIcon" class="form-select"><option value="chat">消息</option><option value="phone">电话</option></select>
      <button type="button" data-mb-custom-del>移除</button>
    </div>
  </template>
</form>
<script>${bundleJs}</script><script>${themeSettingsJs}</script>
</body></html>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const url = `http://127.0.0.1:${server.address().port}/`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        await page.goto(url, { waitUntil: 'networkidle0' });
        const snap = (sel) => page.$eval(sel, el => {
            const wbs = el.closest('.wbs');
            const selected = wbs ? Array.from(wbs.querySelectorAll('[role="option"][aria-selected="true"]')).map(li => li.textContent.trim()) : [];
            return {
                value: new FormData(el.form).get(el.name),
                visible: wbs?.querySelector('.wbs-value')?.textContent?.trim() || '',
                ariaSelected: selected,
                dirty: window.WBUI.dirty.any(),
                canDiscard: !document.querySelector('[data-theme-discard]').disabled,
            };
        });
        const pickNext = async (sel) => {
            await page.click(`${sel} + .wbs-trigger`);
            await page.keyboard.press('ArrowDown');
            await page.keyboard.press('Enter');
        };

        const ids = ['#tsf-headerTemplateId', '#tsf-footerTemplateId', '#tsf-announcementTemplateId', '#tsf-popupTemplateId', '#tsf-mb-icon'];
        const initial = {};
        for (const id of ids) initial[id] = await snap(id);
        const initRadius = await snap('#r');
        assert.deepEqual(initRadius, { value: '8px', visible: '8px', ariaSelected: ['8px'], dirty: false, canDiscard: false });

        // 1) 键盘修改全部槽位与动态菜单下拉，再点放弃
        for (const id of ids) await pickNext(id);
        await pickNext('#r');
        assert.equal((await snap('#tsf-headerTemplateId')).value, 'h1');
        assert.equal((await snap('#tsf-headerTemplateId')).visible, '页头');
        assert.equal((await snap('#tsf-mb-icon')).value, 'phone');
        assert.equal((await snap('#tsf-mb-icon')).visible, '电话');
        assert.equal((await snap('#r')).value, '999px');
        assert.equal((await snap('#r')).visible, '胶囊');

        await page.click('[data-theme-discard]');
        for (const id of ids) {
            assert.deepEqual(await snap(id), initial[id], `${id} 放弃后显示/值/aria-selected 必须回到基线`);
        }
        assert.deepEqual(await snap('#r'), initRadius, 'button.radius 放弃后显示/值/aria-selected 必须回到基线');

        // 2) 单项复位 button.radius -> 同步显示为「默认」且 aria-selected 同步
        await page.click('[data-theme-field-reset="button.radius"]');
        assert.deepEqual(await snap('#r'), { value: '', visible: '默认', ariaSelected: ['默认'], dirty: true, canDiscard: true });
        await page.click('[data-theme-discard]');
        assert.deepEqual(await snap('#r'), initRadius);

        // 3) 放弃后再次键盘编辑页头 -> 交互正常、无重复绑定、零写请求
        await pickNext('#tsf-headerTemplateId');
        assert.deepEqual(await snap('#tsf-headerTemplateId'), {
            value: 'h1', visible: '页头', ariaSelected: ['页头'], dirty: true, canDiscard: true,
        });
        assert.equal(posts, 0, '放弃与复位不得触发任何写请求');
    } finally {
        await browser.close();
        server.close();
    }
});

test('风格预设按路径回填，切换清理残留并保留区块，放弃还原设计和区块名称', async () => {
    const css = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/css/theme-preview.css'), 'utf8');
    const html = pageHtml()
        .replace('</head>', '<style>' + css + '</style></head>')
        .replace('{"radius":"8px"}', '{"radius":"2px"}')
        .replace('<div class="theme-preview-surface">', `
            <span data-theme-slot="headerTemplateId"></span>
            <div class="theme-preview-surface">`)
        .replace('</section>', `
            <div data-theme-widths hidden><button data-theme-width="phone">手机</button></div>
            <div data-theme-nav hidden><button data-theme-jump="button.radius">组件样式</button></div>
            </section>
            <section data-theme-presets hidden>
                <script type="application/json" id="theme-design-presets">[
                    {"key":"tech","values":{"colors.primary":"#4f46e5","colors.background":"#0f172a","button.radius":"10px","motion.transitionDuration":"240ms","typography.heading.fontFamily":"Georgia, serif"}},
                    {"key":"minimal","values":{"colors.primary":"#111827","colors.background":"#ffffff","button.radius":"6px"}}, {"key":"reset","values":{}}
                ]</script>
                <button data-theme-preset="tech"><span class="theme-preset-chips"></span>科技</button>
                <button data-theme-preset="minimal">极简</button>
                <button data-theme-preset="reset">恢复默认</button>
            </section>`)
        .replace('<div class="form-field"><label class="form-label" for="r">','<details><summary>按钮</summary><div class="form-field"><label class="form-label" for="r">')
        .replace('<div class="form-field"><label class="form-label" for="header">', `
            </details>
            <select name="motion.duration" data-theme-path="motion.transitionDuration"><option value="">默认</option></select>
            <input name="typography.heading.font" data-theme-path="typography.heading.fontFamily">
            <div class="form-field"><label class="form-label" for="header">`);
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        const errors = [];
        page.on('pageerror', error => errors.push(error.message));
        await page.setContent(html);
        const read = () => page.evaluate(() => {
            const values = new FormData(document.querySelector('#theme-settings-form'));
            return {
                primary: values.get('colors.primary'), radius: values.get('button.radius'),
                duration: values.get('motion.duration'), font: values.get('typography.heading.font'),
                header: values.get('headerTemplateId'), headerText: document.querySelector('[data-theme-slot]').textContent,
                accent: document.querySelector('[data-theme-preview-scope]').style.getPropertyValue('--tp-primary'),
                active: document.querySelector('[data-theme-preset][aria-pressed=true]')?.dataset.themePreset,
            };
        });
        const initial = await read();
        assert.equal(initial.radius, '2px', '回显已保存但下拉未列出的档位');
        await page.select('#header', 'h1');
        await page.click('[data-theme-preset=tech]');
        assert.deepEqual(await read(), {
            primary: '#4f46e5', radius: '10px', duration: '240ms', font: 'Georgia, serif',
            header: 'h1', headerText: '页头', accent: '#4f46e5', active: 'tech',
        });
        await page.click('[data-theme-preset=minimal]');
        assert.deepEqual(await read(), {
            primary: '#111827', radius: '6px', duration: '', font: '',
            header: 'h1', headerText: '页头', accent: '#111827', active: 'minimal',
        });
        await page.click('[data-theme-width=phone]');
        assert.equal(await page.$eval('[data-theme-preview-scope]', el => el.clientWidth <= 300), true);
        await page.click('[data-theme-jump]');
        assert.equal(await page.$eval('details', el => el.open && el.querySelector('summary') === document.activeElement), true);
        await page.click('[data-theme-preset=reset]');
        assert.deepEqual(await read(), {
            primary: '', radius: '', duration: '', font: '', header: 'h1', headerText: '页头', accent: '', active: 'reset',
        });
        await page.click('[data-theme-discard]');
        assert.deepEqual(await read(), initial);
        assert.deepEqual(errors, []);
    } finally {
        await browser.close();
    }
});

test('实际页面预览使用隔离框、独立请求与最新表单，失败拒绝旧结果，退出后停止请求', async () => {
    const css = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/css/theme-preview.css'), 'utf8');
    const bundle = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/admin-ui.bundle.min.js'), 'utf8');
    const colorfield = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/js/ui/colorfield.js'), 'utf8');
    const requests = [];
    let release;
    const html = pageHtml()
        .replace('</head>', '<meta name="csrf-token" content="preview-token"><style>' + css + '</style></head>')
        .replace('<input id="p"', '<input data-color-field id="p"')
        .replace('<section class="card card-body theme-preview-card" data-theme-preview-card>', `
            <style>dialog:not(:modal) { position: static; }</style>
            <dialog open class="card card-body theme-preview-card" data-theme-preview-card>
                <div data-theme-picker hidden>
                    <select data-theme-page data-theme-endpoint="/admin/themes/preview">
                        <option value="">示意</option><option value="slow">慢页</option>
                        <option value="page">商城 · 首页 · /</option><option value="retry">故障</option>
                    </select>
                </div>
                <button data-theme-real data-theme-expand hidden data-collapse="收起">放大</button>
                <button data-theme-width="phone">手机</button><button data-theme-width="auto">桌面</button>
                <div data-theme-real hidden>
                    <p data-theme-loading hidden>加载中</p>
                    <div data-theme-error hidden><button data-theme-retry>重试</button></div>
                    <div class="theme-preview-viewport" data-theme-viewport>
                        <iframe data-theme-frame sandbox="" referrerpolicy="no-referrer"></iframe>
                    </div>
                </div>`)
        .replace('</section>', () => `</dialog>
            <section data-theme-presets hidden>
                <script type="application/json" id="theme-design-presets">[{"key":"blue","values":{"colors.primary":"#2255ff"}}]</script>
                <button data-theme-preset="blue">预设</button>
            </section>
            <script>${bundle}</script><script>${colorfield}</script>
            <script>
                // 模拟无法中止的在途传输，验证请求被替代后即使返回也不更新画面。
                const originalFetch = window.fetch;
                window.fetch = (url, opts) => originalFetch(url, { ...opts, signal: undefined });
            </script>`)
        .replace('<form id="theme-settings-form" data-project-id="proj-a">', `
            <form id="theme-settings-form" data-project-id="proj-a">
                <input type="hidden" name="id" value="theme-id">
                <input type="hidden" name="csrf_token" value="original-token">`);
    const server = http.createServer((req, res) => {
        if (req.method !== 'POST') {
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            res.end(html);
            return;
        }
        const request = new Request('http://127.0.0.1' + req.url, {
            method: req.method, body: req, duplex: 'half', headers: { 'Content-Type': req.headers['content-type'] },
        });
        request.formData().then(fields => {
            const values = Object.fromEntries(fields);
            const id = values.previewPageId;
            requests.push({ url: req.url, csrf: req.headers['x-csrf-token'], ...values });
            const attempt = requests.filter(item => item.previewPageId === 'retry').length;
            const finish = () => {
                const headers = { 'Content-Type': 'text/html; charset=utf-8', 'X-Theme-Preview': '1' };
                let status = 200;
                if (id === 'retry') {
                    if (attempt === 1) delete headers['X-Theme-Preview'];
                    if (attempt === 2) headers['Content-Type'] = 'text/plain';
                    if (attempt === 3) status = 422;
                }
                res.writeHead(status, headers);
                res.end(`<!doctype html><html><body inert style="height:4000px"><header>${id}</header><main>${values['colors.primary']}</main><footer>${values.headerTemplateId}</footer></body></html>`);
            };
            if (id === 'slow') release = finish;
            else finish();
        }).catch(error => { res.destroy(error); });
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        const errors = [];
        page.on('pageerror', e => errors.push(e.message));
        await page.setViewport({ width: 1350, height: 900 });
        await page.goto(`http://127.0.0.1:${server.address().port}/`, { waitUntil: 'domcontentloaded' });
        const rendered = text => page.waitForFunction(value => {
            return document.querySelector('[data-theme-loading]').hidden &&
                document.querySelector('[data-theme-frame]').srcdoc.includes(value);
        }, { timeout: 5000 }, text);
        assert.equal(requests.length, 0);
        await page.select('[data-theme-page]', 'slow');
        await page.waitForSelector('[data-theme-loading]', { visible: true });
        for (let i = 0; i < 100 && !release; i++) await new Promise(resolve => setTimeout(resolve, 20));
        assert.ok(release);
        await page.select('[data-theme-page]', 'page');
        await rendered('<header>page</header>');
        release();
        await page.waitForNetworkIdle({ idleTime: 150 });
        const meta = await page.$eval('[data-theme-frame]', frame => ({
            sandbox: frame.getAttribute('sandbox'), referrer: frame.referrerPolicy,
            foreign: frame.contentDocument === null, width: frame.clientWidth, stale: frame.srcdoc.includes('slow'),
        }));
        assert.deepEqual(meta, { sandbox: '', referrer: 'no-referrer', foreign: true, width: 1280, stale: false });
        assert.equal(requests[1].csrf, 'preview-token');
        assert.equal(requests[1].csrf_token, 'preview-token');
        assert.equal(requests[1].id, 'theme-id');
        assert.equal(await page.$eval('[data-theme-discard]', btn => btn.disabled), true);
        await page.click('[data-theme-expand]');
        await page.waitForSelector('dialog:modal');
        await page.click('[data-theme-width=phone]');
        assert.equal(await page.$eval('[data-theme-frame]', frame => frame.clientWidth), 390);
        const inner = await (await page.$('[data-theme-frame]')).contentFrame();
        await page.evaluate(() => new Promise(requestAnimationFrame));
        await page.hover('[data-theme-frame]');
        await page.mouse.wheel({ deltaY: 430 });
        for (let i = 0; i < 50 && !await inner.evaluate(() => scrollY > 0); i++) {
            await new Promise(resolve => setTimeout(resolve, 20));
        }
        assert.ok(await inner.evaluate(() => scrollY > 0));
        await page.keyboard.press('Escape');
        assert.equal(await page.$eval('dialog', d => d.open && !d.matches(':modal')), true);
        assert.equal(requests.length, 2);
        await page.select('#header', 'h1');
        await page.click('[data-theme-preset=blue]');
        await rendered('<main>#2255ff</main>');
        assert.equal(requests.length, 3);
        assert.equal(requests[2].headerTemplateId, 'h1');
        await page.select('#header', '');
        await rendered('<footer></footer>');
        assert.equal(requests[3].headerTemplateId, '');
        await page.$eval('.wbc-native', picker => {
            picker.value = '#cc1133';
            picker.dispatchEvent(new Event('input', { bubbles: true }));
        });
        await rendered('<main>#cc1133</main>');
        await page.click('[data-theme-field-reset="colors.primary"]');
        await rendered('<main></main>');
        await page.type('#p', '#1e3456');
        await rendered('<main>#1e3456</main>');
        await page.click('[data-theme-discard]');
        await rendered('<main>#114488</main>');
        assert.equal(await page.$eval('[name=csrf_token]', input => input.value), 'original-token');
        await page.select('[data-theme-page]', 'retry');
        for (let i = 0; i < 3; i++) {
            await page.waitForSelector('[data-theme-error]', { visible: true, timeout: 5000 });
            assert.equal(await page.$eval('[data-theme-frame]', f => f.hasAttribute('srcdoc')), false);
            await page.click('[data-theme-retry]');
        }
        await rendered('<header>retry</header>');
        await page.select('[data-theme-page]', '');
        await page.click('[data-theme-preset=blue]');
        await page.waitForNetworkIdle({ idleTime: 450 });
        assert.equal(requests.length, 12);
        assert.ok(requests.every(req => req.url === '/admin/themes/preview'));
        assert.equal(await page.$eval('[data-theme-frame]', f => f.hasAttribute('srcdoc')), false);
        assert.equal(await page.$eval('[data-theme-preview-scope]', el => el.hidden), false);
        assert.deepEqual(errors, []);
    } finally {
        await browser.close();
        server.close();
    }
});
