const assert = require('node:assert/strict');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
const root = '.sky-c-nav';
const first = root + ' > .sky-nav-list > [data-panel-key="catalog"]';
const second = root + ' > .sky-nav-list > [data-panel-key="about"]';
const nested = '.sky-c-inside2 > .sky-nav-list > [data-panel-key="catalog"]';
const panel = item => item + ' > .sky-nav-panel';
const control = item => item + ' > .sky-nav-panel-chevron';
const link = item => item + ' > a';
const errors = [];

async function check(browser, mobile, js) {
  const page = await browser.newPage();
  page.setDefaultTimeout(3000);
  page.on('pageerror', error => errors.push(error.message));
  await page.setViewport({width:mobile ? 390 : 1440, height:900, isMobile:mobile, hasTouch:mobile});
  await page.setJavaScriptEnabled(js);
  await page.goto(process.argv[2]);
  const visible = selector => page.$eval(selector, el => !!el.getClientRects().length);
  const focused = selector => page.$eval(selector, el => el === document.activeElement);
  const box = selector => page.$eval(selector, el => {
    const r = el.getBoundingClientRect();
    return [r.left, r.right, r.width, getComputedStyle(el).position];
  });
  if(js) await page.waitForFunction(()=>document.documentElement.dataset.skyNavBound === '1');
  assert.equal(await visible(panel(first)), false);
  if(mobile) {
    // 真实 WHB 可在同一窄列紧跟透明间隔。整块 44px 点击区域都必须属于开关。
    await page.$eval(root,nav=>{
      const col = document.createElement('div');
      col.style.cssText='display:flex;width:44px';
      nav.before(col);
      nav.style.width='auto';
      const space = document.createElement('div');
      space.style.cssText='width:60px;height:44px';
      col.append(nav,space);
    });
    assert.equal(await page.$eval(root+' > .sky-nav-burger',label=>{
      const r=label.getBoundingClientRect();
      return label.contains(document.elementFromPoint(r.right-2,r.top+r.height/2));
    }),true,'右半侧没有被同列间隔拦截');
    await page.tap(root + ' > .sky-nav-burger');
    assert.equal(await visible(link(first)),true,'抽屉显示菜单项');
    await page.tap(control(first));
    assert.equal(await visible(panel(first)),true,'触摸展开面板');
    assert.equal(await visible(link(nested)),true,'内层不折叠导航独立可见');
    const dimensions = await box(panel(first));
    assert.equal(dimensions[3],'static');
    assert.ok(dimensions[2] > 100 && dimensions[2] <= 390,JSON.stringify(dimensions));
    const sub = '.sky-c-inside2 .sky-nav-sub';
    const subControl = '.sky-c-inside2 .sky-nav-sub-chevron';
    assert.equal(await visible(subControl),true,'外层折叠菜单不隐藏内层独立二级开关');
    assert.equal(await visible(sub),false);
    await page.tap(subControl);
    assert.equal(await visible(sub),true);
    assert.ok(await page.$eval(sub,e=>e.getBoundingClientRect().bottom<=e.parentElement.nextElementSibling.getBoundingClientRect().top+1),'竖排二级展开不盖住相邻分类');
    await page.tap(subControl);
    assert.equal(await visible(sub),false);
    await page.addStyleTag({content:'.sky-c-inside2{min-height:1350px}'});
    assert.equal(await page.$eval(control(first),e=>e.getBoundingClientRect().top>=0),true,'过长内容从顶部开始滚动，禁止主菜单沿用右对齐导致入口位于负坐标');
    assert.equal(await page.$eval(root+' > .sky-nav-list',e=>e.scrollHeight>e.clientHeight),true);
    await page.tap(control(nested));
    assert.equal(await visible(panel(nested)),true,'二次触摸打开嵌套面板');
    if(js) {
      await page.focus(link(nested));
      await page.keyboard.press('Escape');
      assert.equal(await visible(panel(nested)),false,'第一次只关闭最内面板');
      assert.equal(await visible(panel(first)),true);
      assert.equal(await focused(link(nested)),true);
      await page.keyboard.press('Escape');
      assert.equal(await visible(panel(first)),false,'第二次关闭外面板');
      assert.equal(await focused(link(first)),true);
      await page.keyboard.press('Escape');
      assert.equal(await visible(link(first)),false,'第三次关闭抽屉');
      assert.equal(await focused(root + ' > .sky-nav-toggle'),true);
    } else {
      await page.tap(control(first));
      assert.equal(await visible(panel(first)),false);
    }
  } else {
    await page.hover(link(first));
    assert.equal(await visible(panel(first)),true);
    assert.equal(await visible(panel(second)),false);
    assert.equal(await visible(panel(nested)),false,'父元素悬浮不展开内部面板');
    const dimensions = await box(panel(first));
    assert.equal(dimensions[2],640);
    if(js) assert.ok(dimensions[0]>=0 && dimensions[1]<=1440,JSON.stringify(dimensions));
    await page.mouse.move(20,800);
    await page.focus(link(first));
    assert.equal(await visible(panel(first)),true);
    await page.keyboard.press('Tab');
    await page.keyboard.press('Tab');
    assert.equal(await focused(link(nested)),true,'可用键盘进入子树');
    if(js) {
      await page.keyboard.press('Escape');
      assert.equal(await focused(link(nested)),true);
      assert.equal(await visible(panel(nested)),false);
      await page.keyboard.press('Escape');
      assert.equal(await focused(link(first)),true);
      assert.equal(await visible(panel(first)),false);
    }
    if(js) {
      // 模拟 WHB 导航行高大于菜单项的间隙。原先固定 44px 的悬停桥会挡住整行入口。
      await page.addStyleTag({content:'.sky-c-nav{position:relative;padding:28px 0}'});
      await page.hover(link(second));
      const hit = await page.$eval(link(second),a=>{
        const r=a.getBoundingClientRect();
        return document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)===a;
      });
      assert.equal(hit,true,'通栏面板悬停桥不遮挡菜单项');
      const boxSecond = await page.$eval(link(second),a=>a.getBoundingClientRect().toJSON());
      await page.mouse.move(boxSecond.x+5,boxSecond.bottom+15);
      assert.equal(await visible(panel(second)),true,'经过间隙时面板保持展开');
      await page.mouse.move(20,800);
    }
    await page.focus(link(second));
    assert.equal(await visible(panel(second)),true);
    assert.equal(await visible(panel(first)),false);
    assert.equal(await page.$eval(panel(second), el=>el.textContent.trim()),'品牌介绍');
    assert.ok((await box(panel(second)))[2]>640,'通栏按父容器展开');
    if (js) {
      await page.$eval(root,nav=>{
        const header = document.createElement('header');
        header.style.cssText='display:flex;width:min(1200px,100%);height:120px;align-items:center;margin:auto';
        const col = document.createElement('div');
        col.style.cssText='width:280px;position:relative';
        nav.before(header);
        header.append(col,document.createElement('div'));
        col.append(nav);
      });
      await page.focus(link(second));
      const actual = await box(panel(second));
      assert.equal(actual[2],1200,'导航位于窄列也要使用整行宽度');
      const row = await box('header');
      assert.deepEqual(actual.slice(0,2),row.slice(0,2),'面板与页眉内容行对齐');
      await page.setViewport({width:390,height:900});
      await page.waitForFunction(sel=>!document.querySelector(sel).style.width,{},panel(second));
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,'收窄断点清除通栏宽度');
      await page.setViewport({width:1440,height:900});
    }
  }
  if(js || mobile) assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,'无整页横向滚动');
  if(js) {
    await page.goto(process.argv[2]+'/vertical');
    await page.waitForFunction(()=>document.documentElement.dataset.skyNavBound === '1');
    const trigger = '.sky-c-vertical > .sky-nav-list > [data-panel-key]';
    const sibling = '.sky-c-vertical a[href="/sibling"]';
    assert.equal(await page.$eval(link(trigger),a=>a.hasAttribute('href') || !!a.closest('.is-current')),false);
    assert.equal(await page.$eval('.sky-c-vertical a[href="/long"]',a=>a.scrollWidth<=a.clientWidth+1),true,'长英文在列内换行');
    if(mobile) await page.tap(link(trigger));
    else await page.hover(link(trigger));
    assert.equal(await visible(panel(trigger)),true);
    const side = await box(panel(trigger));
    if(!mobile) {
      const parent = await box(trigger);
      assert.ok(side[0]>=parent[1]-1 && side[1]<=1440,JSON.stringify({side,parent}));
    }
    assert.ok(await page.$eval(sibling,a=>{
      const r=a.getBoundingClientRect();
      return document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)===a;
    }),'竖排面板不遮挡同级入口');
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    await page.goto(process.argv[2]+'/edge');
    await page.waitForFunction(()=>document.documentElement.dataset.skyNavBound === '1');
    const sub = '.sky-c-edge .sky-nav-sub';
    const parent = '.sky-c-edge .sky-nav-item.has-children > a';
    const inside = async stage => {
      const rect = await box(sub);
      const width = await page.evaluate(()=>document.documentElement.clientWidth);
      assert.ok(rect[0]>=15 && rect[1]<=width-15,stage+':'+JSON.stringify(rect));
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,stage);
    };
    assert.equal(await page.$eval('.sky-c-edge',el=>el.hasAttribute('data-nav-submenu')),true);
    await inside('未展开的二级菜单不撑开页面');
    if(mobile) await page.tap('.sky-c-edge .sky-nav-sub-chevron');
    else await page.hover(parent);
    await page.waitForFunction(sel=>getComputedStyle(document.querySelector(sel)).visibility==='visible',{},sub);
    await inside('展开后子项完整落在视口');
    if(!mobile) {
      await page.setViewport({width:210,height:900});
      await page.waitForFunction(sel=>document.querySelector(sel).style.whiteSpace==='normal',{},sub+' a');
      await inside('窄端长文本换行');
      await page.setViewport({width:1440,height:900});
      await page.waitForFunction(sel=>!document.querySelector(sel).style.whiteSpace,{},sub+' a');
      await inside('变宽后恢复原宽度');
    }
  }
  console.log(JSON.stringify({mobile,js,ok:true}));
  await page.close();
}

// 加载与工作台相同的编辑器资产，走真实 DOM 事件、几何事务、历史补丁和复制入口。
async function inspector(browser) {
  const page = await browser.newPage();
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(process.argv[2]);
  const result = await page.evaluate(async () => {
    const { navPanel } = await import('/js/editor/methods/controls/repeater.js');
    const { configureCatalog } = await import('/js/editor/catalog.js');
    const { initializeGeometry, flushGeometryEdits } = await import('/js/editor/geometry-inspector.js');
    const { applyHistoryStep } = await import('/js/editor/history-patch.js');
    const { nodesMethods } = await import('/js/editor/methods/nodes.js');
    const { canvasMethods } = await import('/js/editor/methods/canvas.js');
    const { synchronize } = await import('/js/editor/geometry-transaction.js');
    const ok = (value,why) => {if(!value)throw new Error(why);};
    configureCatalog({items:{'core.container':{displayName:'容器',defaultProps:{}}}});
    const host = document.createElement('div');
    document.body.appendChild(host);
    let index = 0;
    const wb = {
      doc:{root:[{type:'core.nav',id:'nav',props:{items:[{label:'甲'},{label:'乙'},{label:'丙'}]},children:[]}],settings:{}},
      device:'desktop',selectedId:'nav',undoStack:[],redoStack:[],
      findNode(id){return this.doc.root.find(n=>n.id===id);},findParent(){return null;},
      makeIdAllocator(){return ()=>'node'+ ++index;},
      syncInspector(){
        const panel = document.createElement('main');
        host.replaceChildren(panel);
        navPanel({node:this.doc.root[0],self:this,panel});
      },
      snapshot(){},saveState:'saved',renderTree(){},renderUI(){},backupDoc(){},flushCanvas(){},setNotice(){},patchCanvas(){},
      refreshFieldHints(){},select(id){this.selectedId=id;},
      async fetchCanvasHTML(){return '<!doctype html><html><body></body></html>';},
    };
    initializeGeometry(wb);
    wb.syncInspector();
    const node = () => wb.doc.root[0];
    const btn = (name, index=0) => [...host.querySelectorAll('button')].filter(b=>b.textContent===name)[index];
    const change = (el,value) => {el.value=value;el.dispatchEvent(new Event('change'));};
    const flush = async () => ok(await flushGeometryEdits(wb),'事务失败');
    const stale = btn('添加下拉面板',1);
    btn('添加下拉面板').click();
    await flush();
    stale.click();
    ok(node().children.length===1 && node().props.panels.length===1,'迟到事件覆盖');
    const step = wb.undoStack.at(-1);
    const previous = applyHistoryStep(wb.doc,step,-1);
    ok(!previous.root[0].children?.length && !previous.root[0].props.items[0].panelKey,'撤销残留');
    const again = applyHistoryStep(previous,step,1);
    ok(again.root[0].children.length===1 && again.root[0].props.items[0].panelKey==='panel1','重做断链');
    change(host.querySelector('[aria-label="面板宽度"]'),'custom');
    change(host.querySelector('input[type="number"]'),'740');
    change(host.querySelector('[aria-label="关联菜单项"]'),'2');
    change(host.querySelectorAll('input[placeholder="菜单文字"]')[2],'已改名');
    ok(!node().props.items[0].panelKey && node().props.items[2].panelWidth==='740px' && node().props.items[2].label==='已改名','改绑或改名失败');
    btn('编辑面板').click();
    ok(wb.selectedId===node().children[0].id,'编辑目标错误');
    wb.selectedId='nav';
    btn('添加下拉面板').click();
    await flush();
    const copy = structuredClone(node());
    canvasMethods.prepareInsertedNodes.call(wb,[copy]);
    ok(copy.id!=='nav' && copy.children[0].id!==node().children[0].id && copy.props.panels[0].key===copy.props.items[2].panelKey,'克隆改写稳定键');
    copy.children.reverse();
    ok(synchronize(copy,{op:'move',index:0,to:1}) && copy.props.panels[1].key===copy.props.items[2].panelKey,'移动断链');
    copy.children.splice(1,1);
    ok(nodesMethods.syncAlignFromChildren(copy,{op:'remove',index:1}) && !copy.props.items[2].panelKey && copy.props.panels.length===1,'树删除断链');
    btn('移除面板').click();
    await flush();
    ok(node().children.length===1 && node().props.items[2].panelKey===node().props.panels[0].key,'移除篡改其它面板');
    btn('✕',2).click();
    await flush();
    ok(!node().props.panels.length && !node().children.length && node().props.items.length===2,'菜单删除残留面板');
    return true;
  });
  assert.equal(result,true);
  console.log('检查器增删、改绑、宽度、编辑、克隆、重排、撤销与重做通过');
  await page.close();
}

(async()=>{
  const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME||'/usr/bin/google-chrome',headless:!process.env.WB_NAV_XVFB,args:['--no-sandbox',...(process.env.WB_NAV_XVFB ? ['--ozone-platform=x11','--force-device-scale-factor=1','--window-size=1520,1024','--disable-gpu'] : [])]});
  try {
    for(const js of [true,false]) for(const mobile of [false,true]) await check(browser,mobile,js);
    await inspector(browser);
    assert.deepEqual(errors,[]);
  } finally {await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
