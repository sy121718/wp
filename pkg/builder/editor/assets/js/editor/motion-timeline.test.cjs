const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

test('时间轴在窄检查器编辑多轨、拖动、撤销和校验，锁定或切换选区后不误写', async t => {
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
    await page.evaluate(async () => {
        const {motionTimeline} = await import('/editor/methods/controls/motion-timeline.js');
        const panel = document.querySelector('main');
        const node = {id:'demo', type:'core.heading', props:{}};
        const state = {history:[], patches:0, replays:0};
        const self = {selectedId:'demo', findNode:()=>node, findParent:()=>null,
            snapshot(){state.history.push(structuredClone(node.props))},
            renderTree(){}, renderUI(){}, patchCanvas(){state.patches++}, replayCanvasMotion(){state.replays++}};
        const mount = () => {panel.replaceChildren(); motionTimeline({panel,node,self})};
        Object.assign(window,{demo:node, host:self, state, mount, tracks:()=>node.props.advanced.interaction.animationTracks,
            action:label=>Array.from(panel.querySelectorAll('button')).find(b=>b.textContent===label).click()});
        mount();
    });
    const add = async recipe => {
        await page.select('.wb-mt-row select', recipe);
        await page.click('.wb-mt-row button');
    };
    const action = label => page.evaluate(s=>window.action(s), label);
    await page.click('summary');
    await page.waitForSelector('.wb-mt-row select');
    await add('focus');
    await action('添加帧');
    assert.deepEqual(await page.evaluate(()=>tracks()[0].frames.map(f=>f.offset)), [0,50,100]);
    const range = '.wb-mt-settings input[type=range]';
    await page.focus(range);
    await page.keyboard.press('ArrowRight');
    assert.equal(await page.evaluate(()=>tracks()[0].frames[1].offset),50.01);
    assert.equal(await page.evaluate(()=>document.activeElement.type),'range');
    const box = await page.$eval(range, el => {el.scrollIntoView({block:'center'}); return el.getBoundingClientRect().toJSON()});
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width * .75, box.y + box.height / 2, {steps:5});
    assert.equal(await page.evaluate(()=>state.history.length),3);
    await page.mouse.up();
    assert.equal(await page.evaluate(()=>state.history.length),4);
    assert.ok(await page.evaluate(()=>tracks()[0].frames[1].offset>65));
    const transform = 'input[placeholder="translateY(12px)"]';
    const edit = value => page.$eval(transform, (el,v) => {
        el.value = v;
        el.dispatchEvent(new Event('change'));
        return el.checkValidity();
    },value);
    assert.equal(await edit('url(invalid)'),false);
    assert.equal(await page.evaluate(()=>state.history.length),4);
    assert.equal(await edit('translateY(10px) rotate(30deg)'),true);
    const cdp = await page.createCDPSession();
    await page.focus(transform);
    await page.$eval(transform, el => el.select());
    await cdp.send('Input.imeSetComposition', {text:'变换', selectionStart:2, selectionEnd:2});
    assert.deepEqual(await page.evaluate(()=>[document.activeElement.value,state.history.length]),['变换',5]);
    await cdp.send('Input.insertText', {text:'rotate(45deg)'});
    await page.keyboard.press('Tab');
    assert.equal(await page.evaluate(()=>tracks()[0].frames[1].transform),'rotate(45deg)');
    await add('lift');
    await add('near');
    await action('上移');
    await action('重播动画');
    await page.click('.wb-check-field input');
    assert.deepEqual(await page.evaluate(()=>[tracks()[0].frames[1].transform,tracks()[1].scroll.trigger,tracks()[2].staggerMs,
        demo.props.advanced.interaction.tracksDisabled,state.replays,state.history.length===state.patches]),['rotate(45deg)','section',100,true,1,true]);
    assert.ok(await page.$eval('main',el=>el.scrollWidth<=el.clientWidth));
    await page.evaluate(()=>{demo.locked=true;action('删除轨道');demo.locked=false;host.selectedId='other';action('删除轨道');host.selectedId='demo'});
    assert.equal(await page.evaluate(()=>tracks().length),3);
    await action('删除轨道');
    assert.equal(await page.evaluate(()=>tracks().length),2);
    await page.evaluate(()=>{demo.props=state.history.pop();mount()});
    await page.waitForSelector('.wb-mt-lanes');
    assert.equal(await page.evaluate(()=>tracks()[1].scroll.trigger),'section');
    await page.evaluate(()=>{
        demo.props.advanced.interaction.animationTracks=[{name:'a',frames:Array.from({length:39},(_,offset)=>({offset,opacity:'1'}))}];
        mount();
    });
    await page.waitForSelector('.wb-mt-lanes');
    await add('fade');
    assert.equal(await page.evaluate(()=>tracks().length),1);
    await action('添加帧');
    await action('添加帧');
    assert.equal(await page.evaluate(()=>tracks()[0].frames.length),40);
    await page.evaluate(()=>{
        demo.props.advanced.interaction.animationTracks=[
            {name:'scroll',preset:'marquee',fromX:'-100',toX:'0'},
            {name:'r',preset:'rotate'}, {name:'p',preset:'pulse'}, {name:'s',preset:'stagger'}
        ];
        mount();
    });
    await page.waitForSelector('.wb-mt-lanes');
    assert.equal(await page.$$eval('.wb-mt-rail i',list=>list.length),10);
    assert.equal(await page.evaluate(()=>tracks().some(t=>t.frames)),false);
    await action('添加帧');
    assert.deepEqual(await page.evaluate(()=>tracks()[0].frames.map(f=>f.offset)),[0,25,50,100]);
    assert.equal(await page.evaluate(()=>tracks()[1].frames),undefined);
    assert.deepEqual(errors,[]);
});
