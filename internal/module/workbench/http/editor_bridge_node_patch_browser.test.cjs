// 画布桥接的节点替换契约（真实 Chromium）：
//   替换前派发 wb:node-dispose、替换后派发 wb:node-ready 并重增强，
//   选中态与滚动位置保持，节点样式按 data-node-style 同步/删除。
//
// 桥接脚本运行在画布 iframe 自己的文档里，因此直接在当前页面加载它，
// 用 dispatchEvent 派发 message 事件即可（等价父窗口 postMessage 到本窗口）。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const test = require('node:test');
const {launch}=require('../fixtures/puppeteer.cjs');

const BRIDGE_JS = path.join(__dirname, '../../../templates/static/js/workbench/editor_bridge.js');
const CHROME_CSS = path.join(__dirname, '../../../../pkg/builder/editor/assets/css/canvas-chrome.css');

function bridgeSource() {
  // 词条占位符（{{Name}}）在 Go 侧被替换成译文；这里保留原样即可执行。
  return fs.readFileSync(BRIDGE_JS, 'utf8');
}
function chromeCSS() {
  return fs.readFileSync(CHROME_CSS, 'utf8');
}

const PAGE = `<!doctype html><html><head><meta charset="utf-8">
<style id="wb-live-css">.global{color:red}</style>
<style data-node-style="n1">.sky-c-n1{color:blue}</style>
<style data-node-style="stale">.sky-c-stale{color:green}</style>
</head><body style="height:4000px">
<div id="host">
  <div class="sky-c-n1" data-sky-id="n1" style="height:200px">旧内容</div>
</div>
<script>window.__ev = [];</script>
</body></html>`;

test('bridge: 替换保留选中态与滚动、派发生命周期事件、同步节点样式', async (t) => {
  const browser = await launch();
  t.after(() => browser.close());
  const server = http.createServer((req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(PAGE);
  });
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  t.after(() => new Promise((r) => server.close(r)));
  const page = await browser.newPage();
  await page.goto(`http://127.0.0.1:${server.address().port}`, { waitUntil: 'load' });
  await page.addStyleTag({ content: chromeCSS() });
  await page.addScriptTag({ content: bridgeSource() });

  const enhance = fs.readFileSync(path.join(__dirname, '../../../templates/static/js/enhance.js'), 'utf8');
  await page.addScriptTag({content: enhance + `\nrunSiteEnhancements([() => { if (document.querySelector('[data-sky-id="n1"]').textContent === "新内容") window.__ev.push("enhanced"); }]);`});
  const out = await page.evaluate(() => {
    const el = document.querySelector('[data-sky-id="n1"]');
    el.classList.add('wb-selected');
    el.addEventListener('wb:node-dispose', () => window.__ev.push('dispose'));
    document.addEventListener('wb:node-ready', () => window.__ev.push('ready'));
    window.scrollTo(0, 120);

    const send = (data) =>
      window.dispatchEvent(new MessageEvent('message', { origin: location.origin, source: window, data: {wb:'editor-bridge',v:1,token:'node-test',...data} }));

    send({type:'wb-bridge-init'});
    send({
      type: 'wb-patch',
      id: 'n1',
      html: '<div class="sky-c-n1" data-sky-id="n1" style="height:120px">新内容</div>',
      css: '.global{color:black}',
      styles: [{ id: 'n1', css: '.sky-c-n1{color:orange}' }],
      revision: 3,
    });
    const fresh = document.querySelector('[data-sky-id="n1"]');
    const afterReplace = {
      text: fresh.textContent,
      selected: fresh.classList.contains('wb-selected'),
      scrollY: window.scrollY,
      nodeStyle: document.querySelector('style[data-node-style="n1"]').textContent,
      liveCSS: document.getElementById('wb-live-css').textContent,
      staleStillThere: !!document.querySelector('style[data-node-style="stale"]'),
      events: window.__ev.slice(),
    };

    // 节点已删除：只清样式，不动 DOM。
    send({ type: 'wb-patch', id: 'n1', removed: true, styles: [{ id: 'n1', css: '.x{}' }], revision: 4 });
    return {
      ...afterReplace,
      nodeStillInDOM: !!document.querySelector('[data-sky-id="n1"]'),
      nodeStyleAfterRemove: !!document.querySelector('style[data-node-style="n1"]'),
    };
  });

  assert.equal(out.text, '新内容');
  assert.equal(out.selected, true, '选中态必须在替换后保留');
  assert.equal(out.scrollY, 120, '局部替换不能改变画布滚动位置');
  assert.deepEqual(out.events, ['dispose', 'enhanced', 'ready'], '替换前后各派发一次生命周期事件');
  assert.deepEqual(await page.evaluate(() => window.__ev), out.events, '补丁重扫不应在微任务中再次执行');
  assert.equal(out.nodeStyle, '.sky-c-n1{color:orange}');
  assert.equal(out.liveCSS, '.global{color:black}');
  assert.equal(out.staleStillThere, true, '未在 styles 清单里的节点样式不该被动');
  // removed 分支：DOM 不动，样式块清掉。
  assert.equal(out.nodeStillInDOM, true);
  assert.equal(out.nodeStyleAfterRemove, false);
});

test('bridge: 首次开启筛选、分页和指针效果分别补入公共资源，保留当前节点直到刷新', async t => {
  const browser = await launch();
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.setContent(PAGE);
  await page.addStyleTag({ content: chromeCSS() });
  await page.addScriptTag({ content: bridgeSource() });
  const result = await page.evaluate(async () => {
    const send = data => window.dispatchEvent(new MessageEvent('message', {
      origin: location.origin, source: window, data: {wb:'editor-bridge', v:1, token:'node-test', ...data},
    }));
    send({type:'wb-bridge-init'});
    const patch = {type:'wb-patch', id:'n1', css:'.new{}',
      html:'<div class="sky-c-n1"><label><span class="btn btn-secondary">筛选</span></label></div>'};
    const misses = [];
    window.addEventListener('message', e => {
      if (e.data?.type === 'wb-patch-miss') misses.push(e.data.id);
    });
    send(patch);
    const before = document.querySelector('#host').textContent.trim();
    const css = document.querySelector('#wb-live-css').textContent;
    // 同页已有按钮时，后续修改仍可只替换节点。
    document.body.insertAdjacentHTML('beforeend', '<button class="btn">搜索</button>');
    send(patch);
    const after = document.querySelector('#host').textContent.trim();
    // 已经有按钮也不能替代公共分页。单页时先显示隐藏宿主，以便筛选后扩为多页。
    const pager = { ...patch, html:'<div class="sky-c-n1">商品<nav class="pagination-pages" hidden></nav></div>' };
    send(pager);
    const beforePager = document.querySelector('#host').textContent.trim();
    document.body.insertAdjacentHTML('beforeend', '<nav class="pagination-pages" hidden></nav>');
    send(pager);
    const afterPager = document.querySelector('#host').textContent.trim();
    // 表单基础样式按整段裁剪。首次任一类要整页补齐，有一类后新增其它输入不应再重载。
    const fields = ['form-input','form-select','form-textarea','checkbox','radio','wb-stepper','wb-seg'];
    for (const cls of fields) {
      send({...patch, html:'<div class="sky-c-n1 '+cls+'">首个表单</div>'});
      assertNotReplaced();
    }
    function assertNotReplaced() {
      if (document.querySelector('#host').textContent.trim() !== afterPager) throw new Error('缺少公共样式时提前替换了节点');
    }
    document.body.insertAdjacentHTML('beforeend','<input class="form-input">');
    send({...patch, html:'<div class="sky-c-n1"><textarea class="form-textarea">说明</textarea></div>'});
    const pointer = {...patch, html:'<div class="sky-c-n1 sky-pointer sky-pointer-magnet">磁吸</div>'};
    send(pointer);
    const wave = {...patch, html:'<div class="sky-c-n1"><button data-ip-waveglass disabled>波面</button></div>'};
    send(wave);
    send({...patch, html:'<div class="sky-c-n1" data-interactivepad>普通画板</div>'});
    const afterForm = document.querySelector('#host').textContent.trim();
    // 画布已加载过脚本，即使当前没有效果节点，重新启用也只需局部替换。
    document.documentElement.dataset.skyWaveglassBound = '1';
    send(wave);
    if (document.querySelector('#host').textContent.trim() !== '波面') throw new Error('波面脚本已加载时应允许局部更新');
    document.documentElement.dataset.skyPointerBound = '1';
    send(pointer);
    await new Promise(resolve => {
      window.addEventListener('message', e => { if (e.data === 'done') resolve(); });
      window.postMessage('done', '*');
    });
    return {before, css, misses, after, beforePager, afterPager, afterForm, afterPointer:document.querySelector('#host').textContent.trim()};
  });
  assert.deepEqual(result, {before:'旧内容', css:'.global{color:red}', misses:Array(12).fill('n1'), after:'筛选', beforePager:'筛选', afterPager:'商品', afterForm:'说明', afterPointer:'磁吸'});
});

test('bridge: 动效副本覆盖已结束动画、后代、滚动与长轨道，暂停拖动不改原时钟', async t => {
  const browser = await launch();
  t.after(() => browser.close());
  const page = await browser.newPage();
  const errors = [];
  page.on('pageerror', err => errors.push(err.message));
  await page.setContent(`<!doctype html><style>
    @keyframes fade{from{opacity:0}to{opacity:1}}
    #short{animation:fade 35ms linear backwards}
    #long{animation:fade 3s .1s linear backwards}
    #view{animation:fade auto linear both;animation-timeline:view()}
    #loop{animation:fade 2s infinite}
    #hold{animation:fade 1s paused}
    @media(max-width:400px){#device{animation:fade 1s}}
  </style><div data-sky-id="n1"><button id="short">test</button>
  <section data-sky-id="n2"><div id="long">long</div><div id="view">view</div></section></div>
  <aside data-sky-id="n3"><div id="loop">loop</div><div id="hold">hold</div><div id="device">mobile</div></aside>
  <div data-sky-slot="header"><div data-sky-id="n4" style="animation:fade 1s">slot</div></div>`);
  await page.addStyleTag({content: chromeCSS()});
  await page.addScriptTag({content: bridgeSource()});
  await page.evaluate(async () => {
    window.sendBridge = data => window.dispatchEvent(new MessageEvent('message', {
      source: window, data: {wb:'editor-bridge',v:1,token:'motion-test',...data},
    }));
    sendBridge({type:'wb-bridge-init'});
    sendBridge({type:'wb-mark-selected', id:'n1'});
    window.motion = (action, scope='node', progress) => sendBridge({type:'wb-replay-anim',action,scope,progress});
    window.copies = () => document.getAnimations().filter(a => a.id === 'wb-motion-preview');
    window.targets = () => copies().map(a => a.effect.target.id).sort();
    window.originalView = document.querySelector('#view').getAnimations()[0];
    window.scriptAnimation = document.querySelector('#long').animate([{color:'red'}, {color:'blue'}], 30000);
    document.querySelector('#short').onclick = () => window.clicked = true;
    await Promise.all(document.querySelector('#short').getAnimations().map(a => a.finished));
  });
  assert.equal(await page.evaluate(() => document.querySelector('#short').getAnimations().length), 0);
  assert.deepEqual(await page.evaluate(() => {
    motion('play');
    window.captured = copies();
    return targets();
  }), ['long','short','view']);
  await page.waitForFunction(() => copies().some(a => a.currentTime > 30));
  await page.evaluate(() => motion('pause'));
  await page.waitForFunction(() => copies().every(a => a.playState === 'paused' && !a.pending));
  await page.click('#short');
  assert.deepEqual(await page.evaluate(() => {
    motion('seek','node',.5);
    return [window.clicked, Math.round(Number(getComputedStyle(document.querySelector('#long')).opacity) * 3000),
      captured.map(a => a.currentTime), scriptAnimation.playState, originalView.timeline.constructor.name];
  }), [true, 1450, [1550,1550,1550], 'running', 'ViewTimeline']);
  await page.evaluate(() => motion('resume'));
  await page.waitForFunction(() => copies().some(a => a.currentTime > 2450));
  await page.waitForFunction(() => copies().length === 0, {timeout:5000});
  assert.deepEqual(await page.evaluate(() => {
    motion('seek','page',.2);
    return targets();
  }), ['long','loop','view']);
  await page.setViewport({width:375,height:600});
  await page.waitForFunction(() => copies().length === 0);
  assert.deepEqual(await page.evaluate(() => {
    motion('play','page');
    return targets();
  }), ['device','long','loop','short','view']);
  assert.deepEqual(await page.evaluate(() => {
    motion('reset');
    return [copies().length, document.querySelectorAll('.wb-anim-replay').length,
      document.querySelector('#view').getAnimations()[0] === originalView, scriptAnimation.playState];
  }), [0,0,true,'running']);
  await page.evaluate(() => motion('play'));
  await page.emulateMediaFeatures([{name:'prefers-reduced-motion',value:'reduce'}]);
  await page.waitForFunction(() => copies().length === 0);
  assert.deepEqual(await page.evaluate(() => {motion('seek','page',.25); return targets();}), []);
  await page.emulateMediaFeatures([{name:'prefers-reduced-motion',value:'no-preference'}]);
  assert.deepEqual(await page.evaluate(() => {
    motion('seek','node',.2);
    const count = copies().length;
    sendBridge({type:'wb-mark-selected',id:'n3'});
    const afterChange = copies().length;
    motion('play');
    sendBridge({type:'wb-editor-state',selectedId:'n3',nodes:[],preview:true});
    motion('play');
    return [count, afterChange, copies().length];
  }), [2,0,0]);
  assert.deepEqual(errors, []);
});

test('bridge: 沙箱内播放控制与检查器卸载恢复', async t => {
  const browser = await launch();
  t.after(() => browser.close());
  const page = await browser.newPage();
  page.setDefaultTimeout(4000);
  const errors = [];
  page.on('pageerror', err => errors.push(err.message));
  await page.setRequestInterception(true);
  page.on('request', req => {
    const route = new URL(req.url()).pathname;
    if (route === '/') return req.respond({contentType:'text/html',body:
      '<!doctype html><main></main><iframe id="wb-canvas" sandbox="allow-scripts" src="/canvas"></iframe>'});
    if (route === '/canvas') return req.respond({contentType:'text/html',body:`
      <!doctype html><style>@keyframes fade{from{opacity:0}to{opacity:1}}div{animation:fade 8s linear both}</style>
      <div data-sky-id="a">A</div><div data-sky-id="b">B</div><script src="/bridge.js"></script>`});
    if (route === '/bridge.js') return req.respond({contentType:'application/javascript',body:bridgeSource()});
    if (!/^\/editor\/[\w/-]+\.js$/.test(route)) return req.abort();
    const file = path.join(__dirname, '../../../../pkg/builder/editor/assets/js', route);
    return req.respond({contentType:'application/javascript',body:fs.readFileSync(file)});
  });
  await page.goto('http://editor.test/');
  const frame = page.frames().find(f => f.url().endsWith('/canvas'));
  await page.evaluate(async () => {
    const bridge = await import('/editor/bridge-channel.js');
    const {motionPlayer} = await import('/editor/methods/controls/motion-player.js');
    bridge.installBridgeChannel();
    bridge.onCanvasMessage(msg => {
      if (msg.type !== 'wb-bridge-ready') return;
      bridge.postToCanvas('wb-mark-selected',{id:'a'});
      motionPlayer({panel:document.querySelector('main')});
    });
    bridge.sendBridgeInit();
  });
  const play = '.wb-play-motion';
  const pause = '[data-action=pause]:enabled';
  const resume = '[data-action=resume]:enabled';
  await page.waitForSelector(play);
  await page.click(play);
  await page.waitForSelector(pause);
  await page.click(pause);
  await page.waitForSelector(resume);
  const count = () => document.getAnimations().filter(a => a.id === 'wb-motion-preview').length;
  assert.equal(await frame.evaluate(count),1);
  await page.select('main select','page');
  await page.click(play);
  await page.waitForSelector(pause);
  assert.equal(await frame.evaluate(count),2);
  await page.click('main input[type=range]');
  await page.waitForSelector(resume);
  const opacity = await frame.evaluate(() => Number(getComputedStyle(document.querySelector('[data-sky-id=b]')).opacity));
  assert.ok(opacity > .45 && opacity < .55, '拖动到中间应同步第二个节点');
  await page.click(resume);
  await page.waitForSelector(pause);
  await page.click('main button:last-child');
  await frame.waitForFunction(() => !document.getAnimations().some(a => a.id === 'wb-motion-preview'));
  await page.click('main input[type=range]');
  await page.waitForSelector(resume);
  await page.evaluate(() => document.querySelector('main').replaceChildren());
  await frame.waitForFunction(() => !document.getAnimations().some(a => a.id === 'wb-motion-preview'));
  assert.deepEqual(errors, []);
});

test('bridge: 检查器选中导航子树时仅展开对应路径，退出编辑恢复原来的开关', async t => {
  const browser = await launch();
  t.after(() => browser.close());
  const page = await browser.newPage();
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.setViewport({width:390, height:800});
  await page.setContent(`<!doctype html><style>
    .sky-nav-toggle:not(:checked) ~ .sky-nav-list,.sky-nav-panel {display:none}
    .sky-nav-panel {position:absolute;width:340px;left:90px;top:20px}
    .sky-nav-panel-toggle:checked ~ .sky-nav-panel {display:block}
  </style><nav data-nav-inline class="sky-nav sky-c-navigation">
    <input type="checkbox" id="drawer" class="sky-nav-toggle"><label for="drawer" class="sky-nav-burger">打开</label>
    <ul class="sky-nav-list">
      <li><input type="checkbox" id="sub" class="sky-nav-sub-toggle"></li>
      <li data-panel-key="one"><input type="checkbox" id="panel" class="sky-nav-panel-toggle" checked>
        <div class="sky-nav-panel"><div data-sky-id="first">第一项</div></div>
      </li>
      <li data-panel-key="two"><div class="sky-nav-panel">
        <nav data-nav-inline><ul class="sky-nav-list">
          <li data-panel-key="one"><div class="sky-nav-panel">
            <div class="sky-c-deep" data-sky-id="deep">内嵌</div>
          </div></li>
        </ul></nav>
      </div></li>
    </ul>
  </nav><div id="outside" class="sky-c-outside">其它</div><dialog id="sky-bs-1"><button id="inner-btn" type="button">内部按钮</button></dialog><button id="focus-btn" type="button">可聚焦按钮</button>`);
  await page.addStyleTag({content:chromeCSS()});
  await page.addScriptTag({content:bridgeSource()});
  const owners = await page.$$eval('nav > input, nav li > input, #outside, #sky-bs-1, #inner-btn, #focus-btn', els =>
    els.map(el => [el.id, el.getAttribute('data-sky-id'), el.closest('[data-sky-id]')?.dataset.skyId || null, el.draggable]));
  assert.deepEqual(owners, [
    ['drawer',null,'navigation',false], ['sub',null,'navigation',false], ['panel',null,'navigation',false],
    ['outside','outside','outside',true],
    ['sky-bs-1',null,null,false],
    ['inner-btn',null,null,false],
    ['focus-btn',null,null,false],
  ]);
  const focusCleared = await page.evaluate(() => {
    const btn = document.getElementById('focus-btn');
    const outside = document.getElementById('outside');
    btn.focus();
    const hadFocus = document.activeElement === btn;
    outside.dispatchEvent(new MouseEvent('click', {bubbles:true, cancelable:true}));
    return {hadFocus, blurred: document.activeElement !== btn};
  });
  assert.deepEqual(focusCleared, {hadFocus:true, blurred:true});
  const result = await page.evaluate(() => {
    const send = data => window.dispatchEvent(new MessageEvent('message', {
      source:window, data:{wb:'editor-bridge',v:1,token:'nav-test',...data},
    }));
    const drawer = document.querySelector('.sky-nav-toggle');
    const selected = document.querySelector('[data-sky-id="deep"]');
    const visible = el => !!el.getClientRects().length;
    send({type:'wb-bridge-init'});
    send({type:'wb-mark-selected',id:'deep'});
    const box = selected.getBoundingClientRect();
    const hiddenSibling = !visible(document.querySelector('[data-sky-id="first"]'));
    const open = drawer.checked && visible(selected) && box.left >= 0 && box.right <= innerWidth;
    send({type:'wb-mark-selected',id:'outside'});
    const closed = !drawer.checked && !document.querySelector('[data-wb-edit-panel]');
    drawer.checked = true;
    send({type:'wb-editor-state',selectedId:'deep',nodes:[],preview:false});
    const restored = visible(selected);
    send({type:'wb-editor-state',selectedId:'deep',nodes:[],preview:true});
    const manual = drawer.checked && visible(document.querySelector('[data-sky-id="first"]')) && !visible(selected);
    return {open,hiddenSibling,closed,restored,manual};
  });
  assert.deepEqual(result,{open:true,hiddenSibling:true,closed:true,restored:true,manual:true});
  assert.deepEqual(errors,[]);
});

test('bridge: 辅助层隔离，点击内部元素不留焦点，沉浸预览保留键盘轮廓', async t => {
  const browser = await launch();
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.setContent(`<!doctype html><style>
    body { font-size: 40px; text-transform: uppercase }
    button { min-width: 320px; box-shadow: 0 0 6px red }
    button:focus-visible { outline: 3px solid blue }
    article:has(:focus-visible) { outline: 1px solid orange }
    button:is(:hover,:focus-visible) { background: yellow }
  </style><article class="sky-c-card"><button class="sky-c-action"><span id="inside">操作</span></button></article>
  <h2 class="sky-c-title">标题</h2><div class="sky-c-blank" style="height:80px"></div>`);
  await page.addStyleTag({content:chromeCSS()});
  await page.addScriptTag({content:bridgeSource()});
  const root = '[data-wb-chrome-root]';
  assert.equal(await page.$$eval(root, els => els.length), 1);
  for (const name of ['wb-bridge-insert','wb-drop-indicator','wb-slot-bar']) {
    assert.ok(await page.$(root + ' > .' + name));
  }
  assert.deepEqual(await page.$eval(root + ' .wb-bridge-insert', el => {
    const css = getComputedStyle(el);
    return [css.fontSize, css.textTransform, css.minWidth];
  }), ['12px','none','0px']);
  const base = await page.$eval('.sky-c-action', el => getComputedStyle(el).backgroundColor);
  await page.hover('#inside');
  assert.equal(await page.$('#inside:is([data-sky-id],.wb-hover)'),null);
  await page.click('#inside');
  await page.click('h2');
  await page.click('.sky-c-blank');
  assert.deepEqual(await page.$eval('.sky-c-action', el => [
    document.activeElement === el, getComputedStyle(el).outlineStyle,
    getComputedStyle(el.parentElement).outlineStyle, getComputedStyle(el).backgroundColor
  ]), [false,'none','none',base]);
  await page.evaluate(() => {
    const send = data => window.dispatchEvent(new MessageEvent('message', {
      source:window, data:{wb:'editor-bridge',v:1,token:'chrome-test',...data},
    }));
    send({type:'wb-bridge-init'});
    send({type:'wb-tool-palette',ink:'#222',surface:'#fff',muted:'#777',divider:'#ddd',
      hover:'#eee',action:'#123456',contrast:'#fff',line:'#333',guide:'#444'});
    send({type:'wb-editor-state',preview:true,nodes:[]});
    document.body.tabIndex = -1;
    document.body.focus();
  });
  assert.equal(await page.$eval(root, el => getComputedStyle(el).display),'none');
  assert.equal(await page.$eval(root + ' .wb-bridge-insert', el => getComputedStyle(el).backgroundColor),'rgb(18, 52, 86)');
  assert.equal(await page.$eval('.sky-c-action', el => getComputedStyle(el).getPropertyValue('--wb-action')),'');
  await page.keyboard.press('Tab');
  assert.equal(await page.$eval('.sky-c-action', el => el.matches(':focus-visible') && getComputedStyle(el).outlineStyle),'solid');
});
