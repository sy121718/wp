const assert = require('node:assert/strict');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

(async () => {
    const browser = await puppeteer.launch({ headless:true, executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',args:['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        page.setDefaultTimeout(9000);
        const errors=[];
        page.on('pageerror',err=>errors.push(String(err)));
        page.on('dialog',dialog=>{errors.push('未使用公共确认框');return dialog.dismiss();});
        const writes=[];
        page.on('request',request=>{
            if (request.method()!=='POST'||new URL(request.url()).pathname!=='/admin/themes/design-reset') return;
            const payload=JSON.parse(request.postData());
            if (['apply','restore'].includes(payload.action)) writes.push(payload);
        });
        const ask=async selector=>{
            await page.click(selector);
            await page.waitForSelector('dialog.wb-confirm[open] .wb-confirm-ok',{visible:true});
        };
        const respond=async ok=>{
            await page.click(ok?'.wb-confirm-ok':'.wb-confirm-cancel');
            await page.waitForSelector('dialog.wb-confirm[open]',{hidden:true});
        };
        page.on('response',r=>{if (r.url().includes('design-reset') && !r.ok()) console.log(r.status(),r.url());});
        try {
            for (const width of [390,1440]) {
                writes.length=0;
                await page.setViewport({width,height:940});
                const res=await page.goto(process.argv[2],{waitUntil:'load'});
                assert.equal(res.status(),200);
                await page.click('#theme-design-reset > summary');
                await page.waitForSelector('[data-dr-preview]:enabled');
                await page.select('[data-dr=Site]',process.argv[3]);
                await page.select('[data-dr=Mode]','full');
                assert.equal(await page.$$eval('[data-group]:checked',boxes=>boxes.length),11);
                await page.click('[data-dr-preview]');
                await page.waitForSelector('[data-dr-apply]:enabled');
                assert.equal(await page.$eval('[data-stat=Count]',el=>el.textContent),'1');
                assert.equal(await page.$eval('[data-dr-result] iframe',el=>el.hasAttribute('sandbox') && el.srcdoc.includes('保留这段内容')),true);
                if (process.env.DR_PROOF) await page.screenshot({path:process.env.DR_PROOF+width+".jpg"});
                assert.equal(await page.$eval('#theme-design-reset',el=>el.scrollWidth<=el.clientWidth+1),true);
                await page.click('[data-group=buttons]');
                assert.equal(await page.$eval('[data-dr=Mode]',el=>el.value),'custom');
                assert.equal(await page.$eval('[data-dr-apply]',el=>el.disabled),true);
                await page.click('[data-dr-preview]');
                await page.waitForSelector('[data-dr-apply]:enabled');
                const apply='[data-dr-apply]';
                await ask(apply);
                await respond(false);
                assert.equal(await page.$eval(apply,el=>el.disabled),false);
                // 即使脚本直接修改输入值而没有触发 input，也不能使用旧摘要。
                await ask(apply);
                await page.$eval('[data-dr=Component]',el=>{el.value='core.button';});
                await respond(true);
                assert.equal(await page.$eval(apply,el=>el.disabled),true);
                await page.$eval('[data-dr=Component]',el=>{el.value='';});
                await page.click('[data-dr-preview]');
                await page.waitForSelector('[data-dr-apply]:enabled');
                // 同一份输入第二次预览可能产生相同摘要，先前的确认仍不得生效。
                await ask(apply);
                await page.$eval('[data-dr-preview]',el=>el.click());
                await page.waitForSelector('[data-dr-apply]:enabled');
                await respond(true);
                assert.deepEqual(writes,[]);
                await ask(apply);
                await respond(true);
                await page.waitForSelector('[data-dr-history] p:first-child button');
                await page.waitForSelector('[data-dr-preview]:enabled');
                await page.click('#theme-design-reset > details > summary');
                const undo='[data-dr-history] p:first-child button';
                await ask(undo);
                await respond(false);
                await ask(undo);
                await page.$eval('[data-dr-refresh]',el=>el.click());
                await page.waitForSelector('[data-dr-preview]:enabled');
                await respond(true);
                assert.deepEqual(writes.map(x=>x.action),['apply']);
                assert.ok(writes[0].digest);
                await ask(undo);
                await respond(true);
                await page.waitForFunction(()=>!document.querySelector('[data-dr-history] p:first-child button') && !document.querySelector('[data-dr-preview]').disabled);
                assert.deepEqual(writes.map(x=>x.action),['apply','restore']);
                assert.ok(writes[1].snapshot);
                console.log(width,await page.$eval('[data-dr-status]',el=>el.textContent));
            }
            assert.deepEqual(errors,[]);
        } catch(e) {
            console.log(errors,await page.evaluate(()=>[document.querySelector('[data-dr-status]')?.textContent,document.body.innerText.slice(0,380)]));
            throw e;
        }
    } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
