const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

test('整页编排按父子分组、拖动与撤销，保留用户轨道和锁定区，批量失败时原子拒绝', async t => {
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(4000);
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    await page.setRequestInterception(true);
    page.on('request', req => {
        const url = new URL(req.url());
        if (req.isNavigationRequest()) return req.respond({contentType:'text/html',body:'<!doctype html><meta charset=utf-8><main style="width:260px"></main>'});
        if (!/^\/editor\/[\w/-]+\.js$/.test(url.pathname)) return req.abort();
        const filename = path.join(__dirname, url.pathname.slice(8));
        if (!fs.existsSync(filename)) return req.abort();
        return req.respond({contentType:'application/javascript',body:fs.readFileSync(filename)});
    });
    await page.goto('http://editor.test/');
    await page.addStyleTag({path:path.join(__dirname,'../../css/editor.css')});
    await page.evaluate(async ()=>{
        const {pageMotion}=await import('/editor/methods/controls/page-motion.js');
        const {motionTimeline}=await import('/editor/methods/controls/motion-timeline.js');
        const {stateMethods}=await import('/editor/methods/state.js');
        const node=(id,children=[],interaction={},type='core.container')=>({id,name:id,type,children,props:{advanced:{interaction}}});
        const existing={id:'author',name:'author',durationMs:600,delayMs:40,staggerMs:150,preset:'rotate'};
        const root=[node('stage',[node('group',[node('a'),node('b',[],{animationTracks:[existing]}),
            {...node('l',[node('lockedchild')]),locked:true}])],{scrollStory:'stage'}),
            node('slot',[node('slotchild')],{},'core.slot'),node('layout',[],{},'core.layoutSlot')];
        const walk=(list,parent=null)=>list.flatMap(n=>[{n,parent},...walk(n.children,n)]);
        const panel=document.querySelector('main');
        const host={...stateMethods,doc:{root,settings:{}},meta:{},selectedId:'group',selectedIds:['group'],undoStack:[],redoStack:[],
            findNode(id){return walk(this.doc.root).find(x=>x.n.id===id)?.n},
            findParent(id){return walk(this.doc.root).find(x=>x.n.id===id)?.parent},
            invalidateInspector(){},renderTree(){},renderUI(){},backupDoc(){},patchCanvas(){},
            refreshCanvas(){this.commitPendingHistory()},select(id){this.jump=id},
            syncInspector(){
                panel.replaceChildren();
                const ctx={panel,self:this,node:this.findNode(this.selectedId)};
                motionTimeline(ctx);pageMotion(ctx);
                panel.querySelector('.wb-page-motion').open=true;
            }};
        Object.assign(window,{host,interaction:id=>host.findNode(id).props.advanced.interaction,
            tracks:id=>window.interaction(id).animationTracks||[],
            action:label=>Array.from(panel.querySelectorAll('.wb-page-motion button')).find(b=>b.textContent===label).click()});
        host.syncInspector();
    });
    const scope='.wb-page-motion-controls > label select';
    const recipe='.wb-page-motion-pair select';
    const bar='.wb-page-motion-bar';
    const apply=()=>page.evaluate(()=>action('套用组合'));
    await page.waitForSelector(scope);
    assert.equal(await page.$eval('[data-motion-player=page] select',s=>s.value),'page');
    assert.equal(await page.$$eval('.wb-page-motion-head input:disabled',els=>els.length),5);
    assert.equal(await page.$eval('.wb-page-motion-time',el=>el.textContent),'190–790 ms');
    await page.select(scope,'tree');
    await page.select(recipe,'nested');
    await apply();
    assert.deepEqual(await page.evaluate(()=>[tracks('group')[0].name,tracks('a')[0].delayMs,tracks('b')[1].delayMs,
        tracks('b')[0].id,tracks('l').length,tracks('lockedchild').length,host.undoStack.length]),['fade',120,120,'author',0,0,1]);
    await page.evaluate(()=>host.undo());
    assert.deepEqual(await page.evaluate(()=>[tracks('group').length,tracks('a').length,tracks('b').length]),[0,0,1]);
    await page.evaluate(()=>host.redo());
    await page.waitForSelector(scope);
    assert.deepEqual(await page.evaluate(()=>[tracks('group').length,tracks('a').length,tracks('b').length]),[1,1,2]);
    await page.select(scope,'children');
    await page.select(recipe,'stage');
    await apply();
    assert.deepEqual(await page.evaluate(()=>[tracks('a')[0].name,tracks('b')[1].name,tracks('b')[1].scroll.trigger]),['far','near','section']);
    await page.evaluate(()=>action('清除组合'));
    assert.deepEqual(await page.evaluate(()=>[tracks('a').length,tracks('b').length,tracks('b')[0].name]),[0,1,'author']);
    await page.select(recipe,'cascade');
    await apply();
    const box=await page.$eval(bar,el=>{el.scrollIntoView({block:'center'});return el.getBoundingClientRect().toJSON()});
    await page.mouse.move(box.x+10,box.y+10);
    await page.mouse.down();
    await page.mouse.move(box.x+55,box.y+10,{steps:6});
    assert.equal(await page.evaluate(()=>tracks('group')[0].delayMs),0);
    await page.mouse.up();
    const delay=await page.evaluate(()=>tracks('group')[0].delayMs);
    assert.ok(delay>0);
    await page.keyboard.press('ArrowRight');
    assert.equal(await page.evaluate(()=>tracks('group')[0].delayMs),delay+10);
    await page.click('.wb-page-motion-row details summary');
    await page.waitForSelector('.wb-page-motion-row details input');
    await page.evaluate(()=>{
        const [delay,duration]=document.querySelectorAll('.wb-page-motion-row details input');
        delay.value='333';duration.value='444';action('更新时间');
    });
    assert.deepEqual(await page.evaluate(()=>[tracks('group')[0].delayMs,tracks('group')[0].durationMs]),[333,444]);
    await page.$eval('.wb-motion-timeline',el=>el.open=true);
    await page.waitForSelector('.wb-mt-lanes');
    assert.equal(await page.$eval('.wb-mt-settings input[type=number]',e=>e.value),'444');
    await page.click('.wb-mt-row button');
    assert.equal(await page.$$eval('.wb-page-motion-bar',els=>els.length),5);
    assert.ok(await page.$eval('main',el=>el.scrollWidth<=el.clientWidth));
    await page.evaluate(()=>{host.findNode('b').locked=true;action('清除组合')});
    assert.equal(await page.evaluate(()=>tracks('a').length),1);
    await page.evaluate(()=>{
        host.findNode('b').locked=false;
        tracks('b')[0].frames=Array.from({length:39},(_,offset)=>({offset,opacity:'1'}));
        host.syncInspector();
    });
    await page.waitForSelector(scope);
    await page.select(scope,'children');
    await page.select(recipe,'together');
    await apply();
    assert.equal(await page.evaluate(()=>tracks('a')[0].name),'lift');
    assert.match(await page.$eval('.wb-page-motion [role=status]',el=>el.textContent),/40/);
    await page.click('.wb-page-motion-head button');
    assert.equal(await page.evaluate(()=>host.jump),'stage');
    assert.deepEqual(errors,[]);
});
