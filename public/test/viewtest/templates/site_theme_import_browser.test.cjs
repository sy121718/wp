const assert = require('node:assert/strict');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
const source = {
    format:'go-wp-site-theme-v1', name:'Coffee', settings:{}, templates:[], media:[],
    designMode:'structure', designGroups:['layout'],
    pages:[{key:'home',kind:'home',draftPath:'/',draftDocument:{root:[]}}]
};
(async () => {
    const browser = await puppeteer.launch({headless:true, executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', args:['--no-sandbox']});
    try {
        for (const width of [390,1440]) {
            const page = await browser.newPage();
            const errors = [], sent = [];
            page.on('pageerror', e => errors.push(e.message));
            await page.setViewport({width,height:900});
            await page.setRequestInterception(true);
            page.on('request', req => {
                const path = new URL(req.url()).pathname;
                const send = data => req.respond({status:200,contentType:'application/json',body:JSON.stringify({code:200,message:'',data})});
                if (path==='/api/theme/list' || path==='/api/page/list') return send([]);
                if (path==='/admin/themes/install') {
                    sent.push(JSON.parse(req.postData()));
                    return send({id:'theme',pages:{home:'new-home'},templates:{}});
                }
                return req.continue();
            });
            await page.goto(process.argv[2],{waitUntil:'networkidle0'});
            await page.click('[data-pack-open]');
            await page.waitForSelector('#pack-file');
            await page.evaluate(data=>{
                const input=document.querySelector('#pack-file'), files = new DataTransfer();
                files.items.add(new File([JSON.stringify(data)],'test.json',{type:'application/json'}));
                input.files=files.files;
                input.dispatchEvent(new Event('change',{bubbles:true}));
            },source);
            await page.waitForSelector('[data-pack-run]:enabled');
            assert.equal(await page.$eval('#pack-design',e=>e.value),'motion');
            for (const strategy of ['source','theme','structure','custom']) {
                await page.select('#pack-design',strategy);
                assert.deepEqual(await page.$$eval('[data-pack-hint]:not([hidden])',ns=>ns.map(e=>e.dataset.packHint)),[strategy]);
            }
            assert.equal(await page.$eval('#pack-groups',el=>el.offsetWidth>0 && !el.disabled),true);
            assert.equal(await page.$eval('#site-theme',el=>el.scrollWidth<=el.clientWidth),true);
            await page.evaluate(()=>document.querySelectorAll('#pack-groups input:checked').forEach(el=>el.click()));
            assert.equal(await page.$eval('[data-pack-run]',el=>el.disabled),true);
            await page.click('#pack-groups input[value="colors"]');
            if (width===1440) await page.select('#pack-design','motion');
            await page.click('[data-pack-run]');
            await page.waitForSelector('[data-pack-pages]:not([hidden]),[data-pack-error]:not([hidden])',{timeout:5000});
            assert.equal(await page.$eval('[data-pack-error]',el=>el.hidden),true);
            assert.deepEqual(errors,[]);
            assert.equal(sent.length,1);
            assert.equal(sent[0].designMode,width===390?'custom':'motion');
            assert.deepEqual(sent[0].designGroups,width===390?['colors']:undefined);
            assert.equal(sent[0].siteId,'s1');
            console.log(width,sent[0].designMode,sent[0].designGroups);
            await page.close();
        }
    } finally { await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
