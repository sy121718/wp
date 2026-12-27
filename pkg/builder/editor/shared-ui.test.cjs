// 使用实际编辑器控件和宿主样式顺序，超长图标目录仅在内存中构造。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {stripTypeScriptTypes} = require('node:module');
const test = require('node:test');
const {launch} = require('../../../internal/module/workbench/inbound/fixtures/puppeteer.cjs');

test('画布图标选择器复用公共输入和分页，键盘翻页保持焦点，搜索结果缩小时回到首屏', async t => {
    const browser = await launch();
    t.after(() => browser.close());
    const page = await browser.newPage();
    await page.setViewport({width:340,height:510});
    await page.setContent('<main class="wb-body"><div class="wb-field"></div></main>');
    for (const css of ['../../view/ui/assets/css/theme.css','../../view/ui/assets/css/ui.css','assets/css/editor.css','assets/css/editor-a11y.css']) {
        await page.addStyleTag({path:path.resolve(__dirname,css)});
    }
    const src = ['i18n','methods/controls/text'].map(file => stripTypeScriptTypes(
        fs.readFileSync(path.resolve(__dirname,'src/js/editor/'+file+'.ts'),'utf-8')
            .replace(/^import .*;$/gm,'').replace(/^export /gm,''))).join('\n');
    await page.evaluate(src+`
        const names=Array.from({length:1200},(_,i)=>'icon-'+i);
        window.WPIcons={names,label:n=>n,svg:n=>'<svg></svg>',filter:(_,__,q)=>names.filter(n=>n.startsWith(q))};
        const picker=iconPopupPicker({},'选图标','',name=>{document.title=name});
        document.querySelector('.wb-field').append(picker.btn,picker.pop);
    `);
    await page.click('.wb-icon-pop');
    const pager = '.wb-icon-pager .pagination-pages ';
    assert.ok(await page.$('.wb-icon-toolbar input[type=search].form-input'));
    assert.equal(await page.$eval(pager+'button:first-child',b=>b.disabled),true);
    const next = pager+'button[aria-label="下一页"]';
    await page.focus(next);
    await page.keyboard.press('Enter');
    assert.equal(await page.$eval(next,b=>b===document.activeElement),true);
    assert.equal(await page.$eval(pager+'[aria-current="page"]',b=>b.textContent),'2');
    assert.equal(await page.$eval('.wb-icon-cell',b=>b.title),'icon-60');
    assert.equal(await page.$eval('.wb-icon-pop-menu',el=>el.scrollWidth<=el.clientWidth),true);
    await page.type('.wb-icon-toolbar input[type=search]','icon-1199');
    assert.equal(await page.$(pager.trim()),null);
    assert.equal(await page.$eval('.wb-icon-toolbar input[type=search]',el=>el===document.activeElement),true);
    await page.click('.wb-icon-cell');
    assert.equal(await page.title(),'icon-1199');
});
