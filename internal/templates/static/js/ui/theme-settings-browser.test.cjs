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
