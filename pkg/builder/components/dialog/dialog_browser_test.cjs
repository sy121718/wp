// 对话框的真实浏览器闭环：原生 <dialog> + showModal() 的打开/关闭路径。
//
// 静态断言只能证明模板里有 <dialog>，证明不了「点得开、也关得上」——
// 打开入口分散在三处（组件自带按钮、页面 [data-modal-open]、自动触发），
// 关闭也有三处（关闭按钮、Esc、点遮罩），任何一处接错都只有真实浏览器能发现。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const base = fs.readFileSync(path.join(__dirname, '../../../../internal/templates/static/js/enhance.js'), 'utf8');
const asset = base + '\n;\n' + fs.readFileSync(path.join(__dirname, 'assets/enhance.js'), 'utf8');

const HTML = `<!doctype html><meta charset="utf-8">
<div class="sky-dlg-wrap">
  <button type="button" class="sky-dlg-trigger" data-dialog-open="#sky-dlg-n1">打开</button>
  <dialog class="sky-dlg" data-dialog id="sky-dlg-n1" data-modal-id="promo">
    <div class="sky-dlg-panel" role="dialog" aria-label="提示">
      <h3 class="sky-dlg-title">提示</h3>
      <p class="sky-dlg-content">正文</p>
      <button type="button" class="sky-dlg-close" data-dialog-close>关闭</button>
    </div>
  </dialog>
  <dialog class="sky-dlg" data-dialog id="promo" data-modal-id="promo2"><div class="sky-dlg-panel"></div></dialog>
  <button type="button" id="outside" data-modal-open="promo2">页面按钮</button>
  <dialog data-dialog id="auto" data-dialog-autoshow="1"><div class="sky-dlg-panel"></div></dialog>
</div>`;

test('dialog opens and closes through every declared entry', async (t) => {
  const browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.setContent(HTML + '<script>' + asset + '<\/script>');
  await page.evaluate(() => window.initDialogs());

  // 自动触发：visible=true 的弹窗必须以模态（:modal）打开，不是只设 open 属性。
  const auto = await page.evaluate(() => {
    const el = document.getElementById('auto');
    return { open: el.open, modal: el.matches(':modal') };
  });
  assert.deepEqual(auto, { open: true, modal: true }, '自动打开应走 showModal');
  await page.evaluate(() => document.getElementById('auto').close());

  // 组件自带按钮。
  await page.click('.sky-dlg-trigger');
  assert.equal(await page.evaluate(() => document.getElementById('sky-dlg-n1').open), true);
  assert.equal(await page.evaluate(() => document.getElementById('sky-dlg-n1').matches(':modal')), true);

  // 关闭按钮。
  await page.click('[data-dialog-close]');
  assert.equal(await page.evaluate(() => document.getElementById('sky-dlg-n1').open), false);

  // 页面按钮：按 data-modal-id 找到弹窗（外部按钮写的是弹窗 ID，不一定等于元素 id）。
  await page.click('#outside');
  assert.equal(await page.evaluate(() => document.getElementById('promo').open), true);

  // Esc：原生 cancel 关闭，并把焦点交回触发按钮。
  await page.keyboard.press('Escape');
  await new Promise((r) => setTimeout(r, 60));
  assert.equal(await page.evaluate(() => document.getElementById('promo').open), false);

  await page.click('.sky-dlg-trigger');
  await page.keyboard.press('Escape');
  await new Promise((r) => setTimeout(r, 60));
  assert.equal(await page.evaluate(() => document.getElementById('sky-dlg-n1').open), false);
  assert.equal(
    await page.evaluate(() => document.activeElement && document.activeElement.className),
    'sky-dlg-trigger',
    'Esc 关闭后焦点应回到触发按钮',
  );

  // 点遮罩区（dialog 自身 padding 外）关闭。
  await page.click('.sky-dlg-trigger');
  const corner = await page.evaluate(() => {
    const r = document.getElementById('sky-dlg-n1').getBoundingClientRect();
    return { x: r.x + 2, y: r.y + 2 };
  });
  await page.mouse.click(corner.x, corner.y);
  assert.equal(await page.evaluate(() => document.getElementById('sky-dlg-n1').open), false);
});

test('compiled 900px dialog fits mobile, tablet and desktop with native closing', async (t) => {
  const css = process.env.GOWP_DIALOG_WIDTH_CSS;
  assert.ok(css && css.includes('min(100%, 900px)'), '必须使用Go真实编译的响应式CSS');
  const browser = await puppeteer.launch({executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true,args:['--no-sandbox']});
  t.after(()=>browser.close());
  for (const width of [390,768,1440]) {
    const page = await browser.newPage();
    await page.setViewport({width,height:950});
    await page.setContent('<!doctype html><meta charset="utf-8"><style>body{margin:0}'+css+'</style><div class="sky-c-width-probe"><button id="open" data-dialog-open="#wide">打开</button><dialog class="sky-dlg" id="wide" data-dialog><div class="sky-dlg-panel"><button data-dialog-close>关闭</button><p>实际宽度检查</p></div></dialog></div><script>'+asset+'<\/script>');
    await page.evaluate(()=>window.initDialogs());
    await page.click('#open');
    await page.waitForFunction(()=>document.getElementById('wide').matches(':modal')&&Number(getComputedStyle(document.getElementById('wide')).opacity)===1);
    const fact=await page.evaluate(()=>{const r=document.getElementById('wide').getBoundingClientRect();return {x:r.x,right:r.right,width:r.width,documentWidth:document.documentElement.scrollWidth}});
    assert.ok(fact.x>=15&&fact.right<=width-15,JSON.stringify({width,...fact}));
    assert.ok(fact.documentWidth<=width,JSON.stringify(fact));
    assert.equal(Math.round(fact.width),Math.min(900,width-32));
    await page.click('[data-dialog-close]');
    await page.waitForFunction(()=>!document.getElementById('wide').open);
    assert.equal(await page.evaluate(()=>document.activeElement.id),'open');
    await page.close();
  }
});

test('自动弹窗避让隐藏断点和正在浏览的菜单，只有实际打开才计频', async t => {
  const browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox','--disable-gpu'],
  });
  t.after(()=>browser.close());
  const page = await browser.newPage();
  page.setDefaultTimeout(4000);
  // 合成同源页面，使用真实 localStorage。所有资源都在内存中，禁止外部请求。
  await page.setRequestInterception(true);
  page.on('request', req => req.respond({status:200,contentType:'text/html',body:'<!doctype html>'}));
  await page.goto('http://dialog.example.test/');
  const promo = id => `<dialog id="${id}" data-dialog data-popup-trigger="delay" data-popup-freq="once" data-popup-key="${id}">优惠<button data-dialog-close>关闭</button></dialog>`;
  const content = `<style>@media(max-width:767px){.desktop{display:none}}.sky-nav-toggle:not(:checked)~.sky-nav-list{display:none}</style>
    <button data-dialog-open="#promo" id="manual">手动入口</button>
    <nav class="sky-nav"><input type="checkbox" class="sky-nav-toggle" checked>
    <div class="sky-nav-list"><button class="sky-nav-item">浏览分类</button></div></nav>
    <div class="desktop"><section>${promo('promo')}${promo('second')}</section></div>`;
  const state = () => page.evaluate(()=>({
    opened:document.querySelector(':modal')?.id || '',
    waiting:document.querySelectorAll('[data-popup-waiting]').length,
    marked:localStorage.getItem('sky_popup_promo')
  }));
  const load = async () => {
    await page.setContent('<!doctype html>'+content+'<script>'+asset+'<\/script>');
    await page.evaluate(()=>{window.initDialogs();window.initDialogs()});
    await page.evaluate(()=>new Promise(ok=>setTimeout(ok,10)));
  };
  await page.setViewport({width:390,height:890});
  await load();
  assert.deepEqual(await state(),{opened:'',waiting:0,marked:null});
  await page.click('#manual');
  assert.deepEqual(await state(),{opened:'',waiting:0,marked:null},'手动入口也不能让隐藏模态锁死页面');
  await page.click('.sky-nav-toggle');
  assert.equal(await page.$eval('.sky-nav-toggle',e=>e.checked),false);
  await page.setViewport({width:1440,height:920});
  await load();
  assert.deepEqual(await state(),{opened:'',waiting:1,marked:null},'连续挂载、多个弹窗同时等候只留一个入口');
  await page.click('.sky-nav-toggle');
  await page.waitForFunction(()=>document.getElementById('promo').matches(':modal'));
  assert.deepEqual(await state(),{opened:'promo',waiting:0,marked:'1'});
  await page.setViewport({width:390,height:890});
  await page.waitForFunction(()=>!document.querySelector(':modal'));
  await page.click('.sky-nav-toggle');
  assert.equal(await page.$eval('.sky-nav-toggle',e=>e.checked),true,'切回手机后菜单不被透明遮罩拦截');
  assert.deepEqual(await state(),{opened:'',waiting:0,marked:'1'});
});
