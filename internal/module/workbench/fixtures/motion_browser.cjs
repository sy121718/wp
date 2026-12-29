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
        const saved = await state();
        assert.ok(saved.animationTracks[0].staggerMs>0);
        await page.evaluate(()=>window.__wb.undo());
        assert.ok(!(await state()).animationTracks?.length);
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
        await page.emulateMediaFeatures([{name:"prefers-reduced-motion",value:"reduce"}]);
        await page.waitForFunction(()=>getComputedStyle(document.querySelector(".sky-c-editable")).animationName==="none");
        assert.deepEqual(errors,[]);
        console.log('MOTION-BROWSER-OK');
    } finally { await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
