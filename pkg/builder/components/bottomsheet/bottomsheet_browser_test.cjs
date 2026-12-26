// 底部弹出的真实浏览器闭环：原生 <dialog> 以模态打开、贴底呈现、可三种方式关闭。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const base = fs.readFileSync(path.join(__dirname, '../../../../internal/templates/static/js/enhance.js'), 'utf8');
const asset = base + '\n;\n' + fs.readFileSync(path.join(__dirname, 'assets/enhance.js'), 'utf8');

// 定位声明在这里内联一份：组件 CSS 是带变量的模板，测试里拿不到编译后的实例。
// 「CSS 里确实写了贴底定位」由 bottomsheet_test.go 的静态断言守，两边一起才完整。
const HTML = `<!doctype html><meta charset="utf-8">
<style>
  dialog.sky-bs { box-sizing: border-box; width: min(100%, 560px); max-width: 100vw;
    max-height: 85vh; margin: auto auto 0; padding: 0; border: 0; background: transparent; }
</style>
<div class="sky-bs-wrap" style="height:1200px">
  <button type="button" class="sky-bs-trigger" data-sheet-open="#sky-bs-n1">打开</button>
  <dialog class="sky-bs" data-bottom-sheet id="sky-bs-n1" data-modal-id="filters">
    <div class="sky-bs-sheet" role="dialog" aria-label="筛选">
      <h3 class="sky-bs-title">筛选</h3>
      <p class="sky-bs-content">选择条件</p>
      <button type="button" class="sky-bs-close" data-sheet-close>关闭</button>
    </div>
  </dialog>
  <dialog class="sky-bs" data-bottom-sheet id="filters" data-modal-id="promoSheet"><div class="sky-bs-sheet"></div></dialog>
  <button type="button" id="outside" data-modal-open="promoSheet">页面按钮</button>
</div>`;

test('bottom sheet opens modally from both entry points and closes all three ways', async (t) => {
  const browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.setContent(HTML + '<script>' + asset + '<\/script>');
  await page.evaluate(() => window.initBottomSheets());

  await page.click('.sky-bs-trigger');
  const opened = await page.evaluate(() => {
    const el = document.getElementById('sky-bs-n1');
    const rect = el.getBoundingClientRect();
    return { open: el.open, modal: el.matches(':modal'), bottomGap: Math.round(window.innerHeight - rect.bottom) };
  });
  assert.equal(opened.open, true);
  assert.equal(opened.modal, true, '底部弹出必须以模态打开');
  assert.ok(opened.bottomGap <= 1, `面板应贴底，实际离底 ${opened.bottomGap}px`);

  await page.click('[data-sheet-close]');
  assert.equal(await page.evaluate(() => document.getElementById('sky-bs-n1').open), false);

  await page.click('#outside');
  assert.equal(await page.evaluate(() => document.getElementById('filters').open), true);

  await page.keyboard.press('Escape');
  await new Promise((r) => setTimeout(r, 60));
  assert.equal(await page.evaluate(() => document.getElementById('filters').open), false);

  await page.click('.sky-bs-trigger');
  const corner = await page.evaluate(() => {
    const r = document.getElementById('sky-bs-n1').getBoundingClientRect();
    return { x: r.x + 2, y: r.y + 2 };
  });
  await page.mouse.click(corner.x, corner.y);
  assert.equal(await page.evaluate(() => document.getElementById('sky-bs-n1').open), false);
});
