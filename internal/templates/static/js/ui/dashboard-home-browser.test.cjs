const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

test('首页概览不下载 AI，键盘切换、历史回退和重复打开共用同一模块', async t => {
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(4000);
    const requests = [], errors = [];
    let bootstrap;
    page.on('pageerror', e => errors.push(e.message));
    await page.setRequestInterception(true);
    page.on('request', req => {
        const url = new URL(req.url());
        const name = path.basename(url.pathname);
        requests.push(name);
        if (req.isNavigationRequest()) return req.respond({contentType:'text/html',body:`<!doctype html>
        <div data-home-tabs data-tabs data-active-tab="overview" data-pref-url="/pref">
          <div role="tablist"><button role="tab" data-home-tab="overview" aria-controls="overview" aria-selected="true">概览</button>
          <button role="tab" data-home-tab="ai" aria-controls="ai">AI</button></div>
          <section id="overview" data-home-panel="overview"><span data-dash-count>10</span></section>
          <section id="ai" hidden data-home-panel="ai"><div data-wb-bootstrap-url="/bootstrap"></div></section>
        </div><script src="/static/js/ui/admin-ui.bundle.min.js"></script>`});
        if (['admin-ui.bundle.min.js','home-workbench.bundle.js','dashboard-home.js','dashboard-counters.js'].includes(name))
            return req.respond({contentType:'application/javascript',body:fs.readFileSync(path.join(__dirname,name))});
        if (name === 'bootstrap') { bootstrap = req; return; }
        if (name.endsWith('.css')) return req.respond({contentType:'text/css',body:''});
        return req.respond({contentType:'application/json',body:'{"code":200,"message":"","data":{}}'});
    });
    const count = key => requests.filter(name => name === key).length;
    // 等首页真正激活概览，网络静默与控件是否已完成绑定无关。
    await page.evaluateOnNewDocument(() => {
        document.addEventListener('dashboard:activate', () => { window.overviewReady = true; }, {capture:true, once:true});
    });
    await page.goto('http://app.test/admin?tab=overview',{waitUntil:'load'});
    await page.waitForFunction(() => window.overviewReady);
    assert.equal(count('home-workbench.bundle.js'),0);
    assert.equal(count('bootstrap'),0);
    assert.equal(count('ai-workbench.css'),0);
    await page.focus('[data-home-tab="overview"]');
    await page.keyboard.press('End');
    await page.waitForSelector('[data-home-tabs-bound]');
    await page.waitForNetworkIdle({concurrency:1});
    assert.equal(count('bootstrap'),1);
    assert.equal(await page.$eval('#ai', el=>el.hidden),false);
    await page.goBack();
    await page.waitForSelector('[data-active-tab="overview"]');
    await page.goForward();
    await page.waitForSelector('[data-active-tab="ai"]');
    await bootstrap.respond({contentType:'application/json',body:'{"code":200,"data":{}}'});
    await page.waitForNetworkIdle();
    assert.equal(count('pref'),1);
    for (const file of ['dashboard-counters.js','ai-workbench.css','home-workbench.bundle.js','bootstrap']) assert.equal(count(file),1,file);
    assert.deepEqual(errors,[]);
});

test('直接进入 AI 时概览图表延后加载，同类可见实例仍正常增强', async t => {
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    const requests = [], errors = [];
    page.on('pageerror', e => errors.push(e.message));
    await page.setRequestInterception(true);
    page.on('request', req => {
        const name = path.basename(new URL(req.url()).pathname);
        requests.push(name);
        if (req.isNavigationRequest()) return req.respond({contentType:'text/html',body:`<!doctype html>
        <link data-home-ai-style rel="stylesheet" href="/ai.css">
        <div data-home-tabs data-tabs data-active-tab="ai">
          <div role="tablist"><button role="tab" data-home-tab="overview" aria-controls="overview">概览</button>
          <button role="tab" data-home-tab="ai" aria-controls="ai" aria-selected="true">AI</button></div>
          <section id="overview" data-lazy-panel hidden data-home-panel="overview">
            <div data-compare-chart></div><span data-wb-sparkline></span><span data-dash-count>10</span>
          </section>
          <section id="ai" data-home-panel="ai"><span data-wb-sparkline></span></section>
        </div><script src="/static/js/ui/admin-ui.bundle.min.js"></script>`});
        if (name.endsWith('.css')) return req.respond({contentType:'text/css',body:''});
        return req.respond({contentType:'application/javascript',body:['admin-ui.bundle.min.js','dashboard-home.js'].includes(name)
            ? fs.readFileSync(path.join(__dirname,name)) : ''});
    });
    const count = key => requests.filter(name => name === key).length;
    const overview = ['compare-chart.js','dashboard-counters.js','charts.css'];
    await page.goto('http://app.test/admin?tab=ai',{waitUntil:'networkidle0'});
    for (const file of overview) assert.equal(count(file),0,file);
    assert.equal(count('micro_charts.js'),1);
    for (const tab of ['overview','ai','overview']) await page.click('[data-home-tab="'+tab+'"]');
    await page.waitForNetworkIdle();
    for (const file of overview) assert.equal(count(file),1,file);
    assert.deepEqual(errors,[]);
});
