const test = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');

const chromePath = process.env.GOWP_CHROME || '/usr/bin/google-chrome';
const puppeteerModule = process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core';
const puppeteer = require(puppeteerModule);

const repoRoot = path.resolve(__dirname, '../../../../../..');
const bundleJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/admin-ui.bundle.min.js'), 'utf8');
const uiCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/ui.min.css'), 'utf8');
const themeCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/theme.min.css'), 'utf8');

function pageHtml() {
    return `<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}\n${uiCss}</style></head>
<body style="margin:0;padding:12px;">
<div id="bar" class="page-actions wb-pbar" data-wb-priority-bar style="width:100%;">
  <button type="button" class="btn btn-sm btn-primary" data-priority="1" id="act-save" data-shortcut="ctrl+s">保存商品</button>
  <button type="button" class="btn btn-sm" data-priority="2" id="act-detail">查看详情</button>
  <button type="button" class="btn btn-sm is-active" aria-pressed="true" data-priority="3" id="act-seo">SEO 评分</button>
  <button type="button" class="btn btn-sm" data-priority="4" id="act-disabled" disabled>已禁用项</button>
  <button type="button" class="btn btn-sm" data-priority="5" id="act-history">发布记录历史很长按钮</button>
  <div class="wb-pbar-more-wrap">
    <button type="button" class="btn btn-sm btn-ghost wb-pbar-more" data-priority-more aria-haspopup="menu" aria-expanded="false" hidden>更多 ▾</button>
    <div class="wb-pbar-menu" data-priority-menu hidden></div>
  </div>
  <button type="button" class="btn btn-sm btn-ghost" data-wb-cmd-trigger data-wb-cmd-scope="#bar" aria-label="快捷命令">命令 <kbd class="wb-pbar-kbd">Ctrl+K</kbd></button>
</div>
<script>${bundleJs}</script>
<script>
  window.__hits = [];
  for (const id of ['act-save', 'act-detail', 'act-seo', 'act-disabled', 'act-history']) {
    document.getElementById(id).addEventListener('click', () => window.__hits.push(id));
  }
</script>
</body></html>`;
}

test('Group D: 溢出工具栏窄屏收敛/激活点/键盘/禁项跳过与可搜索命令入口', async () => {
    const server = http.createServer((req, res) => {
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(pageHtml());
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const url = `http://127.0.0.1:${server.address().port}/`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 1280, height: 720 });
        await page.goto(url, { waitUntil: 'domcontentloaded' });

        // 1. 宽屏：不显示更多按钮。
        assert.equal(await page.evaluate(() => document.querySelector('[data-priority-more]').hidden), true);

        // 2. 窄屏（320px）：低优先级项折叠进更多菜单，激活点透传，主操作可见。
        await page.setViewport({ width: 320, height: 720 });
        await page.waitForFunction(() => !document.querySelector('[data-priority-more]').hidden);
        const narrowState = await page.evaluate(() => ({
            saveHidden: document.getElementById('act-save').hidden,
            historyHidden: document.getElementById('act-history').hidden,
            hasActive: document.querySelector('[data-priority-more]').getAttribute('data-has-active'),
            disabledInMenu: Array.from(document.querySelectorAll('[data-priority-menu] [role="menuitem"]')).find(b => b.textContent.includes('已禁用项'))?.disabled,
        }));
        assert.equal(narrowState.saveHidden, false, '高优先级主操作必须保留可见');
        assert.equal(narrowState.historyHidden, true, '低优先级操作应收进更多菜单');
        assert.equal(narrowState.hasActive, '1', '溢出菜单含激活项时更多按钮应标激活点');
        assert.equal(narrowState.disabledInMenu, true, '禁用项代理按钮必须保持禁用');

        // 3. 键盘展开更多菜单、方向键跳过禁用项、Escape 恢复焦点。
        await (await page.$('[data-priority-more]')).focus();
        await page.keyboard.press('Enter');
        const focusedFirst = await page.evaluate(() => document.activeElement?.textContent || '');
        assert.ok(focusedFirst.length > 0 && !focusedFirst.includes('已禁用项'), '初始焦点不得落在禁用项');
        await page.keyboard.press('Escape');
        assert.equal(await page.evaluate(() => document.activeElement?.hasAttribute('data-priority-more')), true, 'Esc 应恢复焦点到更多按钮');

        // 4. 点击更多菜单里的发布记录触发原按钮一次。
        await page.click('[data-priority-more]');
        await page.evaluate(() => {
            Array.from(document.querySelectorAll('[data-priority-menu] [role="menuitem"]')).find(b => b.textContent.includes('发布记录')).click();
        });
        assert.deepEqual(await page.evaluate(() => window.__hits), ['act-history']);

        // 5. 命令入口（Ctrl+K）：IME 保护、跳过禁用项、快捷键提示、不劫持 Ctrl+F。
        await page.setViewport({ width: 1280, height: 720 });
        await page.keyboard.down('Control');
        await page.keyboard.press('KeyK');
        await page.keyboard.up('Control');
        await page.waitForFunction(() => !document.querySelector('[data-wb-cmd-dialog]').hidden);

        const cmdCheck = await page.evaluate(() => {
            const s = document.querySelector('.wb-cmd-search');
            s.dispatchEvent(new Event('compositionstart'));
            s.value = '保存';
            s.dispatchEvent(new Event('input', { bubbles: true }));
            const duringHidden = document.querySelectorAll('.wb-cmd-item[hidden]').length;
            s.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', isComposing: true, bubbles: true }));
            s.dispatchEvent(new Event('compositionend'));
            const shown = Array.from(document.querySelectorAll('.wb-cmd-item:not([hidden])')).map(el => el.textContent.trim());
            const disBtn = Array.from(document.querySelectorAll('.wb-cmd-item')).find(el => el.textContent.includes('已禁用项'));
            return { duringHidden, shown, disabledKept: disBtn?.disabled };
        });
        assert.equal(cmdCheck.duringHidden, 0, '命令面板组合输入期间不得提前筛选');
        assert.equal(cmdCheck.shown.length, 1);
        assert.ok(cmdCheck.shown[0].includes('保存商品') && cmdCheck.shown[0].includes('ctrl+s'));
        assert.equal(cmdCheck.disabledKept, true);

        await page.keyboard.press('Enter');
        assert.deepEqual(await page.evaluate(() => window.__hits), ['act-history', 'act-save'], '命令应仅执行一次');

        // 确认 Ctrl+F 不被拦截。
        const ctrlFDefaultPrevented = await page.evaluate(() => {
            const ev = new KeyboardEvent('keydown', { key: 'f', ctrlKey: true, cancelable: true, bubbles: true });
            document.dispatchEvent(ev);
            return ev.defaultPrevented;
        });
        assert.equal(ctrlFDefaultPrevented, false, '不得劫持浏览器 Ctrl+F');
    } finally {
        await browser.close();
        server.close();
    }
});
