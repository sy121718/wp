const assert = require('node:assert/strict');
const { launch } = require('./puppeteer.cjs');

(async () => {
    const browser = await launch({headless:true, args:['--no-sandbox','--disable-gpu']});
    try {
        const page = await browser.newPage();
        const errors = [];
        page.on('pageerror', e => errors.push(e.message));
        page.setDefaultTimeout(15000);
        await page.setViewport({width:1440,height:1000});
        await page.goto(process.argv[2]+'/editor');
        const inspect = async () => {
            await page.waitForFunction(() => window.__wb?.findNode('editable'));
            await page.evaluate(() => {
                const w = window.__wb;
                w.select('editable');
                w.tab = 'motion';
                w.syncInspector();
            });
            await page.waitForSelector('.wb-motion-timeline');
        };
        await inspect();
        const state = () => page.evaluate(() => window.__wb.findNode('editable').props.advanced.interaction);
        for (const [value, count] of [['bounce-in-left',44],['circ-in-out',8]]) {
            assert.equal(await page.evaluate(value => {
                const sel = document.querySelector('option[value="'+value+'"]').parentElement;
                sel.value = value;
                sel.dispatchEvent(new Event('change',{bubbles:true}));
                return [...sel.options].filter(o=>o.value).length;
            },value), count);
        }
        assert.equal((await state()).entrance,'bounce-in-left');
        assert.equal((await state()).entranceEasing,'circ-in-out');
        const panel = '.wb-motion-timeline';
        await page.click(panel+' summary');
        await page.waitForSelector(panel+' select',{visible:true});
        await page.select(panel+' select','lift');
        await page.click(panel+' .wb-mt-row > button');
        const first = await state();
        assert.ok(first.animationTracks[0].staggerMs>0);
        await page.evaluate(()=>window.__wb.undo());
        assert.ok(!(await state()).animationTracks?.length);
        await page.evaluate(()=>window.__wb.redo());
        assert.deepEqual(await state(),first);
        // 从实际注入的组件目录选择部件，分端设置与另一节点的联动均需保存到草稿。
        const selectTrack = async value => {
            const selector = panel+' .wb-mt-settings select:has(option[value="'+value+'"])';
            await page.waitForSelector(selector,{visible:true});
            await page.select(selector,value);
        };
        await selectTrack('subtitle');
        await selectTrack('mobile');
        const part = await state();
        assert.equal(part.animationTracks[0].target,'subtitle');
        assert.equal(part.animationTracks[0].device,'mobile');
        await page.click('.wb-page-motion > summary');
        await page.waitForSelector('.wb-page-motion-list input[type=checkbox]');
        await page.select('.wb-page-motion-controls select:has(option[value=siblings])','siblings');
        await page.click('.wb-page-motion-pair > button.wb-btn');
        if (process.env.GOWP_MOTION_EVIDENCE) {
            await page.$eval('.wb-page-motion',el=>el.scrollIntoView({block:'center'}));
            await page.screenshot({path:process.env.GOWP_MOTION_EVIDENCE+'/composition.png'});
        }
        const saved = await state();
        assert.equal(saved.animationTracks.length,2);
        assert.equal(saved.animationTracks[0].target,'subtitle');
        const peer = () => page.evaluate(()=>window.__wb.findNode('control').props.advanced?.interaction?.animationTracks);
        assert.equal((await peer())[0].delayMs,120);
        await page.evaluate(()=>window.__wb.undo());
        assert.deepEqual(await state(),part);
        assert.ok(!(await peer())?.length);
        await page.evaluate(()=>window.__wb.redo());
        assert.deepEqual(await state(),saved);
        const response = page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));
        await page.click('#wb-save-draft');
        const result = await response;
        assert.equal(result.status(),200);
        await result.buffer();
        await page.waitForNetworkIdle({idleTime:250});
        await page.reload();
        await inspect();
        assert.deepEqual(await state(),saved);
        if (process.env.GOWP_MOTION_EVIDENCE) {
            await page.evaluate(()=>document.querySelector('.wb-motion-timeline').open=true);
            await page.$eval(panel,el=>el.scrollIntoView());
            await page.screenshot({path:process.env.GOWP_MOTION_EVIDENCE+'/timeline.png'});
        }
        assert.ok(await page.evaluate(async()=> (await fetch('/fixture/publish',{method:'POST'})).ok));
        await page.goto(process.argv[2]+'/published');
        assert.match(await page.$eval('.sky-c-editable',el=>getComputedStyle(el).animationName),/sky-track-/);
        const secondary = () => page.$eval('.sky-c-editable .sky-heading-sub',el=>getComputedStyle(el).animationName);
        assert.doesNotMatch(await secondary(),/sky-track-/);
        assert.match(await page.$eval('.sky-c-control',el=>getComputedStyle(el).animationName),/sky-track-/);
        await page.setViewport({width:375,height:800});
        assert.match(await secondary(),/sky-track-/);
        await page.emulateMediaFeatures([{name:"prefers-reduced-motion",value:"reduce"}]);
        await page.waitForFunction(()=>getComputedStyle(document.querySelector(".sky-c-editable")).animationName==="none");
        assert.equal(await secondary(),'none');
        assert.deepEqual(errors,[]);
        console.log('MOTION-BROWSER-OK');
    } finally { await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
