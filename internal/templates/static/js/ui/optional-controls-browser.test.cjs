const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

async function setup(t) {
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
    return {page, requests, errors};
}

test('后台可选控件按需挂载，移动、重挂和命令导航不重复构建', async t => {
    const {page, requests, errors} = await setup(t);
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

test('外观设置复用取色器，切回内置色板时仍提交上次选色', async t => {
    const {page, errors} = await setup(t);
    await page.addStyleTag({path:path.resolve(__dirname,'../../css/system-settings.css')});
    await page.evaluate(() => {
        WBUI.theme = { applyPalette: (palette, hex) => { window.preview = [palette, hex]; } };
        document.querySelector('main').innerHTML = `<form data-appearance-panel>
            <div class="appearance-swatches">
                <label class="radio appearance-swatch"><input type="radio" name="themePalette" value="mono" checked>内置</label>
                <label class="radio appearance-swatch"><input type="radio" name="themePalette" value="custom">自定义</label>
            </div>
            <div class="appearance-custom-picker"><input type="text" name="customPrimary" data-color-field value="#123456"></div>
        </form>`;
    });
    const shown = () => page.$eval('.appearance-custom-picker', el => !!el.getClientRects().length);
    await page.waitForSelector('.wbc-native');
    await page.waitForFunction(() => window.preview?.[0] === 'mono');
    assert.equal(await shown(), false);
    await page.click('label:last-child');
    assert.equal(await shown(), true);
    await page.$eval('.wbc-native', el => {
        el.value = '#654321';
        el.dispatchEvent(new Event('input',{bubbles:true}));
    });
    assert.deepEqual(await page.evaluate(() => window.preview), ['custom','#654321']);
    await page.click('label:first-child');
    assert.equal(await shown(), false);
    assert.deepEqual(await page.$eval('form', el => [...new FormData(el)]), [['themePalette','mono'],['customPrimary','#654321']]);
    assert.deepEqual(errors,[]);
});

test('令牌分组原生折叠及搜索恢复，重挂后不重置勾选或改写禁用项', async t => {
    const {page, errors} = await setup(t);
    for (let i=0; i<2; i++) {
        await page.evaluate(() => {
            document.querySelector('main').innerHTML = `<form data-perm-picker>
              <span data-selected-count data-selected-template="{n}"></span>
              <input type="search" data-perm-picker-search>
              <details open data-perm-picker-group>
                <summary><span>切换</span>
                <button type="button" data-perm-picker-group-none>清空</button></summary>
                <div id="scopes">
                    <label data-perm-picker-row><input name="scopes" value="a" type="checkbox" data-perm-picker-item checked>可用</label>
                    <label data-perm-picker-row><input name="scopes" value="b" type="checkbox" data-perm-picker-item checked disabled>禁用</label>
                </div>
              </details>
            </form>`;
        });
        await page.waitForFunction(() => document.querySelector('[data-selected-count]').textContent === '2');
        await page.click('summary span');
        assert.equal(await page.$eval('#scopes', el => el.checkVisibility()),false);
        assert.deepEqual(await page.$eval('form', el => new FormData(el).getAll('scopes')),['a']);
        await page.click('[data-perm-picker-group-none]');
        assert.deepEqual(await page.$$eval('[data-perm-picker-item]',items => items.map(el => el.checked)),[false,true]);
        assert.equal(await page.$eval('details', el => el.open),false);
        await page.type('input[type=search]', '可用');
        assert.equal(await page.$eval('details', el => el.open),true);
        await page.keyboard.press('Escape');
        assert.equal(await page.$eval('details', el => el.open),false);
        await page.focus('summary');
        await page.keyboard.press('Enter');
        assert.equal(await page.$eval('details', el => el.open),true);
    }
    assert.deepEqual(errors,[]);
});

test('共享浮层处理账户菜单，独立选择器只更新同名查询参数', async t => {
    const {page,errors} = await setup(t);
    await page.evaluate(() => {
        history.replaceState(null, '', '/workbench?id=p1&tag=x&tag=y&lang=zh-CN#panel');
        document.querySelector('main').innerHTML = `
            <div class="user-menu" data-popover data-align="end">
                <button data-popover-trigger aria-expanded="false">用户</button>
                <div data-popover-panel hidden><a href="/profile">我的</a></div>
            </div>
            <button id="outside" style="margin-left:300px">关闭</button>
            <select name="lang" data-auto-submit="query"><option>zh-CN</option><option>en-US</option></select>`;
        WBUI.scan(document);
        WBUI.scan(document);
    });
    const trigger = '[data-popover-trigger]';
    await page.click(trigger);
    await page.waitForSelector('[data-popover-trigger][aria-expanded=true]');
    await page.keyboard.press('Escape');
    await page.waitForSelector('[data-popover-panel][hidden]');
    await page.click(trigger);
    await page.waitForSelector('[data-popover-trigger][aria-expanded=true]');
    await page.click('#outside');
    await page.waitForSelector('[data-popover-panel][hidden]');
    await Promise.all([page.waitForNavigation(), page.select('select[name=lang]', 'en-US')]);
    assert.equal(page.url(),'http://app.test/workbench?id=p1&tag=x&tag=y&lang=en-US#panel');
    assert.deepEqual(errors,[]);
});
