// 仅替代模型事件流。页面生成、预览、选区同步、保存、静态发布均走真实工作台代码。
const assert = require('node:assert/strict');
const { launch } = require('./puppeteer.cjs');
const base = process.argv[2];
// 连字符属于 CSS 类名，不能用单词边界把公共控件 .wb-hover-card 判成画布悬停标记。
const editorMarker = /editor_bridge\.js|canvas-chrome\.css|data-wb-(?:chrome-root|spacer-hit|show-nav|selected)|data-sky-id|(?<![\w-])wb-(?:selected|hover)(?![\w-])|wb-bridge-i18n|__WB_REINIT_ENHANCE__|__WB_CANVAS__|data-dialog-hidden-trigger/;
for (const token of ['wb-hover', 'wb-selected']) {
    assert.match(`<div class="card ${token}">`, editorMarker);
    assert.match(`.${token}:not(.card) {}`, editorMarker);
    assert.match(`classList.add('${token}')`, editorMarker);
    assert.doesNotMatch(`.${token}-card, .site-${token}, .${token}_label`, editorMarker);
}
const draft = {
    title: '城市骑行', description: '城市骑行选购指南', keyword: '通勤',
    palette: { ink: '#172437', accent: '#125545', paper: '#f4f5f6', highlight: '#ffe496' },
    sections: [{ space:'tight', children: [
        { type:'headline', text:'城市骑行' },
        { type:'group', tone:'paper', hoverEffect:'card-glow', children:[
            { type:'button', text:'查看车款', href:'/landing' },
        ] },
        { type:'dialog', trigger:'车型说明', title:'车型说明', text:'适合城市通勤' },
    ] }],
};
const stream = [{kind:'text', text:JSON.stringify(draft)}, {kind:'done'}]
    .map(part => 'data: ' + JSON.stringify(part) + '\n\n').join('');

async function run(browser) {
    const page = await browser.newPage();
    page.setDefaultTimeout(8000);
    await page.setViewport({width:1600, height:1100});
    const errors = [], requests = [];
    page.on('pageerror', err => errors.push(err.message));
    page.on('console', msg => { if (msg.type() === 'warn' || msg.type() === 'warning') console.log(msg.text()); });
    page.on('response', async r => {
        if (r.status() >= 400 && r.url().includes('/workbench/preview')) console.log(r.status(), (await r.text()).slice(0,300));
    });
    await page.setRequestInterception(true);
    page.on('request', req => {
        const url = new URL(req.url());
        if (url.origin !== base && ['http:', 'https:'].includes(url.protocol)) return req.abort();
        if (url.pathname === '/admin/ai/workbench/stream') {
            requests.push(req.postData());
            return req.respond({contentType:'text/event-stream', body:stream});
        }
        return req.continue();
    });
    await page.goto(base + '/editor', {waitUntil:'networkidle0'});
    await page.click('#wb-ai-page');
    await page.waitForSelector('#wb-ai-draft[open] textarea');
    await page.type('#wb-ai-draft textarea', '城市骑行');
    await page.click('#wb-ai-draft [data-generate]');
    await page.waitForSelector('#wb-ai-draft [data-apply]:enabled');
    assert.equal(requests.length, 1);
    assert.equal(JSON.parse(requests[0]).assistMode, 'canvas');
    const proof = await (await page.$('#wb-ai-draft iframe')).contentFrame();
    assert.equal(await proof.$eval('.bt-text', el => el.textContent), '查看车款');
    await page.click('#wb-ai-draft [data-apply]');
    const canvas = await (await page.$('#wb-canvas')).contentFrame();
    await canvas.waitForSelector('.sky-dlg-wrap[data-wb-locked]');
    assert.deepEqual(await page.evaluate(() => [window.__wb.selectedId, window.__wb.selectedIds]), ['', []]);
    assert.equal(await canvas.$('.wb-selected'), null);
    const button = 'a:has(.bt-text)';
    const state = () => canvas.$eval(button, el => {
        const card = el.parentElement.closest('[data-sky-id]');
        const css = getComputedStyle(el), box = getComputedStyle(card);
        return [css.outlineStyle, box.outlineStyle, css.backgroundColor, css.color, css.borderColor, getComputedStyle(card, '::after').opacity];
    });
    await page.mouse.move(0, 0);
    const baseStyle = await state();
    assert.deepEqual(baseStyle.slice(0,4), ['none', 'none', 'rgb(18, 85, 69)', 'rgb(255, 255, 255)']);
    const internal = 'dialog.sky-dlg[id]';
    await canvas.hover(internal);
    await canvas.click(internal);
    assert.equal(await canvas.$(internal + ':is([data-sky-id],.wb-hover,.wb-selected)'), null);
    await canvas.click('.sky-dlg-trigger');
    assert.equal(await canvas.evaluate(() => matchMedia('(hover: hover)').matches), true);
    await canvas.click(button);
    await canvas.waitForFunction(selector => {
        const el = document.querySelector(selector);
        const card = el.parentElement.closest('[data-sky-id]');
        return el.classList.contains('wb-selected') && getComputedStyle(card).outlineStyle === 'solid' &&
            Number(getComputedStyle(card, '::after').opacity) > .5;
    }, {}, button);
    await canvas.click('h1');
    await canvas.waitForSelector('h1.wb-selected');
    const cleared = async () => {
        await canvas.waitForFunction(selector => {
            const el = document.querySelector(selector);
            const card = el.parentElement.closest('[data-sky-id]');
            return !el.matches(':focus,.wb-hover,.wb-selected') && getComputedStyle(card, '::after').opacity === '0';
        }, {}, button);
        assert.deepEqual(await state(), baseStyle);
        assert.equal(await canvas.$('.sky-dlg-trigger:focus'),null);
    };
    await cleared();
    await canvas.click('section[data-sky-id]', {offset:{x:6,y:6}});
    await canvas.waitForSelector('section.wb-selected');
    await cleared();
    await page.click('#wb-library-close');
    await canvas.waitForSelector('html[data-wb-preview]');
    await canvas.click('h1');
    await page.keyboard.press('Tab');
    assert.equal(await canvas.$eval(button, el => el.matches(':focus-visible') && getComputedStyle(el).outlineStyle !== 'none'), true);
    await page.click('#wb-sidebar-restore');
    // 这些组件不在 AI 白名单中，单独追加到内存草稿，验证迁出发布样式的画布辅助规则。
    await page.evaluate(() => {
        const wb = window.__wb;
        wb.select('');
        wb.snapshot();
        wb.doc.root.push(
            {id:'gap', type:'core.spacer', props:{advanced:{height:{tablet:'11px'}}}},
            {id:'notice', type:'core.announcementbar', props:{text:'公告', dismissible:true, height:36}},
            {id:'tabs', type:'core.tabs', props:{navStyle:'hidden',tabs:[{label:'概览'},{label:'规格'}]},
                children:['intro','spec'].map(id => ({id,type:'core.container',props:{},children:[]}))},
        );
        wb.renderTree();
        wb.refreshCanvas();
    });
    await canvas.waitForSelector('.sky-c-gap[data-wb-spacer-hit]');
    assert.equal(await canvas.$eval('.sky-c-gap', el => el.offsetHeight), 28);
    await canvas.click('.sky-c-gap', {offset:{x:120, y:14}});
    await canvas.waitForSelector('.sky-c-gap.wb-selected');
    await canvas.click('.sky-tabs .sky-tabs-tab:last-child');
    assert.equal(await canvas.$eval('.sky-tabs-radio:last-of-type', el => el.checked), true);
    await canvas.click('.sky-ab-close');
    assert.equal(await canvas.$eval('.sky-ab', el => el.querySelector('input').checked && el.offsetHeight > 0), true);
    await page.click('#wb-library-close');
    await canvas.waitForSelector('html[data-wb-preview]');
    assert.equal(await canvas.$eval('.sky-c-gap', el => el.offsetHeight), 0);
    assert.equal(await canvas.$eval('.sky-tabs-nav', el => el.offsetHeight), 0);
    await page.click('#wb-sidebar-restore');
    await page.click('#wb-device-tablet');
    await canvas.waitForFunction(() => innerWidth <= 1024 && document.querySelector('.sky-c-gap')?.offsetHeight === 11);
    assert.equal(await page.evaluate(() => window.__wb.saveDraft()),true);
    assert.equal(await page.evaluate(async () => (await fetch('/publish', {method:'POST'})).status),204);
    const response = await page.goto(base + '/published', {waitUntil:'networkidle0'});
    assert.equal(response.status(),200);
    assert.equal(await page.$eval('.bt-text', el => el.textContent),'查看车款');
    const assets = await page.evaluate(() => [...document.querySelectorAll('link[rel=stylesheet][href],script[src]')]
        .map(el => el.href || el.src).filter(url => new URL(url).pathname.startsWith('/_assets/')));
    const sources = [await response.text(), ...await page.evaluate(async urls => Promise.all(urls.map(async url => {
        const result = await fetch(url);
        if (!result.ok) throw Error(url + ' ' + result.status);
        return result.text();
    })), assets)];
    for (const [i, source] of sources.entries()) {
        const leaked = source.match(editorMarker);
        if (leaked) {
            const context = source.slice(Math.max(0, leaked.index - 70), leaked.index + leaked[0].length + 70);
            assert.fail(`${i ? assets[i - 1] : response.url()} 泄漏编辑辅助标记 ${leaked[0]}，上下文 ${context}`);
        }
    }
    assert.equal(await page.$eval('.sky-c-gap', el => el.offsetHeight), 0);
    assert.equal(await page.$eval('.sky-tabs-nav', el => el.offsetHeight), 0);
    await page.click('.sky-ab-close');
    assert.equal(await page.$eval('.sky-ab', el => el.offsetHeight), 0);
    await page.click('.sky-dlg-trigger');
    await page.waitForSelector('dialog.sky-dlg[open]');
    assert.deepEqual(errors, []);
}
(async () => {
    const browser = await launch({args:['--no-sandbox','--disable-gpu','--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4']});
    try { await run(browser); } finally { await browser.close(); }
    console.log('AI-CANVAS-OK');
})().catch(error => { console.error(String(error.stack).slice(0,850)); process.exitCode = 1; });
