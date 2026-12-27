const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');
const { canvasReady } = require('./canvas-frame.cjs');

(async () => {
    const browser = await launch({headless:true,args:['--no-sandbox','--disable-gpu']});
    const page = await browser.newPage(), base = process.argv[2];
    const out = process.env.GOWP_PRODUCTPICKER_SCREENSHOTS || '/tmp/gowp-productpicker-polish';
    fs.mkdirSync(out,{recursive:true});
    page.setDefaultTimeout(8000);
    const errors = [], searches = [];
    page.on('pageerror', error => errors.push(error.message));
    page.on('response', response => {
        if (response.status() >= 400) errors.push([response.url(),response.status()]);
    });
    page.on('request', request => {
        if (request.url().endsWith('/workbench/product-search')) searches.push(JSON.parse(request.postData()));
    });
    const props = id => page.evaluate(id=>window.__wb.findNode(id).props,id);
    const waitPanel = () => page.waitForFunction(()=>!document.querySelector('#inspector-panel').hasAttribute('aria-busy'));
    const modeButton = mode => '#inspector-panel [data-prop-key="dataMode"] [data-wb-seg-value="'+mode+'"]';
    const select = async id => {
        await page.evaluate(id=>window.__wb.select(id),id);
        await waitPanel();
        await page.waitForSelector(modeButton('collection'),{visible:true});
        assert.equal(await page.$('[data-wb-path="collectionSource"], [data-wb-section="feedFilters"], [data-wb-section="collection"]'),null);
    };
    // 暂留下一次检查器请求的真实响应，复现连续操作与输入中途重绘。
    const holdPanel = async () => {
        await page.evaluate(()=>{
            const fetch=window.fetch;
            window.fetch=async function(...args){
                if (args[0]!=='/workbench/inspector') return fetch(...args);
                window.fetch=fetch;
                const response=await fetch(...args);
                return new Promise(resolve=>{window.releaseInspector=()=>resolve(response)});
            };
        });
    };
    const releasePanel = async () => {
        await page.evaluate(async()=>{
            window.releaseInspector();
            delete window.releaseInspector;
            await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
        });
    };
    // 拦截一次请求模拟断网。重试仍走实际宿主端点，并故意错开返回顺序。
    const retryInspector = async () => {
        const retry='#inspector-panel .ui-inline-error button';
        const offline = async () => {
            await page.evaluate(()=>{
                const fetch=window.fetch;
                window.fetch=async function(...args){
                    if(args[0]!=='/workbench/inspector') return fetch(...args);
                    window.fetch=fetch;
                    throw new TypeError('offline');
                };
                window.__wb.select('products');
            });
            await waitPanel();
            assert.equal(await page.$eval('#inspector-panel [role=alert]',e=>e.textContent),'面板加载失败');
            assert.equal(await page.$eval(retry,e=>e.checkVisibility() && e.textContent),'重试');
        };
        await offline();
        await page.focus(retry);
        await page.keyboard.press('Enter');
        await page.waitForSelector(modeButton('collection'),{visible:true});
        assert.equal(await page.$(retry),null);
        await select('articles');
        await offline();
        await holdPanel();
        await page.click(retry);
        await page.waitForFunction(()=>!!window.releaseInspector);
        assert.equal(await page.$eval(retry,e=>e.disabled),true);
        await select('articles');
        await releasePanel();
        assert.equal(await page.evaluate(()=>window.__wb.selectedId),'articles');
        assert.equal(await page.$('[data-prop-key="filterPosition"]'),null);
        assert.equal(await page.$(retry),null);
    };
    const lateManualPanel = async id => {
        await holdPanel();
        await page.click(modeButton('static'));
        await page.waitForFunction(()=>!!window.releaseInspector);
        await page.click(modeButton('collection'));
        await waitPanel();
        await releasePanel();
        assert.equal((await props(id)).dataMode,'collection');
        assert.equal(await page.$eval(modeButton('collection'),el=>el.getAttribute('aria-checked')),'true');
        assert.ok(await page.$('.wb-ap input[type=search]'));
        assert.equal(await page.$('[data-wb-rep-input]'),null);
    };
    const mode = async (id,target) => {
        await page.click(modeButton(target));
        await waitPanel();
        assert.equal(await page.$eval(modeButton(target),e=>e.getAttribute('aria-checked')),'true');
        const p = await props(id);
        assert.equal(p.dataMode,target);
        assert.equal(p.collectionSource,target==='static'?'':id==='products'?'content:product':'content:article');
        assert.equal(p.staticItems[0].title,id==='products'?'手填商品':'手填文章');
        assert.equal(!!await page.$('[data-wb-rep-input]'),target==='static');
        // 验证服务端片段和随后动态挂载的检查器，包含静态卡片的重复项。
        assert.deepEqual(await page.$$eval('#inspector-panel :is(input,select,textarea)', controls =>
            controls.filter(e => !e.hidden && !e.matches('input:is([type=hidden],[type=color],[type=range],[type=file]),.form-input,.form-select,.form-textarea,.wbs-search-wrap > .wbs-search')
                && !e.closest('.checkbox,.radio,.wb-field-check,.wb-check-field')).map(e=>e.outerHTML.slice(0,160))), []);
        assert.equal(!!await page.$('.wb-ap input[type=search]'),target==='collection');
        if (id==='products' && target==='static') assert.equal(await page.$('[data-wb-section=feedToolbar]'),null);
    };
    const checkCanvas = async names => {
        const frame = await canvasReady(page,'.sky-c-products');
        await frame.waitForFunction(names=>JSON.stringify([...document.querySelectorAll('.sky-product-list-title')].map(el=>el.textContent.trim()))===JSON.stringify(names),{},names);
    };
    const save = async () => {
        assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);
        assert.equal(await page.evaluate(()=>window.__wb.saveState),'saved');
    };
    const search = async (q,count) => {
        await page.focus('.wb-ap input[type=search]');
        await page.keyboard.down('Control');await page.keyboard.press('a');await page.keyboard.up('Control');
        const response=page.waitForResponse(r=>r.url().endsWith('/workbench/product-search') && JSON.parse(r.request().postData()).q===q);
        await page.keyboard.sendCharacter(q);
        assert.equal((await response).status(),200);
        await page.waitForFunction(n=>document.querySelectorAll('.wb-ap-hit').length===n,{},count);
    };
    const visible = key => page.$eval('[data-prop-key="'+key+'"]',e=>e.checkVisibility() && !!e.offsetWidth,key);
    const column = device => '[data-wb-column-device="'+device+'"]';
    const checkColumns = async n => {
        const frame = await canvasReady(page,'.sky-c-products .sky-product-list-items');
        await frame.waitForFunction(n=>{
            const grid = document.querySelector('.sky-c-products .sky-product-list-items');
            return grid && getComputedStyle(grid).gridTemplateColumns.split(' ').length===n;
        },{},n);
    };
    const setCount = async (device,key,count) => {
        const sel = column(device);
        assert.deepEqual(await page.$eval(sel,e=>[e.min,e.max]),['1','12']);
        await page.focus(sel);
        await page.keyboard.down('Control');await page.keyboard.press('a');await page.keyboard.up('Control');
        await page.keyboard.type(count);
        await page.keyboard.press('Enter');
        assert.equal((await props('products'))[key],count);
    };
    const picked = () => page.$$eval('.wb-ap-title',els=>els.map(e=>e.textContent));
    const cup = '11111111-1111-4111-8111-111111111111', pot='22222222-2222-4222-8222-222222222222';
    try {
        await page.setViewport({width:1440,height:1000});
        await page.goto(base+'/editor',{waitUntil:'networkidle0'});
        await canvasReady(page,'.sky-c-products','.sky-c-articles');
        await retryInspector();
        for (const id of ['articles','products']) {
            await select(id);
            await lateManualPanel(id);
            await mode(id,'static');
            await mode(id,'collection');
            await save();
            assert.equal((await props(id)).dataMode,'collection');
        }
        assert.equal(searches.length,0);
        assert.equal(await page.$eval('.wb-ap input[type=search].form-input.form-input--sm', e=>getComputedStyle(e).height), '28px');
        assert.equal(await page.$eval('[data-prop-search].form-input.form-input--sm', e=>getComputedStyle(e).height), '28px');
        assert.equal(await page.$eval('.wb-ap input[type=search]',e=>e.closest('details[open]')?.dataset.wbSection),'content');
        await page.setViewport({width:1310,height:1000});
        await page.waitForSelector(column('tablet')+'[aria-current=true]');
        const countHeading='[data-wb-section=feedColumns] summary';
        const width=await page.$eval('#wb-canvas',e=>e.clientWidth);
        assert.match(await page.$eval(countHeading,e=>e.innerText),/每行几件.*平板预览.*1–12/s);
        assert.equal(await page.$eval(countHeading+' .wb-source-summary',(e,w)=>e.textContent.includes(w+'px') && e.scrollWidth<=e.clientWidth,width),true);
        assert.match(await page.$eval('[data-wb-viewport-width]',e=>e.innerText),/平板断点/);
        await holdPanel();
        await setCount('desktop','columns','3');
        await page.waitForFunction(()=>!!window.releaseInspector);
        // 桌面列数已提交，平板提交与手机输入均发生在该次检查器重绘前。
        await setCount('tablet','columnsTablet','2');
        await page.type(column('mobile'),'1');
        await releasePanel();
        await waitPanel();
        assert.deepEqual(await page.$eval(column('mobile'),e=>[e===document.activeElement,e.value,e.min,e.max]),[true,'1','1','12']);
        assert.equal((await props('products')).columnsMobile,undefined);
        await page.keyboard.press('Enter');
        assert.equal((await props('products')).columnsMobile,'1');
        await checkColumns(2);
        await page.screenshot({path:out+'/columns.png'});
        await page.click('#wb-inspector [data-tab=layout]');
        await waitPanel();
        await page.waitForSelector('[data-wb-section=layout] '+column('tablet'));
        assert.equal(await page.$eval(column('tablet'),e=>e.value),'2');
        assert.equal(await page.$$eval('[data-wb-path=columnsTablet]',els=>els.length),1);
        await page.click('#wb-inspector [data-tab=content]');
        await waitPanel();
        await page.waitForSelector(countHeading);
        await page.setViewport({width:1440,height:1000});
        await page.waitForSelector(column('desktop')+'[aria-current=true]');
        await checkColumns(3);
        assert.match(await page.$eval('[data-prop-key=filterStatus]',e=>e.innerText),/下架.*重新发布.*仅供预览/);
        assert.match(await page.$eval('[data-catalog-key=toolbar]',e=>e.innerText),/访客换列/);
        for (const [key,value] of [['filterPosition','right'],['filterPosition','top'],['filterCollapse','open'],['filterCollapse','closed']]) {
            const button='[data-wb-section=feedToolbar] [data-prop-key='+key+'] [data-wb-seg-value='+value+']';
            await page.click(button);
            assert.equal((await props('products'))[key],value);
            assert.equal(await page.$eval(button,e=>e.getAttribute('aria-checked')),'true');
        }
        assert.equal(await visible('filterFromArchive'),true);
        assert.match(await page.$eval('[data-prop-key=filterFromArchive]',e=>e.innerText),/分类、品牌、标签/);
        assert.equal(await visible('filterBrandIds'),false);
        await page.emulateMediaFeatures([{name:'prefers-reduced-motion',value:'reduce'}]);
        const arrow = () => page.$eval('summary.wb-feed-more',el=>{
            const before=getComputedStyle(el,'::before');
            return [el.parentElement.open,before.transform,before.transitionProperty,getComputedStyle(el,'::after').content];
        });
        await page.focus('summary.wb-feed-more');
        assert.deepEqual(await arrow(),[false,'matrix(0, -1, 1, 0, 0, 0)','none','none']);
        await page.keyboard.press('Enter');
        assert.equal(await visible('filterBrandIds'),true);
        assert.deepEqual(await arrow(),[true,'matrix(1, 0, 0, 1, 0, 0)','none','none']);
        assert.equal(await page.$('[data-wb-path=filterOptionKey], [data-wb-path=filterOptionValue]'),null);
        await page.keyboard.press('Space');
        assert.equal(await visible('filterBrandIds'),false);
        await page.focus('[data-prop-search]');
        await page.keyboard.sendCharacter('多选品牌');
        assert.equal(await visible('filterBrandIds'),true);
        await page.keyboard.press('Escape');
        await page.waitForFunction(()=>!document.querySelector('[data-prop-search]').value);
        assert.equal(await visible('filterBrandIds'),false);
        const choice = (key,value) => '[data-catalog-key='+key+'] input[type=checkbox][value="'+value+'"]';
        const tick = async (key,value,expected) => {
            await page.click(choice(key,value));
            assert.equal((await props('products'))[key],expected);
        };
        assert.match(await page.$eval('[data-wb-section=feedToolbar]',el=>el.innerText),/投放.*已发布/);
        assert.equal(await page.$$eval('[data-catalog-key] input[type=text]',els=>els.length),0);
        for(const key of ['categories','brands','tags','attributes']) assert.equal(await page.$eval(choice('filters',key),el=>el.checked),false);
        await tick('filters','categories','categories');
        await tick('filters','attributes','categories,attributes');
        await tick('toolbar','search','search');
        await tick('toolbar','sort','search,sort');
        await tick('ratingOptions','4.5','4.5');
        await tick('priceSlider','on','on');
        await page.$eval('[data-catalog-bound=max]',el=>{el.value='0';el.dispatchEvent(new Event('change',{bubbles:true}));});
        assert.ok(await page.$('[data-catalog-key=priceBounds] .wb-field-error'));
        assert.equal((await props('products')).priceBounds,undefined);
        await page.$eval('[data-catalog-bound=max]',el=>{el.value='250';el.dispatchEvent(new Event('change',{bubbles:true}));});
        assert.equal((await props('products')).priceBounds,'0,250');
        assert.equal(await page.$('[data-catalog-key=priceBounds] .wb-field-error'),null);
        const ranges = '[data-prop-key=priceRanges]';
        await page.click(ranges+' [data-wb-range-op=add]');
        await page.type(ranges+' [data-wb-range=min]','25');
        await page.keyboard.press('Tab');
        assert.equal((await props('products')).priceRanges,'25+');
        await page.type(ranges+' [data-wb-range=max]','20');
        await page.keyboard.press('Tab');
        assert.ok(await page.$(ranges+' .wb-field-error'));
        assert.equal((await props('products')).priceRanges,'25+');
        await page.type(ranges+' [data-wb-range=max]','0');
        await page.keyboard.press('Tab');
        assert.equal((await props('products')).priceRanges,'25-200');
        assert.equal(await page.$(ranges+' .wb-field-error'),null);
        await page.click(ranges+' [data-wb-range-op=del]');
        assert.equal((await props('products')).priceRanges,'');
        await save();
        await page.screenshot({path:out+'/filters.png'});
        await search('青瓷杯',2);
        assert.deepEqual(await page.$$eval('.wb-ap-hit-slug',els=>els.map(e=>e.textContent)),['TEA-101']);
        await page.click('.wb-ap-hit');
        assert.equal((await props('products')).pickedIds,cup);
        await checkCanvas(['青瓷杯']);
        for (const key of ['orderBy','page','pageSize','collectionLimit','filterStatus','filterFromArchive']) {
            assert.equal(await visible(key),false,key);
        }
        assert.equal(await page.$eval('[data-wb-section=feedToolbar]',el=>!!el.offsetWidth),false);
        assert.equal(await visible('columnsTablet'),true);
        await search('TEA-102',1);
        await page.click('.wb-ap-hit');
        await page.click('.wb-ap-hit');
        assert.deepEqual(await picked(),['青瓷杯','白瓷壶']);
        await page.click('.wb-ap-pick-head');
        assert.equal(await page.$eval('.wb-ap-hits',e=>e.hidden),true);
        await page.click('.wb-ap-row:nth-child(2) [title="上移"]');
        assert.equal((await props('products')).pickedIds,pot+','+cup);
        await checkCanvas(['白瓷壶','青瓷杯']);
        await mode('products','static');
        assert.equal(await page.$eval(column('tablet'),e=>e.value),'2');
        await checkCanvas(['手填商品']);
        await mode('products','collection');
        await checkCanvas(['白瓷壶','青瓷杯']);
        await save();
        const before = await props('products');
        await page.reload({waitUntil:'networkidle0'});
        await checkCanvas(['白瓷壶','青瓷杯']);
        await select('products');
        await page.waitForFunction(()=>document.querySelectorAll('.wb-ap-slug').length===2);
        assert.deepEqual(await props('products'),before);
        assert.deepEqual(await picked(),['白瓷壶','青瓷杯']);
        assert.deepEqual(searches.at(-1).ids,[pot,cup]);
        await page.screenshot({path:out+'/picked.png'});
        await page.click('.wb-ap-row [title="移除"]');
        assert.equal((await props('products')).pickedIds,cup);
        await page.click('.wb-ap-row [title="移除"]');
        assert.equal((await props('products')).pickedIds,'');
        assert.equal(await visible('filterFromArchive'),true);
        assert.equal(await visible('pageSize'),true);
        assert.equal((await props('products')).orderBy,'newest');
        assert.equal((await props('products')).toolbar,'search,sort');
        assert.equal((await props('products')).filterPosition,'top');
        assert.equal((await props('products')).filterCollapse,'closed');
        assert.equal(await page.$eval(column('desktop'),e=>e.value),'3');
        assert.equal(await page.$eval(choice('filters','attributes'),el=>el.checked),true);
        assert.equal(await page.$eval(choice('toolbar','search'),el=>el.checked),true);
        assert.equal(await page.$eval('[data-catalog-bound=max]',el=>el.value),'250');
        assert.equal((await props('products')).pageSize,16);
        await checkCanvas(['青瓷杯','白瓷壶','青瓷杯']);
        await page.evaluate(()=>window.__wb.undo());
        await page.evaluate(()=>window.__wb.undo());
        await waitPanel();
        assert.equal((await props('products')).pickedIds,pot+','+cup);
        await save();
        assert.equal(await page.evaluate(()=>fetch('/fixture/publish',{method:'POST'}).then(r=>r.status)),204);
        await page.goto(base+'/published',{waitUntil:'networkidle0'});
        assert.deepEqual(await page.$$eval('.sky-product-list-title',els=>els.map(e=>e.textContent.trim())),['白瓷壶','青瓷杯']);
        assert.deepEqual(errors,[]);
        console.log('PRODUCTPICKER-POLISH-OK');
    } catch (error) {
        console.log('检查器',await page.evaluate(()=>document.querySelector('#wb-inspector')?.innerText),errors);
        await page.screenshot({path:out+'/failure.png'});
        throw error;
    } finally {await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
