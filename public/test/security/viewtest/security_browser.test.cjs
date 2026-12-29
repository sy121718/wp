const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const { execFileSync } = require('node:child_process');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(os.homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));
const root = path.resolve(__dirname, '../../../..');
const preview = fs.mkdtempSync(path.join(os.tmpdir(), 'gowp-waf-browser-'));
execFileSync('go', ['test', './public/test/security/viewtest', '-count=1'], { cwd: root, env: { ...process.env, GOWP_WAF_PREVIEW_DIR: preview }, stdio: 'pipe' });
const roots = ['internal/templates/static', 'pkg/view/ui/assets', 'pkg/builder/editor/assets'];

async function open(t, holdMap = false) {
    const browser = await puppeteer.launch({ executablePath: process.env.GOWP_CHROME || '/opt/google/chrome/chrome', headless: true });
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(6000);
    const requests = [], errors = [];
    let resolveMap; const pendingMap = new Promise(resolve => { resolveMap = resolve; });
    page.on('pageerror', error => errors.push(error.message));
    await page.setRequestInterception(true);
    page.on('request', request => {
        const url = new URL(request.url()); requests.push(url.pathname);
        if (request.isNavigationRequest()) {
            const route = url.pathname.replace('/admin/security', '').replaceAll('/', '') || 'overview';
            return request.respond({ contentType: 'text/html', body: fs.readFileSync(path.join(preview, route + '.html')) });
        }
        if (url.origin === 'https://challenges.cloudflare.com' && url.pathname === '/turnstile/v0/api.js') {
            if (page.url().endsWith('/loginadaptive') && requests.filter(p => p === url.pathname).length === 1) {
                return request.abort('failed');
            }
            return request.respond({contentType:'application/javascript', body: `
                const addProof = () => {
                    const box = document.getElementById('login-challenge');
                    const input = document.createElement('input');
                    input.type = 'hidden';
                    input.name = 'cf-turnstile-response';
                    input.value = 'test-proof';
                    box.appendChild(input);
                    window.turnstile = {reset() { input.value = ''; }};
                };
                addProof();
            `});
        }
        if (url.pathname === '/api/admin/login') {
            if (page.url().endsWith('/loginadaptive') && !JSON.parse(request.postData()).challenge_token) {
                return request.respond({status:428,contentType:'application/json',body:JSON.stringify({code:428,message:'请完成人机验证'})});
            }
            return request.respond({status:401,contentType:'application/json',body:JSON.stringify({code:401,message:'请重新验证'})});
        }
        if (url.pathname === '/api/captcha') {
            return request.respond({contentType:'application/json',body:JSON.stringify({code:200,message:'',data:{captcha_id:'second',captcha_image:'data:image/png;base64,iVBORw0KGgo='}})});
        }
        if (holdMap && url.pathname === '/static/data/security-world.svg') { resolveMap(request); return; }
        if (url.pathname.startsWith('/static/')) {
            const relative = url.pathname.slice('/static/'.length);
            const source = roots.map(base => path.join(root, base, relative)).find(file => fs.existsSync(file));
            if (source) return request.respond({ contentType: relative.endsWith('.js') ? 'application/javascript' : relative.endsWith('.css') ? 'text/css' : relative.endsWith('.svg') ? 'image/svg+xml' : 'application/octet-stream', body: fs.readFileSync(source) });
        }
        return request.respond({ status: 204 });
    });
    return { page, requests, errors, pendingMap };
}

test('真实Jet页面按需加载世界地图与趋势，重复扫描不重复请求，移除后不复写', async t => {
    const { page, requests, errors } = await open(t);
    await page.goto('http://app.test/admin/security/settings', { waitUntil: 'networkidle0' });
    assert.equal(requests.filter(value => value.endsWith('security-waf.js')).length, 0);
    assert.equal(requests.filter(value => value.endsWith('security-world.svg')).length, 0);
    await page.goto('http://app.test/admin/security', { waitUntil: 'networkidle0' });
    await page.waitForSelector('[data-waf-map] svg path[data-country="CN"][data-waf-level]');
    assert.deepEqual(await page.$$eval('[data-waf-chart] svg polyline', lines => lines.map(line => line.getAttribute('class'))), [
        'waf-chart-line waf-chart-line--events',
        'waf-chart-line waf-chart-line--matched',
        'waf-chart-line waf-chart-line--limited',
    ]);
    const overviewLayout = await page.evaluate(() => {
        const world = document.querySelector('[data-waf-world]').getBoundingClientRect();
        const trend = document.querySelector('[data-waf-trend]').getBoundingClientRect();
        const metrics = document.querySelector('.waf-metrics').getBoundingClientRect();
        return { fullWidth: Math.abs(world.width - metrics.width) < 2, trendBelowMap: trend.top >= world.bottom, backdrop: getComputedStyle(document.querySelector('[data-waf-world]')).backgroundColor };
    });
    assert.equal(overviewLayout.fullWidth, true);
    assert.equal(overviewLayout.trendBelowMap, true);
    assert.equal(overviewLayout.backdrop, 'rgb(18, 34, 47)');

    assert.equal(await page.$$eval('[data-waf-map] svg path[data-waf-level]', values => values.length), 5);
    for (const code of ['HK', 'SG']) assert.equal(await page.$eval(`[data-waf-map] svg path[data-country="${code}"]`, element => element.hasAttribute('data-waf-level')), true);
    const before = requests.filter(value => value.endsWith('security-world.svg')).length;
    await page.evaluate(() => { WBUI.scan(document); WBUI.scan(document); });
    await page.waitForNetworkIdle();
    assert.equal(requests.filter(value => value.endsWith('security-world.svg')).length, before);
    assert.equal(requests.some(value => value.includes('editor-app') || value.includes('home-workbench')), false);
    await page.evaluate(async () => {
        window.oldWafHost = document.querySelector('[data-waf-world]');
        oldWafHost.remove();
        await new Promise(resolve => setTimeout(resolve, 0));
    });
    await page.setViewport({ width: 390, height: 844 });
    await page.waitForNetworkIdle();
    assert.deepEqual(errors, []);
});

test('未定位数据只显示灰底地图，窄屏导航可达且无脚本仍有真实数据表', async t => {
    const { page, errors } = await open(t);
    await page.setViewport({ width: 390, height: 844 });
    await page.goto('http://app.test/admin/security/overview-unlocated', { waitUntil: 'networkidle0' });
    await page.waitForSelector('[data-waf-map] svg path[data-country="SG"]');
    assert.equal(await page.$$eval('[data-waf-map] svg path[data-waf-level]', values => values.length), 0);
    assert.equal(await page.$$eval('.waf-tabs a', values => values.length), 11);
    await page.$eval('.waf-tabs a:last-child', element => element.scrollIntoView({ block: 'nearest', inline: 'end' }));
    assert.equal(await page.$eval('.waf-tabs a:last-child', element => element.getBoundingClientRect().right <= window.innerWidth), true);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
    await page.setJavaScriptEnabled(false);
    await page.goto('http://app.test/admin/security', { waitUntil: 'networkidle0' });
    assert.equal(await page.$$eval('[data-waf-country-data] tbody tr[data-country]', rows => rows.length), 5);
    assert.equal(await page.$$eval('[data-waf-trend-data] tbody tr', rows => rows.length), 7);
    assert.deepEqual(errors, []);
});


test('切走后迟到地图响应不再覆盖已卸载区域', async t => {
    const { page, errors, pendingMap } = await open(t, true);
    await page.goto('http://app.test/admin/security', { waitUntil: 'domcontentloaded' });
    const request = await pendingMap;
    await page.evaluate(async () => {
        window.detachedWafMap = document.querySelector('[data-waf-world]');
        detachedWafMap.remove();
        await new Promise(resolve => setTimeout(resolve, 0));
    });
    await request.respond({ contentType: 'image/svg+xml', body: fs.readFileSync(path.join(root, 'internal/templates/static/data/security-world.svg')) }).catch(() => {});
    await page.waitForNetworkIdle();
    assert.equal(await page.evaluate(() => detachedWafMap.querySelector('[data-waf-map] svg') === null), true);
    assert.deepEqual(errors, []);
});

test('业务风控在窄屏展示真实决策，不加载地图或额外采集脚本', async t => {
    const { page, requests, errors } = await open(t);
    await page.setViewport({ width: 375, height: 820 });
    await page.goto('http://app.test/admin/security/traffic', { waitUntil: 'networkidle0' });
    const text = await page.$eval('.waf-shell', node => node.innerText);
    for (const value of ['仅登录限流', 'admin_login', 'actor_failures', '实际限流', '429']) assert.ok(text.includes(value), value);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
    assert.equal(requests.some(path => /security-world|security-waf\.js|fingerprint/i.test(path)), false);
    assert.deepEqual(errors, []);
});

test('登录按开关加载挑战，失败后清除动态码与已消费的模拟回执', async t => {
    const {page, requests, errors} = await open(t);
    await page.setViewport({width:375,height:812});
    await page.goto('http://app.test/admin/security/login',{waitUntil:'networkidle0'});
    assert.equal(requests.includes('/turnstile/v0/api.js'),false);
    await page.goto('http://app.test/admin/security/loginprotected',{waitUntil:'networkidle0'});
    assert.equal(requests.filter(p=>p==='/turnstile/v0/api.js').length,1);
    for (const [id,value] of Object.entries({username:'example',password:'demo',captcha:'123456','login-otp':'012345'})) {
        await page.type('#'+id,value);
    }
    const sent = page.waitForRequest(req=>req.url().endsWith('/api/admin/login'));
    await page.click('#login-submit');
    const data = JSON.parse((await sent).postData());
    assert.equal(data.challenge_token,'test-proof');
    assert.equal(data.otp,'012345');
    await page.waitForFunction(()=>document.querySelector('#captcha-id').value==='second');
    for (const selector of ['#login-otp','[name=cf-turnstile-response]']) {
        assert.equal(await page.$eval(selector,node=>node.value),'');
    }
    assert.equal(await page.$eval('#login-msg',node=>node.textContent),'请重新验证');
    assert.deepEqual(errors,[]);
});

test('自适应登录首屏不加载挑战，收到 428 后按需加载，脚本失败可重试', async t => {
    const {page, requests, errors} = await open(t);
    await page.setViewport({width:375,height:812});
    await page.goto('http://app.test/admin/security/loginadaptive',{waitUntil:'networkidle0'});
    const script = '/turnstile/v0/api.js';
    assert.equal(requests.includes(script),false);
    assert.equal(await page.$eval('#login-challenge', el => el.hidden),true);
    for (const [id,value] of Object.entries({username:'example',password:'demo',captcha:'123456','login-otp':'012345'})) {
        await page.type('#'+id,value);
    }
    await page.click('#login-submit');
    await page.waitForSelector('#login-challenge-retry',{visible:true});
    assert.equal(requests.filter(p => p===script).length,1);
    await page.click('#login-challenge-retry');
    await page.waitForSelector('[name=cf-turnstile-response]');
    assert.equal(requests.filter(p => p===script).length,2);
    assert.equal(requests.filter(p => p==='/api/admin/login').length,1);
    assert.equal(requests.includes('/api/captcha'),false);
    assert.equal(await page.$eval('#login-otp',node=>node.value),'');
    assert.equal(await page.$eval('#captcha',node=>node.value),'123456');
    await page.type('#login-otp','987654');
    const sent = page.waitForRequest(req=>req.url().endsWith('/api/admin/login'));
    await page.click('#login-submit');
    const data = JSON.parse((await sent).postData());
    assert.equal(data.challenge_token,'test-proof');
    assert.equal(data.otp,'987654');
    assert.equal(data.captcha_id,'test-id');
    assert.deepEqual(errors,[]);
});
