const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

test('后台可选控件按需挂载，移动、重挂和命令导航不重复构建', async t => {
    const browser = await puppeteer.launch({headless:true, executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome'});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    const errors = [], requests = [];
    page.on('pageerror', err => errors.push(err.message));
    await page.setRequestInterception(true);
    page.on('request', req => {
        const file = path.basename(new URL(req.url()).pathname);
        if (req.isNavigationRequest()) return req.respond({contentType:'text/html',body:`<!doctype html>
          <script type="application/json" id="admin-command-data">[{"title":"订单","path":"/orders"},{"title":"商品","path":"/products"}]</script>
          <dialog id="admin-command-palette"><input id="admin-command-input"><div id="admin-command-list"></div></dialog>
          <main></main><script src="/static/js/ui/admin-ui.bundle.min.js"></script>`});
        if (!file.endsWith('.js')) return req.respond({status:204});
        requests.push(file);
        const source = [__dirname,path.resolve(__dirname,'../../../../../pkg/view/ui/assets/js/ui')]
            .map(dir=>path.join(dir,file)).find(name=>fs.existsSync(name));
        return source ? req.respond({contentType:'application/javascript',body:fs.readFileSync(source)}) : req.abort();
    });
    await page.goto('http://app.test/admin',{waitUntil:'networkidle0'});
    const optional = ['admin-command-palette','colorfield','iconfield','segmented','count_ring','swipe_check','hovercard'];
    const count = name => requests.filter(file=>file===name+'.js').length;
    for (const name of optional) assert.equal(count(name),0,name);
    const toggle = async () => {
        await page.keyboard.down('Control');
        await page.keyboard.press('k');
        await page.keyboard.up('Control');
    };
    await toggle();
    await page.waitForSelector('dialog[open] .admin-command-item');
    const first = await page.$('.admin-command-item');
    await page.keyboard.press('ArrowDown');
    assert.equal(await first.evaluate(el=>el.isConnected && el.getAttribute('aria-selected')==='false'),true);
    await page.keyboard.type('products');
    assert.equal(await page.$$eval('.admin-command-item', els=>els.length),1);
    await toggle();
    await toggle();
    await page.waitForSelector('dialog[open]');
    await page.keyboard.press('Escape');
    await page.evaluate(()=>{
        document.querySelector('main').innerHTML = '<input data-color-field value="#abc"><span data-icon-static="1" data-icon-name="x"><svg></svg></span><div class="wb-seg"></div><div data-wb-count-ring></div><div data-swipe-check></div><span data-wb-hover></span>';
    });
    await page.waitForSelector('.wbc-swatch');
    await page.waitForSelector('[data-icon-done]');
    await page.evaluate(async()=>{
        const root = document.querySelector('main');
        const parent = document.createElement('div');
        const child = document.createElement('div');
        let scans = 0;
        WBUI.register(scope=>{if(scope===parent || scope===child) scans++});
        root.append(child);
        parent.append(child);
        root.append(parent);
        const input = root.querySelector('[data-color-field]');
        input.remove();
        await new Promise(resolve=>setTimeout(resolve,0));
        window.scanCount = scans;
        root.append(input);
    });
    await page.waitForSelector('.wbc input[data-color-field]');
    await page.waitForNetworkIdle();
    assert.equal(await page.evaluate(()=>window.scanCount),1);
    assert.equal(await page.$$eval('.wbc-swatch', els=>els.length),1);
    for (const name of optional) assert.equal(count(name),1,name);
    assert.equal(count('icons'),0);
    assert.deepEqual(errors,[]);
});
