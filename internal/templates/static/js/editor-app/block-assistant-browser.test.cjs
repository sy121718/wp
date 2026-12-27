// 使用 Jet 实际输出、真实编辑器入口和原生撤销。仅将外部模型及后台业务请求换成可控回执。
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const {execFileSync} = require('node:child_process');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(os.homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

test('区块助手延迟加载，校验修改建议、设备和版本，确认后可撤销', async t => {
    const root = path.resolve(__dirname, '../../../../..');
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gowp-block-'));
    t.after(() => fs.rmSync(dir, {recursive:true, force:true}));
    execFileSync('go', ['test', './public/test/viewtest/templates', '-count=1', '-run', '^TestAIBlockAssistantPermissions$'], {
        cwd:root, env:{...process.env, GOWP_BLOCK_ASSISTANT_FIXTURE:dir}, stdio:'inherit'
    });
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true,
        args:['--no-sandbox','--disable-gpu']});
    t.after(() => browser.close());
    const page = await browser.newPage();
    await page.setViewport({width:1280, height:820});
    page.setDefaultTimeout(5000);
    await page.setRequestInterception(true);
    const calls = [], assets = [];
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    let next = '选中按钮后，在内容面板设置链接。';
    let release;
    page.on('request', async request => {
        const name = new URL(request.url()).pathname;
        if (request.isNavigationRequest() && request.frame() === page.mainFrame()) {
            return request.respond({contentType:'text/html;charset=utf-8',body:fs.readFileSync(path.join(dir, 'zh-CN.html'))});
        }
        if (name.startsWith('/static/')) {
            assets.push(name);
            for (const home of ['internal/templates/static','pkg/view/ui/assets','pkg/builder/editor/assets']) {
                const file = path.join(root,home,name.slice(8));
                if (!fs.existsSync(file)) continue;
                return request.respond({contentType:name.endsWith('.js')?'application/javascript':'text/css',body:fs.readFileSync(file)});
            }
        }
        if (name === '/admin/ai/ask/stream') {
            const params = new URLSearchParams(request.postData());
            calls.push({params,token:request.headers()['x-csrf-token']});
            const answer = next;
            if (answer === '迟到') await new Promise(resolve => {release=resolve;});
            const events = [{kind:'text',text:answer},{kind:'done',answer}];
            return request.respond({contentType:'text/event-stream',body:events.map(e=>'data: '+JSON.stringify(e)+'\n\n').join('')}).catch(()=>{});
        }
        return request.respond({contentType:'text/html',body:'<!doctype html><html></html>'});
    });
    const panel = '#wb-ai-block';
    const selector = key => panel+' [data-'+key+']';
    const open = async () => {
        await page.click('#wb-block-ask');
        await page.waitForSelector(panel+'[open]',{visible:true});
    };
    const wait = () => page.waitForFunction(sel => document.querySelector(sel).hidden,{},selector('stop'));
    const value = () => page.evaluate(() => window.__wb.findNode('title').props);
    const click = key => page.click(selector(key));
    const ask = async (response, action='generate') => {
        next = response;
        await click(action);
        await wait();
    };
    await page.goto('https://test.invalid/workbench?secret=do-not-share',{waitUntil:'load'});
    assert.deepEqual(errors,[]);
    assert.equal(assets.some(s=>s.endsWith('/block-assistant.js')),false);
    await page.evaluate(() => {
        localStorage.setItem('gowp.ai.wb.prefs.v1', JSON.stringify({providerKey:'demo', model:'model-a'}));
        window.__wb.select('title');
    });
    await open();
    await page.type(panel+' textarea','帮我改写');
    await ask('参考用法','explain');
    assert.equal(calls[0].params.get('guide'),'true');
    assert.equal(calls[0].params.has('writing'),false);
    assert.equal(calls[0].params.has('block'),false);
    assert.equal(calls[0].params.has('quote'),false);
    assert.equal(calls[0].token,'block-test');
    assert.equal(calls[0].params.get('model'),'model-a');
    assert.equal(calls[0].params.get('projectId'),'project-A');
    assert.equal(calls[0].params.get('ctxPath'),'/workbench');
    assert.ok(![...calls[0].params.values()].join(' ').match(/never-send|新品|do-not-share/));
    assert.equal(await page.$eval(selector('answer'),el=>el.textContent),'参考用法');
    assert.equal(await page.$eval(selector('before'),el=>el.textContent),'新品');
    await click('share-label');
    assert.equal(await page.$eval(selector('share'),el=>el.checked),true);
    await ask('<img src=x>');
    assert.equal(await page.$eval(selector('apply'),el=>el.disabled),true);
    assert.equal(calls[1].params.get('quote'),'新品');
    assert.equal(calls[1].params.get('writing'),'true');
    assert.equal(calls[1].params.get('block'),'true');
    await ask('新品上市');
    assert.equal((await value()).text,'新品');
    await click('apply');
    assert.equal((await value()).text,'新品上市');
    await page.evaluate(()=>window.__wb.undo());
    assert.equal((await value()).text,'新品');
    await page.evaluate(() => window.__wb.setDevice('mobile'));
    await open();
    await page.select(panel+' select','fontSize');
    await page.type(panel+' textarea','字号加大');
    await ask('999px');
    assert.equal(await page.$eval(selector('apply'),el=>el.disabled),true);
    await ask('22px');
    await click('apply');
    assert.deepEqual((await value()).advanced.fontSize,{desktop:'28px',mobile:'22px'});
    await open();
    await page.type(panel+' textarea','改写');
    await ask('旧选区的标题');
    await page.evaluate(()=>window.__wb.select('cta'));
    await click('apply');
    assert.equal((await value()).text,'新品');
    assert.equal(await page.evaluate(()=>window.__wb.findNode('cta').props.text),'详情');
    await click('close');
    await open();
    await page.type(panel+' textarea','调整按钮');
    await ask('了解更多');
    await page.evaluate(()=>window.__wb.draftVersion++);
    await click('apply');
    assert.equal(await page.evaluate(()=>window.__wb.findNode('cta').props.text),'详情');
    await click('close');
    await open();
    await page.type(panel+' textarea','改写');
    next = '迟到';
    await click('generate');
    await page.waitForSelector(selector('stop'),{visible:true});
    await click('stop');
    release();
    await ask('查看活动');
    assert.equal(await page.$eval(selector('answer'),el=>el.textContent),'查看活动');
    await click('close');
    await page.evaluate(()=>{window.__wb.findNode('cta').locked=true;});
    await page.setViewport({width:375,height:720});
    await open();
    assert.equal(await page.$eval(selector('generate'),el=>el.hidden),true);
    assert.equal(await page.$eval(panel,el=>el.scrollWidth<=el.clientWidth),true);
    assert.equal(assets.filter(s=>s.endsWith('/block-assistant.js')).length,1);
    assert.deepEqual(errors,[]);
});
