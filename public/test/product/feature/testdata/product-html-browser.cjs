const { test } = require('node:test');
const assert = require('node:assert/strict');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || 'puppeteer-core');
const { tabTo, activate } = require('../../../../../internal/templates/testdata/html-ui/input-matrix.cjs');

// 使用真实页面、嵌入资产、HTTP 与数据库，不拦截或伪造业务响应。
test('商品创建、主体编辑与列表删除的真实 HTML 链路', async t => {
    const origin = process.env.GOWP_PRODUCT_BASE_URL;
    const project = process.env.GOWP_PRODUCT_PROJECT_ID;
    assert.ok(origin && project);
    async function confirmAction(page, ok = true) {
        const button = 'dialog.wb-confirm[open] ' + (ok ? '.wb-confirm-ok' : '.wb-confirm-cancel');
        await page.waitForSelector(button, {visible:true});
        await page.click(button);
        if (!ok) await page.waitForSelector('dialog.wb-confirm:not([open])');
    }
    const browser = await puppeteer.launch({ executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true, args: ['--no-sandbox', '--disable-gpu'] });
    try {
        for (const [width, price] of [[1440, null], [768, '0'], [375, '12.50']]) {
            await t.test(`${width}px：可选输入、失败保留、导航、确认与原子批量`, async t => {
                let stage = '加载新建页';
                const page = await browser.newPage();
                page.setDefaultTimeout(6000);
                const errors = [];
                const writes = [];
                const scripts = [];
                page.on('pageerror', error => errors.push(error.message));
                page.on('request', request => {
                    if (request.resourceType() === 'script') scripts.push(new URL(request.url()).pathname);
                    if (request.method() === 'POST') writes.push({ url: request.url(), body: request.postData(), headers: request.headers() });
                });
                t.after(async () => {
                    t.diagnostic(JSON.stringify({ stage, url: page.url(), errors, writes: writes.map(write => ({ url: write.url, contentType: write.headers['content-type'] })) }));
                    await page.close();
                });
                await page.setViewport({ width, height: 900, hasTouch: true });
                await page.setExtraHTTPHeaders({ 'Accept-Language': 'zh-CN' });
                await page.goto(`${origin}/admin/products/new?project=${project}`, { waitUntil: 'networkidle0' });
                assert.equal(await page.evaluate(() => typeof window.htmx), 'undefined');
                assert.ok(scripts.includes('/static/js/ui/admin-ui.bundle.min.js'));
                assert.deepEqual(scripts.filter(src => /\/(htmx\.min|request|read|native-form)\.js$/.test(src)), []);
                const form = '#product-create-form';
                const submit = 'button[form="product-create-form"]';
                await page.waitForSelector(`${form} [name=defaultPrice]:disabled`);
                await page.waitForSelector(`${submit}:not([disabled]):not([hidden])`);
                assert.equal(await page.$eval(`${form} [name=defaultPrice]`, node => node.disabled), true);
                assert.equal(await page.$(`${form} [name=quantity], ${form} [name=trackQuantity]`), null);
                const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
                assert.ok(overflow <= 1, `新建页不应横向溢出：${overflow}px`);
                await page.mouse.wheel({ deltaY: 280 });
                await page.keyboard.press('Tab');
                stage = '动态替换表单并重新接线';
                await page.evaluate(() => {
                    // 模拟真实片段替换后的统一扫描，不手动调用页面增强器。
                    const old = document.querySelector('#product-create-form');
                    const next = old.cloneNode(true);
                    // 还原未增强的服务端内容，确保替换后的禁用状态来自公共扫描。
                    next.querySelector('[name=defaultPrice]').disabled = false;
                    next.querySelector('[name=defaultPrice]').removeAttribute('data-showif-lock');
                    old.replaceWith(next);
                    document.dispatchEvent(new CustomEvent('wb:rescan', { detail: { el: next } }));
                });
                await page.waitForSelector(`${form} [name=defaultPrice]:disabled`);
                await page.type(`${form} [name=name]`, `browser-created-${width}`);
                await page.type(`${form} [name=slug]`, 'browser-conflict');
                await page.$$eval(`${form} [name=attributeIds]`, nodes => nodes.forEach(node => { node.checked = true; }));
                if (width === 375) await page.tap(`${form} #create-price-switch`);
                else await page.click(`${form} #create-price-switch`);
                assert.equal(await page.$eval(`${form} [name=defaultPrice]`, node => node.required && !node.disabled), true);
                const beforeInvalid = writes.length;
                await page.click(submit);
                assert.equal(await page.$eval(`${form} [name=defaultPrice]`, node => node.validity.valueMissing), true);
                assert.equal(writes.length, beforeInvalid, '空的必填价格不能发送请求');
                if (price === null) await page.click(`${form} #create-price-switch`);
                else {
                    await page.type(`${form} [name=defaultPrice]`, price);
                    await page.click(`${form} #create-price-switch`);
                    assert.equal(await page.$eval(form, node => new FormData(node).has('defaultPrice')), false);
                    await page.click(`${form} #create-price-switch`);
                    assert.equal(await page.$eval(`${form} [name=defaultPrice]`, node => node.value), price);
                }
                stage = '创建冲突返回 409';
                const failed = page.waitForResponse(response => response.url() === `${origin}/api/product/create`);
                await page.click(submit);
                assert.equal((await failed).status(), 409);
                await page.waitForSelector(`${form} [data-write-status]:not([hidden]) [data-ui-error]`);
                assert.equal(new URL(page.url()).pathname, '/admin/products/new');
                assert.equal(await page.$eval(`${form} [name=name]`, node => node.value), `browser-created-${width}`);
                assert.equal(await page.$eval(`${form} [name=defaultPrice]`, node => node.value), price ?? '');
                assert.equal(await page.$$eval(`${form} [name=attributeIds]:checked`, nodes => nodes.length), 2);
                await page.waitForFunction(selector => !document.querySelector(selector).disabled && !document.querySelector('#product-create-form').hasAttribute('aria-busy'), {}, submit);
                const firstBody = new URLSearchParams(writes.at(-1).body);
                assert.equal(firstBody.get('defaultPrice'), price);
                assert.equal(firstBody.has('quantity') || firstBody.has('trackQuantity'), false);
                assert.equal(firstBody.getAll('attributeIds').length, 2);
                assert.match(writes.at(-1).headers['content-type'], /^application\/x-www-form-urlencoded/);
                assert.ok(writes.at(-1).headers['x-csrf-token']);
                await page.$eval(`${form} [name=slug]`, (node, value) => { node.value = value; }, `browser-created-${width}`);
                stage = '创建成功并按 Jet 链接导航';
                // 跨页后 Chrome 可能已释放旧响应，交换时记录真实 Jet 片段的链接。
                await page.$eval(form, node => node.addEventListener('write:success', () => {
                    const link = node.querySelector('[data-write-result] [data-product-created-link]');
                    if (link) sessionStorage.setItem('createdLink', link.href);
                }, {once:true}));
                const createdResponse = page.waitForResponse(response => response.url() === `${origin}/api/product/create`);
                const navigation = page.waitForNavigation({ waitUntil: 'networkidle0' });
                await page.click(submit);
                const created = await createdResponse;
                assert.equal(created.status(), 200);
                assert.match(created.headers()['content-type'], /^text\/html/);
                await navigation;
                assert.equal(await page.evaluate(() => sessionStorage.getItem('createdLink')), page.url());
                assert.equal(new URL(page.url()).pathname, '/admin/products/edit');
                assert.equal(new URL(page.url()).searchParams.get('project'), project);
                assert.ok(new URL(page.url()).searchParams.get('product'));
                assert.match(await page.$eval('h1', node => node.textContent), new RegExp(`browser-created-${width}`));

                stage = '主体编辑：富文本、图库与未保存变体';
                const editIDs = JSON.parse(process.env.GOWP_PRODUCT_EDIT_IDS);
                await page.goto(`${origin}/admin/products/edit?project=${project}&product=${editIDs[width]}`, { waitUntil: 'networkidle0' });
                const editForm = '#product-edit-main';
                const editSubmit = 'button[form="product-edit-main"]';
                stage = '变体抽屉按需加载并核对商品与行归属';
                const currentVariant = await page.$eval('tr[data-variant-row]', tr => tr.dataset.variantId);
                assert.ok(currentVariant);
                assert.equal(await page.$$eval('template[id^="tpl-variant-edit-"],template[id^="tpl-variant-bind-"]', nodes => nodes.length), 0);
                for (const kind of ['edit', 'bind', 'import']) {
                    const endpoint = '/admin/products/variants/' + kind;
                    const trigger = '[data-drawer-src^="' + endpoint + '?"]';
                    const form = '[data-drawer-body] form[id^="variant-' + (kind === 'import' ? 'synth' : kind) + '-form"]';
                    const response = page.waitForResponse(res => new URL(res.url()).pathname === endpoint);
                    await page.$eval(trigger, node => node.click());
                    const res = await response;
                    assert.equal(res.status(), 200);
                    const params = new URL(res.url()).searchParams;
                    assert.equal(params.get('project'), project);
                    assert.equal(params.get('product'), editIDs[width]);
                    await page.waitForSelector(form, {visible:true});
                    if (kind !== 'import') {
                        assert.equal(params.get('id'), currentVariant);
                        assert.equal(await page.$eval(form + ' input[name="id"]', el => el.value), currentVariant);
                    }
                    await page.keyboard.press('Escape');
                    await page.waitForSelector(form, {hidden:true});
                }
                stage = '从目录查看真实商品变更并返回编辑';
                const goToSection = async id => {
                    const link = '.work-nav a[href="#' + id + '"]';
                    await page.$eval(link, el => el.scrollIntoView({block:'nearest', inline:'center'}));
                    await page.waitForFunction(selector => {
                        const anchor = document.querySelector(selector);
                        const rect = anchor.getBoundingClientRect();
                        return anchor.contains(document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2));
                    }, {}, link);
                    await page.click(link);
                    await page.waitForSelector(link + '[aria-current="location"]');
                };
                await goToSection('pd-changes');
                await page.waitForFunction(width => document.querySelector('#pd-changes-widget')?.textContent.includes('browser-edit-' + width), {}, width);
                await goToSection('pd-basic');
                stage = '主体编辑：富文本、图库与未保存变体';
                await page.waitForSelector(`${editSubmit}:not([disabled]):not([hidden])`);
                await page.waitForFunction(() => !!document.querySelector('trix-editor')?.editor);
                assert.equal(await page.$eval('trix-editor', node => node.innerText.trim()), '原始富文本');
                await page.type('#product-edit-name', 'X');
                assert.deepEqual(await page.$$eval('[data-work-links] a', nodes => nodes.map(a => a.hash)), ['#pd-basic']);
                assert.deepEqual(await page.$$eval(`${editForm} [data-gallery-alt]`, nodes => nodes.map(node => node.value)), ['', '第二张']);
                await page.evaluate(width => {
                    const form = document.querySelector('#product-edit-main');
                    form.elements.name.value = `browser-edited-${width}`;
                    form.elements.slug.value = 'browser-conflict';
                    for (const node of form.elements) if (node.name === 'attributeIds') node.checked = false;
                    const editor = document.querySelector('trix-editor');
                    editor.editor.loadHTML(`<p>浏览器富文本-${width}</p>`);
                    const alts = form.querySelectorAll('[data-gallery-alt]');
                    alts[1].value = `浏览器说明-${width}`;
                    alts[1].dispatchEvent(new Event('input', { bubbles: true }));
                    form.elements.defaultPrice.value = width === 1440 ? '' : width === 768 ? '0' : '23.50';
                    form.elements.weight.value = width === 1440 ? '' : width === 768 ? '0' : '1.25';
                    const variant = document.querySelector('[data-variant-sku]');
                    variant.value = `未保存变体-${width}`;
                    variant.dispatchEvent(new Event('input', { bubbles:true }));
                    window.editNodes = { form, editor, variant, gallery: form.querySelector('[data-media-gallery]') };
                }, width);
                await page.setExtraHTTPHeaders({ 'Accept-Language': 'zh-CN', 'X-Product-Test-Delay': '1' });
                const beforeEdit = writes.length;
                const updateURL = `${origin}/api/product/update`;
                const openActions = async () => {
                    if (width < 1000) await goToSection('pd-actions');
                    await page.waitForFunction(selector => {
                        const btn = document.querySelector(selector);
                        const rect = btn.getBoundingClientRect();
                        return btn.contains(document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2));
                    }, {}, editSubmit);
                };
                stage = '操作栏保存，校验失败保留输入';
                await openActions();
                const rejectedUpdate = page.waitForResponse(response => response.url() === updateURL);
                if (width === 375) await page.tap(editSubmit);
                else await page.click(editSubmit);
                await page.waitForSelector(`${editSubmit}[disabled]`);
                await page.evaluate(() => {
                    // 在途再次提交应被原生提交锁丢弃；响应不能改变用户随后移动到的焦点。
                    const form = document.querySelector('#product-edit-main');
                    form.requestSubmit(document.querySelector('button[form="product-edit-main"]'));
                    form.elements.subtitle.focus();
                    form.elements.subtitle.value = '保留输入与光标';
                    form.elements.subtitle.setSelectionRange(2, 4);
                });
                assert.equal((await rejectedUpdate).status(), 409);
                await page.waitForSelector(`${editForm} [data-write-status][role="alert"][data-tone="error"]:not([hidden])`);
                const updateErrText = (await page.$eval(`${editForm} [data-write-status]`, node => node.textContent)).trim();
                assert.ok(updateErrText.length > 0 && !/ErrSlug|pErr|product\.err\./.test(updateErrText), `更新错误应为本地化可读文案，实际：${updateErrText}`);
                await page.waitForFunction(selector => !document.querySelector(selector).disabled && !document.querySelector('#product-edit-main').hasAttribute('aria-busy'), {}, editSubmit);
                assert.equal(writes.length - beforeEdit, 1, '主体编辑重复提交必须丢弃而不是排队');
                assert.deepEqual(await page.evaluate(() => {
                    const input = document.querySelector('#product-edit-main').elements.subtitle;
                    return [document.activeElement === input, input.value, input.selectionStart, input.selectionEnd];
                }), [true, '保留输入与光标', 2, 4]);
                assert.equal(await page.$eval('#product-edit-result', node => node.textContent), '');
                assert.equal(await page.$eval('[data-variant-form] [data-write-status]', node => node.hidden), true);
                const attempted = writes.at(-1);
                assert.match(attempted.headers['content-type'], /^application\/json/);
                assert.ok(attempted.headers['x-csrf-token']);
                const object = JSON.parse(attempted.body);
                assert.match(object.description.html, new RegExp(`浏览器富文本-${width}`));
                assert.deepEqual(object.imageAlts, ['', `浏览器说明-${width}`]);
                assert.equal(object.images.length, 2);
                for (const field of ['attributeIds', 'categoryIds', 'tagIds']) assert.deepEqual(object[field], []);
                assert.equal(object.brandId, '');
                assert.equal(object.primaryCategoryId, '');
                if (width === 1440) {
                    assert.equal(object.clearDefaultPrice, true);
                    assert.equal(object.clearWeight, true);
                    assert.equal('defaultPrice' in object || 'weight' in object, false);
                } else {
                    assert.equal(object.defaultPrice, width === 768 ? 0 : 23.5);
                    assert.equal(object.weight, width === 768 ? 0 : 1.25);
                }
                stage = '主体保存成功仅交换结果区';
                await page.$eval(`${editForm} [name=slug]`, (node, width) => { node.value = `browser-edit-${width}`; }, width);
                await openActions();
                const editLocation = page.url();
                await page.waitForSelector('.work-nav [href="#pd-variants"][data-work-changed]');
                await page.waitForSelector('.work-nav [href="#pd-basic"][data-work-changed]');
                const updatedResponse = page.waitForResponse(response => response.url() === updateURL);
                if (width === 1440) {
                    await page.focus('#product-edit-subtitle');
                    await page.keyboard.down('Control');
                    await page.keyboard.press('s');
                    await page.keyboard.up('Control');
                } else if (width === 375) await page.tap(editSubmit);
                else await page.click(editSubmit);
                await page.waitForSelector(`${editSubmit}[disabled]`);
                assert.equal((await updatedResponse).status(), 200);
                await page.waitForSelector('.wb-toast.is-success[role="status"]');
                const okToast = (await page.$eval('.wb-toast.is-success[role="status"]', node => node.textContent)).trim();
                assert.ok(okToast.length > 0, 'Action 成功应弹出非空成功提示');
                assert.equal(await page.$eval('#product-edit-result', node => node.textContent), '');
                await page.waitForFunction(selector => !document.querySelector(selector).disabled && !document.querySelector('#product-edit-main').hasAttribute('aria-busy'), {}, editSubmit);
                assert.equal(page.url(), editLocation);
                assert.equal(await page.evaluate(() => {
                    const old = window.editNodes;
                    return old.form === document.querySelector('#product-edit-main') && old.editor === document.querySelector('trix-editor') &&
                        old.variant === document.querySelector('[data-variant-sku]') && old.gallery === document.querySelector('[data-media-gallery]');
                }), true, '成功与失败都不得替换编辑器、图库或未保存变体');
                assert.equal(await page.$eval('[data-variant-sku]', node => node.value), `未保存变体-${width}`);
                assert.match(await page.$eval(`${editForm} [name=descriptionHtml]`, node => node.value), new RegExp(`浏览器富文本-${width}`));
                assert.equal(await page.$eval(`${editForm} [data-write-status]`, node => node.hidden), true);
                assert.ok(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth <= 1), '编辑页不应横向溢出');

                stage = '保存后仅变体待保存，右侧显示商品名的前后值';
                await page.waitForSelector('.work-nav [href="#pd-basic"]:not([data-work-changed])');
                assert.ok(await page.$('.work-nav [href="#pd-variants"][data-work-changed]'));
                await goToSection('pd-changes');
                await page.waitForFunction(width => Array.from(document.querySelectorAll('#pd-changes-widget li')).some(row =>
                    row.textContent.includes('browser-edit-' + width) && row.textContent.includes('browser-edited-' + width)), {}, width);
                await goToSection(new URL(editLocation).hash.slice(1));
                stage = '评分失败只更新抽屉错误区';
                const ratingPanel = `#product-ratings-${editIDs[width]}`;
                const ratingOpen = `${ratingPanel} [data-drawer-open]`;
                const ratingForm = '[data-drawer-body] form[data-write][method="post"][action="/api/product/rating/add"]';
                const ratingSubmit = `${ratingForm} button[type=submit]`;
                const ratingURL = `${origin}/api/product/rating/add`;
                await page.$eval(`${editForm} [name=name]`, node => { node.value = '评分操作期间未保存的主体'; });
                const ratingPage = await browser.newPage();
                ratingPage.setDefaultTimeout(6000);
                ratingPage.on('pageerror', error => errors.push(error.message));
                ratingPage.on('request', request => {
                    if (request.method() === 'POST') writes.push({ url: request.url(), body: request.postData(), headers: request.headers() });
                });
                await ratingPage.setViewport({width, height:900, hasTouch:true});
                await ratingPage.setExtraHTTPHeaders({'Accept-Language':'zh-CN', 'X-Product-Test-Delay':'1'});
                const ratingLocation = await page.$eval('a[href^="/admin/products/rating?"]', link => link.href);
                await ratingPage.goto(ratingLocation, {waitUntil:'networkidle0'});
                async function waitForRatingForm() {
                    await ratingPage.waitForSelector(ratingSubmit, { visible: true });
                    await ratingPage.waitForFunction(() => {
                        const drawer = document.querySelector('[data-drawer]');
                        return drawer.getAnimations().every(animation => animation.playState !== 'running')
                            && drawer.getBoundingClientRect().right <= innerWidth + 1;
                    });
                }
                if (width === 375) await ratingPage.tap(ratingOpen);
                else await ratingPage.click(ratingOpen);
                await waitForRatingForm();
                await ratingPage.$eval(ratingForm, form => {
                    form.noValidate = true;
                    form.elements.score.value = '9';
                });
                const invalidRating = ratingPage.waitForResponse(response => response.url() === ratingURL);
                await ratingPage.click(ratingSubmit);
                await ratingPage.waitForSelector(`${ratingSubmit}[disabled]`);
                assert.equal((await invalidRating).status(), 400);
                await ratingPage.waitForSelector(`${ratingForm} [data-write-status] [data-ui-error]`);
                await ratingPage.waitForSelector(`${ratingSubmit}:not([disabled])`);
                assert.equal(await ratingPage.$eval(`${ratingForm} [name=score]`, node => node.value), '9');
                assert.equal(await ratingPage.$eval('[data-drawer]', node => node.hidden), false);
                assert.match(await ratingPage.$eval(ratingPanel, node => node.textContent), /这个商品还没有评分/);
                assert.equal(await page.$eval(`${editForm} [data-write-status]`, node => node.hidden), true);

                stage = '评分零分新增、重复提交与局部交换';
                const beforeRating = writes.length;
                await ratingPage.$eval(ratingForm, form => { form.noValidate = false; form.elements.score.value = '0'; });
                const zeroRating = ratingPage.waitForResponse(response => response.url() === ratingURL);
                await ratingPage.click(ratingSubmit);
                await ratingPage.waitForSelector(`${ratingSubmit}[disabled]`);
                await ratingPage.$eval(ratingForm, form => form.requestSubmit(form.querySelector('button[type=submit]')));
                assert.equal((await zeroRating).status(), 200);
                await ratingPage.waitForSelector('[data-drawer][hidden]');
                await ratingPage.waitForSelector(`${ratingPanel} [data-product-rating="0"]`);
                assert.equal(writes.length - beforeRating, 1, '评分重复提交必须丢弃');
                const ratingRequest = writes.at(-1);
                assert.match(ratingRequest.headers['content-type'], /^application\/x-www-form-urlencoded/);
                assert.equal(new URLSearchParams(ratingRequest.body).get('score'), '0');
                assert.ok(ratingRequest.headers['x-csrf-token']);
                assert.equal(ratingPage.url(), ratingLocation);

                stage = '重新打开交换后的评分抽屉';
                await ratingPage.click(ratingOpen);
                await waitForRatingForm();
                await ratingPage.type(`${ratingForm} [name=score]`, '4.5');
                const secondRating = ratingPage.waitForResponse(response => response.url() === ratingURL);
                // 键盘提交与鼠标、触摸共用同一原生表单链。
                await ratingPage.keyboard.press('Enter');
                assert.equal((await secondRating).status(), 200);
                await ratingPage.waitForSelector('[data-drawer][hidden]');
                await ratingPage.waitForSelector(`${ratingPanel} [data-product-rating="2.25"]`);
                assert.equal(await ratingPage.$$eval(`${ratingPanel} tbody tr`, rows => rows.length), 2);

                stage = '评分删除取消、失败恢复与删除后空态';
                const ratingDelete = `${ratingPanel} form[data-write][method="post"][action="/api/product/rating/delete"]`;
                const ratingDeleteButton = `${ratingDelete} button[type=submit]`;
                const clickRatingDelete = async (ok = true) => {
                    // 交换后的控件先完成共享扫描，再滚动并以真实指针命中提交。
                    await ratingPage.waitForSelector(`${ratingDeleteButton}:not([hidden]):not([disabled])`, { visible: true });
                    await ratingPage.$eval(ratingDeleteButton, node => node.scrollIntoView({ block: 'center', inline: 'nearest', behavior: 'instant' }));
                    const hit = await ratingPage.$eval(ratingDeleteButton, node => {
                        const box = node.getBoundingClientRect();
                        const target = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
                        return { matched: node.contains(target), button: { x: box.x, y: box.y, width: box.width, height: box.height }, target: target && target.outerHTML.slice(0, 500) };
                    });
                    assert.equal(hit.matched, true, `评分删除按钮滚动后必须可真实点击：${JSON.stringify(hit)}`);
                    await ratingPage.click(ratingDeleteButton);
                    await confirmAction(ratingPage, ok);
                };
                const beforeRatingCancel = writes.length;
                await clickRatingDelete(false);
                assert.equal(writes.length, beforeRatingCancel);
                const firstRatingID = await ratingPage.$eval(`${ratingDelete} [name=id]`, node => node.value);
                await ratingPage.$eval(`${ratingDelete} [name=id]`, node => { node.value = '11111111-1111-4111-8111-111111111111'; });
                const badRatingDelete = ratingPage.waitForResponse(response => response.url() === `${origin}/api/product/rating/delete`);
                await clickRatingDelete();
                assert.equal((await badRatingDelete).status(), 404);
                await ratingPage.waitForSelector(`${ratingDelete} [data-write-status] [data-ui-error]`, {visible:true});
                assert.deepEqual(await ratingPage.$$eval(`${ratingDelete} [data-write-status]`, boxes =>
                    boxes.map(box => !!box.querySelector('[data-ui-error]'))), [true,false]);
                assert.equal(await ratingPage.$(`${ratingPanel} > [data-write-status] [data-ui-error]`), null);
                await ratingPage.waitForSelector(`${ratingDeleteButton}:not([disabled])`);
                assert.equal(await ratingPage.$$eval(`${ratingPanel} tbody tr`, rows => rows.length), 2);
                await ratingPage.$eval(`${ratingDelete} [name=id]`, (node, id) => { node.value = id; }, firstRatingID);
                for (const remaining of [1, 0]) {
                    const ratingDeleted = ratingPage.waitForResponse(response => response.url() === `${origin}/api/product/rating/delete`);
                    await clickRatingDelete();
                    await ratingPage.waitForSelector(`${ratingDeleteButton}[disabled]`);
                    assert.equal((await ratingDeleted).status(), 200);
                    await ratingPage.waitForFunction((selector, count) => document.querySelectorAll(`${selector} form[data-write][method="post"][action="/api/product/rating/delete"]`).length === count, {}, ratingPanel, remaining);
                }
                assert.match(await ratingPage.$eval(ratingPanel, node => node.textContent), /这个商品还没有评分/);
                assert.equal(ratingPage.url(), ratingLocation);
                await ratingPage.close();
                await page.bringToFront();
                assert.equal(page.url(), editLocation);
                assert.equal(await page.evaluate(() => {
                    const old = window.editNodes;
                    return old.form === document.querySelector('#product-edit-main') && old.editor === document.querySelector('trix-editor') &&
                        old.variant === document.querySelector('[data-variant-sku]') && old.gallery === document.querySelector('[data-media-gallery]');
                }), true, '评分增删不得重载或替换主体、富文本、图库与变体');
                assert.equal(await page.$eval(`${editForm} [name=name]`, node => node.value), '评分操作期间未保存的主体');
                assert.equal(await page.$eval('[data-variant-sku]', node => node.value), `未保存变体-${width}`);
                assert.match(await page.$eval(`${editForm} [name=descriptionHtml]`, node => node.value), new RegExp(`浏览器富文本-${width}`));

                stage = '列表单删确认与失败恢复';
                // 变体仍未保存，离开该编辑页必须经过原生确认。
                let leaveDialog;
                page.once('dialog', dialog => {
                    leaveDialog = dialog.type();
                    return dialog.accept();
                });
                await page.goto(`${origin}/admin/products?project=${project}&keyword=browser-single-${width}`, { waitUntil: 'networkidle0' });
                assert.equal(leaveDialog, 'beforeunload');
                const button = 'button[form^="product-del-"]';
                await page.waitForSelector(`${button}:not([hidden])`);
                const deleteFormID = await page.$eval(button, node => node.getAttribute('form'));
                const deleteForm = `#${deleteFormID}`;
                const realID = await page.$eval(`${deleteForm} [name=id]`, node => node.value);
                // 取消确认不发请求；外部关联按钮不得误触发表格里的批量 form。
                const beforeCancel = writes.length;
                await page.click(button);
                await confirmAction(page, false);
                assert.equal(writes.length, beforeCancel);
                await page.$eval(`${deleteForm} [name=id]`, node => { node.value = '11111111-1111-4111-8111-111111111111'; });
                const rejectedDelete = page.waitForResponse(response => response.url() === `${origin}/api/product/delete`);
                await page.click(button);
                await confirmAction(page);
                assert.equal((await rejectedDelete).status(), 404);
                await page.waitForFunction(id => !document.querySelector(`#${id}`).hasAttribute('aria-busy'), {}, deleteFormID);
                assert.equal(await page.$eval(button, node => node.disabled), false);
                assert.equal(await page.$eval(`${deleteForm} [name=id]`, node => node.value), '11111111-1111-4111-8111-111111111111');
                assert.equal(await page.$$eval('[data-write-host] > [data-write-status][role="alert"][data-tone="error"]:not([hidden])', nodes => nodes.length), 1);
                assert.ok((await page.$eval('[data-write-host] > [data-write-status][role="alert"]:not([hidden])', node => node.textContent)).trim().length > 0, '单删失败应显示非空本地化错误');
                assert.equal(await page.$eval('#products-write-host > [data-write-status]', node => node.hidden), true);
                await page.$eval(`${deleteForm} [name=id]`, (node, id) => { node.value = id; }, realID);
                // 服务端延迟通过真实中间件施加，浏览器观察在途禁用状态。
                await page.setExtraHTTPHeaders({ 'Accept-Language': 'zh-CN', 'X-Product-Test-Delay': '1' });
                const deletedResponse = page.waitForResponse(response => response.url() === `${origin}/api/product/delete`);
                const reloaded = page.waitForNavigation({ waitUntil: 'networkidle0' });
                await page.click(button);
                await confirmAction(page);
                await page.waitForSelector(`${button}[disabled]`);
                assert.equal((await deletedResponse).status(), 200);
                await reloaded;
                assert.equal(await page.$(button), null);

                stage = '批量拒绝保留选择与成功重载';
                await page.goto(`${origin}/admin/products?project=${project}&keyword=browser-bulk-`, { waitUntil: 'networkidle0' });
                const checks = await page.$$eval('[data-check-item]', (nodes, width) => nodes.filter(node => node.closest('tr').textContent.includes(`-${width}`)).map(node => node.value), width);
                assert.equal(checks.length, 2);
                for (const id of checks) await page.click(`[data-check-item][value="${id}"]`);
                await page.$eval(`[data-check-item][value="${checks[1]}"]`, node => { node.value = '11111111-1111-4111-8111-111111111111'; });
                const bulkButton = '[data-list-bulk] button[form="products-bulk-del"]';
                const beforeBulk = writes.length;
                await page.click(bulkButton);
                await confirmAction(page, false);
                assert.equal(writes.length, beforeBulk);
                const rejectedBulk = page.waitForResponse(response => response.url() === `${origin}/api/product/bulk-delete`);
                await page.click(bulkButton);
                await confirmAction(page);
                assert.equal((await rejectedBulk).status(), 409);
                // Action 批量拒绝必须显示本次拒绝的逐条事实（列表中的原生 li）。
                await page.waitForSelector('#products-write-host > [data-write-status][role="alert"][data-tone="error"]:not([hidden])');
                assert.match(await page.$eval('#products-write-host > [data-write-status]', node => node.textContent), /批量操作被拒绝/);
                assert.equal(await page.$$eval('#products-write-host > [data-write-status] [role="list"] > li', nodes => nodes.length), 1);
                assert.match(await page.$eval('#products-write-host > [data-write-status] [role="list"] > li', node => node.textContent), /11111111-1111-4111-8111-111111111111/);
                assert.equal(await page.$$eval('[data-check-item]:checked', nodes => nodes.length), 2);
                assert.equal(await page.$$eval('[data-write-host]:not(#products-write-host) > [data-write-status]:not([hidden])', nodes => nodes.length), 0);
                await page.$eval('[data-check-item][value="11111111-1111-4111-8111-111111111111"]', (node, id) => { node.value = id; }, checks[1]);
                const bulkResponse = page.waitForResponse(response => response.url() === `${origin}/api/product/bulk-delete`);
                const bulkReload = page.waitForNavigation({ waitUntil: 'networkidle0' });
                await page.click(bulkButton);
                await confirmAction(page);
                const bulkResult = await bulkResponse;
                assert.equal(bulkResult.status(), 200);
                const fields = new URLSearchParams(bulkResult.request().postData());
                assert.deepEqual(fields.getAll('ids'), checks);
                assert.deepEqual(fields.getAll('projectId'), [project]);
                assert.equal(fields.getAll('csrf_token').length, 1);
                assert.equal(writes.length - beforeBulk, 2);
                await bulkReload;
                for (const id of checks) assert.equal(await page.$(`[data-check-item][value="${id}"]`), null);
                assert.deepEqual(errors, []);
                stage = '全部完成';
            });
        }
        for (const [width, height] of [[1440, 900], [768, 1024], [375, 812]]) {
            for (const input of ['mouse', 'wheel', 'touch', 'keyboard']) {
                await t.test(`生产商品 ${width}px · ${input}：原生表单提交与冲突保留`, async t => {
                    const page = await browser.newPage();
                    t.after(() => page.close());
                    page.setDefaultTimeout(6000);
                    await page.setViewport({ width, height, hasTouch: true });
                    await page.setExtraHTTPHeaders({ 'Accept-Language': 'zh-CN' });
                    const errors = [];
                    page.on('pageerror', error => errors.push(error.message));
                    await page.goto(`${origin}/admin/products/new?project=${project}`, { waitUntil: 'networkidle0' });
                    const form = '#product-create-form';
                    const name = form + ' [name=name]';
                    const slug = form + ' [name=slug]';
                    const submit = 'button[form="product-create-form"]';
                    await page.waitForSelector(form + ' [name=defaultPrice]:disabled');
                    assert.ok(await page.$('.admin-layout'));
                    assert.equal(await page.$eval('link[href^="/static/css/theme.min.css?v="]', node => !!node.sheet), true);
                    if (input === 'keyboard') await tabTo(page, name);
                    else await page.click(name);
                    const value = `matrix-${width}-${input}`;
                    await page.keyboard.type(value);
                    if (input === 'keyboard') await tabTo(page, slug);
                    else await page.click(slug);
                    await page.keyboard.press('Home');
                    await page.keyboard.down('Shift');
                    await page.keyboard.press('End');
                    await page.keyboard.up('Shift');
                    await page.keyboard.type('browser-conflict');
                    const rejected = page.waitForResponse(response => response.url() === origin + '/api/product/create');
                    await activate(page, submit, input, t);
                    const response = await rejected;
                    assert.equal(response.status(), 409);
                    const sent = new URLSearchParams(response.request().postData());
                    assert.equal(sent.get('name'), value);
                    assert.equal(sent.get('slug'), 'browser-conflict');
                    assert.ok(response.request().headers()['x-csrf-token']);
                    await page.waitForSelector(form + ' [data-write-status] [data-ui-error]');
                    assert.equal(await page.$eval(name, node => node.value), value);
                    assert.equal(new URL(page.url()).pathname, '/admin/products/new');
                    await page.waitForSelector(submit + ':not([disabled])');
                    assert.deepEqual(errors, []);
                });
            }
        }
    } finally { await browser.close(); }
});
